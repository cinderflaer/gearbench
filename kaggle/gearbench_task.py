"""Kaggle Benchmarks Python SDK wrapper for GearBench.

Evaluates LLMs on deterministic 2.5D involute spur gearbox synthesis across
GearBench Core (Tiers 1-5) and Frontier Hard (Tiers 6-8) task suites using
the static Go physics verifier (`gearbench verify`).
"""

import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any

import kaggle_benchmarks as kbench
import pandas as pd

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_BIN_CACHE = Path(tempfile.gettempdir()) / "gearbench-kaggle-bin"


def ensure_gearbench_binary() -> Path:
    """Locate or build a static CGO_ENABLED=0 gearbench verifier binary."""
    env_bin = os.environ.get("GEARBENCH_BIN", "").strip()
    if env_bin:
        p = Path(env_bin)
        if p.is_file():
            return p
        raise FileNotFoundError(f"GEARBENCH_BIN does not exist: {env_bin}")

    on_path = shutil.which("gearbench")
    if on_path:
        return Path(on_path)

    repo_bin = REPO_ROOT / "gearbench"
    if repo_bin.is_file():
        return repo_bin

    if DEFAULT_BIN_CACHE.is_file():
        return DEFAULT_BIN_CACHE

    go_bin = shutil.which("go")
    if not go_bin:
        raise RuntimeError(
            "Could not find `gearbench` binary or `go` toolchain on PATH. "
            "Run inside `nix develop` or set GEARBENCH_BIN."
        )

    env = os.environ.copy()
    env["CGO_ENABLED"] = "0"
    subprocess.run(
        [go_bin, "build", "-trimpath", "-o", str(DEFAULT_BIN_CACHE), "./cmd/gearbench"],
        cwd=str(REPO_ROOT),
        env=env,
        check=True,
    )
    return DEFAULT_BIN_CACHE


def extract_design_json(text: str) -> dict[str, Any]:
    """Extract a JSON Design object from raw LLM output (matching internal/eval/prompt.go)."""
    trimmed = (text or "").strip()
    if not trimmed:
        raise ValueError("empty model response")

    candidate = trimmed
    if "```json" in trimmed:
        rest = trimmed.split("```json", 1)[1]
        if "```" in rest:
            candidate = rest.split("```", 1)[0].strip()
    elif "```" in trimmed:
        rest = trimmed.split("```", 1)[1]
        if "```" in rest:
            candidate = rest.split("```", 1)[0].strip()

    if not candidate.startswith("{"):
        open_idx = candidate.find("{")
        close_idx = candidate.rfind("}")
        if open_idx >= 0 and close_idx > open_idx:
            candidate = candidate[open_idx : close_idx + 1]

    parsed = json.loads(candidate)
    if not isinstance(parsed, dict):
        raise ValueError("design JSON must be a top-level object")
    return parsed


def build_prompt_for_spec(spec_path: str | Path) -> str:
    """Invoke `gearbench prompt --spec <spec_path>` to get the canonical prompt."""
    bin_path = ensure_gearbench_binary()
    proc = subprocess.run(
        [str(bin_path), "prompt", "--spec", str(spec_path)],
        capture_output=True,
        text=True,
        check=True,
    )
    return proc.stdout


def verify_design(spec_path: str | Path, design: dict[str, Any]) -> dict[str, Any]:
    """Run deterministic `gearbench verify --json` on a parsed candidate Design."""
    bin_path = ensure_gearbench_binary()
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False, encoding="utf-8") as tmp:
        json.dump(design, tmp, indent=2)
        tmp_path = Path(tmp.name)

    try:
        proc = subprocess.run(
            [str(bin_path), "verify", "--spec", str(spec_path), "--design", str(tmp_path), "--json"],
            capture_output=True,
            text=True,
            check=True,
        )
        return json.loads(proc.stdout)
    finally:
        tmp_path.unlink(missing_ok=True)


def list_hard_suite_specs() -> list[str]:
    """Return sorted paths to all Frontier Hard Tier 6-8 specs in datasets/v1_hard/specs."""
    specs_dir = REPO_ROOT / "datasets" / "v1_hard" / "specs"
    return [str(p) for p in sorted(specs_dir.glob("*.json"))]


@kbench.task(
    name="gearbench_single_task",
    description="Synthesize a valid 2.5D involute spur gearbox design for a single GearBench TaskSpec JSON.",
)
def gearbench_single_task(llm, spec_path: str) -> float:
    """Prompt `llm` on one GearBench TaskSpec, verify deterministically, and return [0.0, 1.0] score."""
    prompt_text = build_prompt_for_spec(spec_path)
    raw_response = llm.prompt(prompt_text)
    response_text = raw_response if isinstance(raw_response, str) else str(raw_response)

    try:
        design = extract_design_json(response_text)
    except (ValueError, json.JSONDecodeError) as exc:
        kbench.assertions.assert_true(
            False,
            expectation=f"Model must return valid JSON Design for {Path(spec_path).name} (error: {exc})",
        )
        return 0.0

    result = verify_design(spec_path, design)
    feasible = bool(result.get("feasible", False))
    score_block = result.get("score") or {}
    total_score = float(score_block.get("total_score", 0.0))
    err_count = int(result.get("error_count", 0))

    kbench.assertions.assert_true(
        feasible,
        expectation=(
            f"Design for {Path(spec_path).name} must be physically feasible "
            f"(feasible={feasible}, errors={err_count}, score={total_score:.2f}/100)"
        ),
    )
    return round(total_score / 100.0, 4)


@kbench.task(
    name="gearbench_hard_suite",
    description="Evaluate an LLM across the 15-task GearBench v1.1 Frontier Hard suite (Tiers 6-8).",
)
def gearbench_hard_suite(llm) -> float:
    """Run `gearbench_single_task` across all datasets/v1_hard/specs/*.json and return mean normalized score."""
    specs = list_hard_suite_specs()
    if not specs:
        raise FileNotFoundError(f"No hard suite specs found in {REPO_ROOT / 'datasets' / 'v1_hard' / 'specs'}")

    df = pd.DataFrame({"spec_path": specs})
    with kbench.client.enable_cache():
        runs = gearbench_single_task.evaluate(
            llm=[llm],
            evaluation_data=df,
            on_failure="continue",
        )

    scores = [float(r.result) for r in runs if isinstance(r.result, (int, float))]
    mean_score = sum(scores) / len(specs) if specs else 0.0
    passed = sum(1 for r in runs if getattr(r, "passed", False))
    kbench.assertions.assert_true(
        passed > 0,
        expectation=f"At least 1/{len(specs)} Frontier Hard GearBench tasks passed (passed={passed}, mean={mean_score:.4f})",
    )
    return round(mean_score, 4)
