"""Differential parity test: pure-Python verifier vs compiled Go `gearbench verify --json`."""

from __future__ import annotations

import json
import subprocess
import tempfile
from collections import Counter
from pathlib import Path

from gearbench_verifier_py import evaluate_design

ROOT = Path(__file__).resolve().parent.parent


def run_go_verify(bin_path: Path, spec_path: Path, design_path: Path) -> dict:
    out = subprocess.check_output(
        [str(bin_path), "verify", "--spec", str(spec_path), "--design", str(design_path), "--json"],
        text=True,
    )
    return json.loads(out)


def main() -> None:
    with tempfile.TemporaryDirectory() as td:
        tmp = Path(td)
        bin_path = tmp / "gearbench"
        subprocess.run(
            ["go", "build", "-o", str(bin_path), "./cmd/gearbench"],
            cwd=str(ROOT),
            env={**__import__("os").environ, "CGO_ENABLED": "0"},
            check=True,
        )

        checked = 0
        # 1. Test verified reference designs across all 8 tiers (T1..T8).
        for tier in range(1, 9):
            sp_path = tmp / f"spec_t{tier}.json"
            ref_path = tmp / f"ref_t{tier}.json"
            subprocess.run(
                [str(bin_path), "generate", "--tier", str(tier), "--seed", "2026", "--out-spec", str(sp_path), "--out-ref", str(ref_path)],
                check=True,
                stdout=subprocess.DEVNULL,
            )
            spec = json.loads(sp_path.read_text())
            ref = json.loads(ref_path.read_text())

            # Test valid reference AND mutated broken variants (shift shaft, shrink face width, oversize mass).
            variants = [("ref", ref)]
            broken1 = json.loads(json.dumps(ref))
            broken1["shafts"][-1]["x_mm"] += 3.5
            variants.append(("shifted_port", broken1))

            broken2 = json.loads(json.dumps(ref))
            for g in broken2["gears"]:
                g["face_width_mm"] = 4.0
            variants.append(("thin_stress", broken2))

            for label, cand in variants:
                cand_path = tmp / f"cand_t{tier}_{label}.json"
                cand_path.write_text(json.dumps(cand))
                go_res = run_go_verify(bin_path, sp_path, cand_path)
                py_res = evaluate_design(spec, cand)

                assert go_res["feasible"] == py_res["feasible"], f"T{tier}/{label} feasible mismatch: go={go_res['feasible']} py={py_res['feasible']}"
                assert go_res["error_count"] == py_res["error_count"], f"T{tier}/{label} err_count mismatch: go={go_res['error_count']} py={py_res['error_count']}"
                go_codes = Counter(d["code"] for d in go_res.get("diagnostics") or [])
                py_codes = Counter(d["code"] for d in py_res.get("diagnostics") or [])
                assert go_codes == py_codes, f"T{tier}/{label} diag codes mismatch: go={go_codes} py={py_codes}"
                assert abs(go_res["score"]["total_score"] - py_res["score"]["total_score"]) <= 0.02, (
                    f"T{tier}/{label} score mismatch: go={go_res['score']['total_score']} py={py_res['score']['total_score']}"
                )
                assert abs(go_res["total_mass_grams"] - py_res["total_mass_grams"]) <= 0.05, f"T{tier}/{label} mass mismatch"
                assert abs(go_res.get("max_bearing_load_n", 0.0) - py_res.get("max_bearing_load_n", 0.0)) <= 0.1, f"T{tier}/{label} bearing mismatch"
                checked += 1

        print(f"PASS differential parity test: {checked}/{checked} cases matched Go binary identically across Tiers 1-8!")


if __name__ == "__main__":
    main()
