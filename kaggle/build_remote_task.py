"""Generate self-contained kaggle/gearbench_hard_remote.py for `kaggle b t push`."""

from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
KAGGLE_DIR = Path(__file__).resolve().parent

SPEC_FILES = [
    ROOT / "datasets/v1/specs/gb-t5-052026.json",
    ROOT / "datasets/v1_hard/specs/gb-t6-062026.json",
    ROOT / "datasets/v1_hard/specs/gb-t7-072026.json",
    ROOT / "datasets/v1_hard/specs/gb-t8-082026.json",
]

SYSTEM_PROMPT = """You are a mechanical gearbox design engineer being evaluated on GearBench (2.5D involute spur gearbox synthesis).

CRITICAL PHYSICAL RULES (verified deterministically from coordinates — no self-declared mesh graph):
1. Involute Spur Gear Geometry (20-degree pressure angle):
   - Pitch radius: r_p = m * z / 2
   - Tip radius:   r_a = m * (z + 2) / 2
   - Root radius:  r_f = m * (z - 2.5) / 2
   - Hub wall:     r_f >= shaft_radius + min_hub_wall
   - Face width:   min_face_width_mm <= face_width_mm <= min(max_face_width_mm, layer_thickness_mm)
2. Purely Geometric Meshing & Clearances (same axial layer):
   - Two gears on the SAME layer mesh IFF they have IDENTICAL module m AND center distance d satisfies |d - m*(z1+z2)/2| <= mesh_tolerance_mm.
   - Any non-meshing pair on the same layer MUST have d >= r_a1 + r_a2 + min_clearance_mm.
   - Shafts span continuously from min(port_layer, gear_layers) to max(port_layer, gear_layers). Passing shafts MUST clear all other gears on intermediate layers by r_a + r_shaft + min_clearance_mm.
   - All gears (tip circle) and shafts must stay inside [wall_clearance, W-wall_clearance] x [wall_clearance, H-wall_clearance] and clear all obstacles on affected layers by radius + min_clearance_mm.
3. Kinematics & Parity:
   - Each external spur mesh reverses spin direction: omega_2 = -(z_1 / z_2) * omega_1.
   - Coaxial gears on the SAME shaft rotate at identical angular velocity (compound gear!).
   - Closed gear loops with inconsistent speed ratios cause a KINEMATIC_LOCK error.
   - Every fixed input/output port shaft MUST appear in "shafts" with exact (x_mm, y_mm, radius_mm).
4. Torque, Efficiency & Lewis Bending Stress:
   - Each mesh transmits power with efficiency eta (default 0.98). Required input torque must not exceed max_torque_nm.
   - Tangential force F_t = (T * 1000) / r_p [N]. Pitch velocity v = pi * 2*r_p * |RPM| / 60000 [m/s].
   - AGMA velocity factor K_v = (6.1 + v) / 6.1.
   - Lewis bending stress sigma = K_v * F_t / (min(b1,b2) * m * Y(z)) [MPa].
   - Safety factor SF = allowable_bending_mpa / sigma >= min_safety_factor.
   - Hertzian contact/pitting stress (enforced when min_contact_safety_factor > 0):
     sigma_H = C_p * sqrt((K_v * F_t / (b_eff * d_p_min)) * ((u + 1) / u)) [MPa], where d_p_min = 2*min(r_p1, r_p2), u = max(z1, z2)/min(z1, z2), and contact_sf = allowable_contact_mpa / sigma_H >= min_contact_safety_factor.
   - 2D vector bearing radial load (enforced when max_bearing_load_n > 0):
     Each loaded mesh applies separating radial force F_r = F_t * tan(20 deg) along the center line and tangential force F_t perpendicular to it (action on driven shaft, equal-and-opposite reaction on driver); resultant F_bearing = hypot(sum(Fx), sum(Fy)) <= max_bearing_load_n on every shaft.

OUTPUT FORMAT:
Return ONLY a single valid JSON object matching this schema (no prose outside JSON or code block):
{
  "shafts": [{"id": "input", "x_mm": 40.0, "y_mm": 60.0, "radius_mm": 5.0}],
  "gears":  [{"id": "g1", "shaft_id": "input", "layer": 0, "module_mm": 2.0, "teeth": 20, "face_width_mm": 10.0}]
}"""


def main() -> None:
    verifier_src = (KAGGLE_DIR / "gearbench_verifier_py.py").read_text(encoding="utf-8")
    verifier_src = verifier_src.replace("from __future__ import annotations\n", "")
    specs = [json.loads(p.read_text(encoding="utf-8")) for p in SPEC_FILES]
    specs_json = json.dumps(specs, indent=2)

    out = f'''"""Self-contained Kaggle Benchmarks remote task for GearBench Frontier Hard (Tiers 5-8).

Push privately via:
  kaggle b t push gearbench-hard -f gearbench_hard_remote.py --wait
Run against frontier models via:
  kaggle b t run gearbench-hard -m gemini-4-neon -m claude-opus-5-5-default -m gpt-6.3-astra -m grok-4.7 --wait
"""

from __future__ import annotations

from collections import Counter
import kaggle_benchmarks as kbench

{verifier_src}

SYSTEM_PROMPT = {SYSTEM_PROMPT!r}

EMBEDDED_SPECS = json.loads({specs_json!r})


def build_prompt(spec: dict[str, Any]) -> str:
    spec_str = json.dumps(spec, indent=2)
    return (
        SYSTEM_PROMPT
        + "\\n\\nDesign a valid 2.5D spur gearbox satisfying every constraint in the following GearBench TaskSpec. "
        + "Return ONLY the JSON Design object.\\n\\n```json\\n"
        + spec_str
        + "\\n```"
    )


@kbench.task(
    name="gearbench-hard",
    description="GearBench v1.1 Frontier Hard (Tiers 5-8): Deterministic 2.5D spur gearbox synthesis with dense obstacle labyrinths, Hertzian contact stress, and 2D vector bearing loads.",
)
def gearbench_hard(llm) -> float:
    passed = 0
    scores: list[float] = []

    for spec in EMBEDDED_SPECS:
        tid = spec["id"]
        tier = spec["tier"]
        prompt = build_prompt(spec)
        try:
            with kbench.chats.new(tid):
                reply = llm.prompt(prompt)
            design = extract_design_json(reply)
            res = evaluate_design(spec, design)
            ok = bool(res["feasible"])
            sc = float(res["score"]["total_score"])
            errs = [d["code"] for d in res["diagnostics"] if d["severity"] == "ERROR"]
            top = ", ".join(f"{{k}}x{{v}}" for k, v in Counter(errs).most_common(4)) or "PASS"
        except Exception as exc:
            ok = False
            sc = 0.0
            errs = ["PARSE_OR_RUNTIME_ERROR"]
            top = f"{{type(exc).__name__}}: {{str(exc)[:100]}}"

        if ok:
            passed += 1
        scores.append(sc)
        print(f"[GearBench] {{tid}} [T{{tier}}]: feasible={{ok}} score={{sc:.2f}} errs={{len(errs)}} [{{top}}]", flush=True)
        kbench.assertions.assert_true(
            ok,
            expectation=f"{{tid}} (T{{tier}}): feasible (score={{sc:.1f}}/100, {{top}})",
        )

    pass_rate = passed / float(len(EMBEDDED_SPECS))
    mean_score = sum(scores) / float(len(scores))
    print(f"[GearBench SUMMARY] Pass@1={{passed}}/{{len(EMBEDDED_SPECS)}} ({{100.0*pass_rate:.1f}}%) | MeanScore={{mean_score:.2f}}/100", flush=True)
    return pass_rate


if __name__ == "__main__":
    gearbench_hard.run(kbench.llm)
'''
    # Also ensure top-level execution when Kaggle imports/runs the script directly!
    out = out.replace('if __name__ == "__main__":\n    gearbench_hard.run(kbench.llm)\n', 'gearbench_hard.run(kbench.llm)\n')
    target = KAGGLE_DIR / "gearbench_hard_remote.py"
    target.write_text(out, encoding="utf-8")
    print(f"Generated {target} ({len(out)} bytes, {len(specs)} embedded specs)")


if __name__ == "__main__":
    main()
