"""Self-contained Kaggle Benchmarks remote task for GearBench Frontier Hard (Tiers 5-8).

Push privately via:
  kaggle b t push gearbench-hard -f gearbench_hard_remote.py --wait
Run against frontier models via:
  kaggle b t run gearbench-hard -m gemini-4-neon -m claude-opus-5-5-default -m gpt-6.3-astra -m grok-4.7 --wait
"""

from __future__ import annotations

from collections import Counter
import kaggle_benchmarks as kbench

"""Pure-Python exact mirror of GearBench Go physics verifier (internal/physics).

Differentially tested against the compiled Go binary (`gearbench verify --json`)
so self-contained remote Kaggle Benchmarks tasks run identically in air-gapped sandboxes.
"""


import json
import math
from typing import Any

PORT_POS_TOL = 1e-3
PORT_RAD_TOL = 1e-3
MODULE_EQ_TOL = 1e-6
FLOAT_ZERO_TOL = 1e-9

LEWIS_TABLE = [
    (12.0, 0.245),
    (13.0, 0.261),
    (14.0, 0.277),
    (15.0, 0.290),
    (16.0, 0.296),
    (17.0, 0.303),
    (18.0, 0.309),
    (19.0, 0.314),
    (20.0, 0.322),
    (21.0, 0.328),
    (22.0, 0.331),
    (24.0, 0.337),
    (26.0, 0.346),
    (28.0, 0.353),
    (30.0, 0.359),
    (34.0, 0.371),
    (38.0, 0.384),
    (43.0, 0.397),
    (50.0, 0.409),
    (60.0, 0.422),
    (75.0, 0.435),
    (100.0, 0.447),
    (150.0, 0.460),
    (300.0, 0.472),
    (400.0, 0.480),
]


def _is_finite(v: Any) -> bool:
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(float(v))


def _dir_sign(d: str) -> float:
    if d == "CCW":
        return 1.0
    if d == "CW":
        return -1.0
    return 0.0


def _dir_from_signed(rpm: float) -> str:
    return "CW" if rpm < 0 else "CCW"


def _blocks_layer(obs: dict[str, Any], layer: int) -> bool:
    layers = obs.get("layers") or []
    return len(layers) == 0 or layer in layers


def _circle_rect_dist(cx: float, cy: float, rx: float, ry: float, rw: float, rh: float) -> float:
    clx = max(rx, min(cx, rx + rw))
    cly = max(ry, min(cy, ry + rh))
    return math.hypot(cx - clx, cy - cly)


def _lewis_y(teeth: int) -> float:
    if teeth <= 0:
        return 0.0
    z = float(teeth)
    if z <= LEWIS_TABLE[0][0]:
        return max(0.10, LEWIS_TABLE[0][1] - 0.015 * (LEWIS_TABLE[0][0] - z))
    if z >= LEWIS_TABLE[-1][0]:
        return LEWIS_TABLE[-1][1]
    for i in range(len(LEWIS_TABLE) - 1):
        z0, y0 = LEWIS_TABLE[i]
        z1, y1 = LEWIS_TABLE[i + 1]
        if z0 <= z <= z1 and z1 > z0:
            return y0 + ((z - z0) / (z1 - z0)) * (y1 - y0)
    return LEWIS_TABLE[-1][1]


def _round2(v: float) -> float:
    return math.floor(v * 100.0 + 0.5) / 100.0 if v >= 0 else -math.floor(-v * 100.0 + 0.5) / 100.0


def extract_design_json(text: str) -> dict[str, Any]:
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
        o = candidate.find("{")
        c = candidate.rfind("}")
        if o >= 0 and c > o:
            candidate = candidate[o : c + 1]
    parsed = json.loads(candidate)
    if not isinstance(parsed, dict):
        raise ValueError("design JSON must be an object")
    return parsed


def evaluate_design(spec: dict[str, Any], design: dict[str, Any]) -> dict[str, Any]:
    chassis = spec["chassis"]
    cons = spec["constraints"]
    mat = spec.get("material") or {}
    in_spec = spec["input"]
    out_specs = spec.get("outputs") or []
    obstacles = spec.get("obstacles") or []
    baseline = spec.get("reference_baseline") or {}

    raw_shafts = design.get("shafts") or []
    raw_gears = design.get("gears") or []

    diags: list[dict[str, Any]] = []
    viol_gears: set[str] = set()
    viol_shafts: set[str] = set()
    schema_fatal = False

    def add_diag(code: str, cat: str, sev: str, msg: str, entities: list[str] | None = None) -> None:
        diags.append({"code": code, "category": cat, "severity": sev, "entities": entities or [], "message": msg})

    shafts_by_id: dict[str, dict[str, Any]] = {}
    for s in raw_shafts:
        if not isinstance(s, dict):
            schema_fatal = True
            add_diag("EMPTY_SHAFT_ID", "SCHEMA", "ERROR", "non-object shaft")
            continue
        sid = str(s.get("id", ""))
        if not sid:
            schema_fatal = True
            add_diag("EMPTY_SHAFT_ID", "SCHEMA", "ERROR", "shaft has empty id")
            continue
        if sid in shafts_by_id:
            schema_fatal = True
            add_diag("DUPLICATE_SHAFT_ID", "SCHEMA", "ERROR", f"duplicate shaft {sid}", [sid])
            continue
        sx, sy, sr = s.get("x_mm", 0.0), s.get("y_mm", 0.0), s.get("radius_mm", 0.0)
        if not (_is_finite(sx) and _is_finite(sy) and _is_finite(sr)):
            schema_fatal = True
            viol_shafts.add(sid)
            add_diag("NON_FINITE_SHAFT_VALUE", "SCHEMA", "ERROR", f"non-finite shaft {sid}", [sid])
            continue
        sx, sy, sr = float(sx), float(sy), float(sr)
        if sr < cons["min_shaft_radius_mm"] - FLOAT_ZERO_TOL or sr > cons["max_shaft_radius_mm"] + FLOAT_ZERO_TOL:
            viol_shafts.add(sid)
            add_diag("SHAFT_RADIUS_OUT_OF_RANGE", "SCHEMA", "ERROR", f"shaft {sid} radius out of range", [sid])
        shafts_by_id[sid] = {
            "id": sid,
            "x": sx,
            "y": sy,
            "r": sr,
            "min_layer": int(chassis["num_layers"]),
            "max_layer": -1,
            "has_gear": False,
        }
    sorted_sids = sorted(shafts_by_id.keys())

    def check_port(pid: str, px: float, py: float, pr: float, player: int, role: str) -> None:
        sm = shafts_by_id.get(pid)
        if sm is None:
            add_diag("MISSING_PORT_SHAFT", "SCHEMA", "ERROR", f"missing {role} shaft {pid}", [pid])
            return
        sm["min_layer"] = min(sm["min_layer"], player)
        sm["max_layer"] = max(sm["max_layer"], player)
        if math.hypot(sm["x"] - px, sm["y"] - py) > PORT_POS_TOL:
            viol_shafts.add(pid)
            add_diag("PORT_SHAFT_POSITION_MISMATCH", "GEOMETRY", "ERROR", f"{role} shaft {pid} shifted", [pid])
        if abs(sm["r"] - pr) > PORT_RAD_TOL:
            viol_shafts.add(pid)
            add_diag("PORT_SHAFT_RADIUS_MISMATCH", "GEOMETRY", "ERROR", f"{role} shaft {pid} radius mismatch", [pid])

    check_port(in_spec["shaft_id"], float(in_spec["x_mm"]), float(in_spec["y_mm"]), float(in_spec["shaft_radius_mm"]), int(in_spec["port_layer"]), "input")
    for o in out_specs:
        check_port(o["shaft_id"], float(o["x_mm"]), float(o["y_mm"]), float(o["shaft_radius_mm"]), int(o["port_layer"]), "output")

    allowed_mods = [float(m) for m in cons["allowed_modules_mm"]]
    gears_by_id: dict[str, dict[str, Any]] = {}
    max_fw = min(float(cons["max_face_width_mm"]), float(chassis["layer_thickness_mm"]))

    for g in raw_gears:
        if not isinstance(g, dict):
            schema_fatal = True
            add_diag("EMPTY_GEAR_ID", "SCHEMA", "ERROR", "non-object gear")
            continue
        gid = str(g.get("id", ""))
        if not gid:
            schema_fatal = True
            add_diag("EMPTY_GEAR_ID", "SCHEMA", "ERROR", "empty gear id")
            continue
        if gid in gears_by_id:
            schema_fatal = True
            add_diag("DUPLICATE_GEAR_ID", "SCHEMA", "ERROR", f"duplicate gear {gid}", [gid])
            continue
        mod = g.get("module_mm", 0.0)
        fw = g.get("face_width_mm", 0.0)
        teeth = g.get("teeth", 0)
        layer = g.get("layer", -1)
        sid = str(g.get("shaft_id", ""))
        if not (_is_finite(mod) and _is_finite(fw) and isinstance(teeth, int) and not isinstance(teeth, bool) and isinstance(layer, int) and not isinstance(layer, bool)):
            schema_fatal = True
            viol_gears.add(gid)
            add_diag("NON_FINITE_GEAR_VALUE", "SCHEMA", "ERROR", f"invalid gear value {gid}", [gid])
            continue
        mod, fw = float(mod), float(fw)
        sm = shafts_by_id.get(sid)
        if sm is None:
            viol_gears.add(gid)
            add_diag("UNKNOWN_SHAFT_REF", "SCHEMA", "ERROR", f"unknown shaft {sid}", [gid, sid])
            continue
        if layer < 0 or layer >= int(chassis["num_layers"]):
            viol_gears.add(gid)
            add_diag("LAYER_OUT_OF_RANGE", "SCHEMA", "ERROR", f"gear {gid} layer {layer} out of range", [gid])
            continue
        if not any(abs(mod - a) <= MODULE_EQ_TOL for a in allowed_mods):
            viol_gears.add(gid)
            add_diag("DISALLOWED_MODULE", "SCHEMA", "ERROR", f"gear {gid} disallowed module {mod}", [gid])
        if teeth < int(cons["min_teeth"]) or teeth > int(cons["max_teeth"]):
            viol_gears.add(gid)
            add_diag("TEETH_OUT_OF_RANGE", "SCHEMA", "ERROR", f"gear {gid} teeth {teeth} out of range", [gid])
        if fw < float(cons["min_face_width_mm"]) - FLOAT_ZERO_TOL or fw > max_fw + FLOAT_ZERO_TOL:
            viol_gears.add(gid)
            add_diag("FACE_WIDTH_OUT_OF_RANGE", "SCHEMA", "ERROR", f"gear {gid} face width {fw} out of range [..{max_fw}]", [gid])

        rp = mod * teeth / 2.0
        ra = mod * (teeth + 2.0) / 2.0
        rf = mod * (teeth - 2.5) / 2.0
        if rf < sm["r"] + float(cons["min_hub_wall_mm"]) - FLOAT_ZERO_TOL:
            viol_gears.add(gid)
            add_diag("INSUFFICIENT_HUB_WALL", "GEOMETRY", "ERROR", f"gear {gid} hub wall too thin", [gid, sid])

        gears_by_id[gid] = {
            "id": gid,
            "shaft_id": sid,
            "layer": layer,
            "mod": mod,
            "teeth": teeth,
            "fw": fw,
            "rp": rp,
            "ra": ra,
            "rf": rf,
        }
        sm["has_gear"] = True
        sm["min_layer"] = min(sm["min_layer"], layer)
        sm["max_layer"] = max(sm["max_layer"], layer)

    sorted_gids = sorted(gears_by_id.keys())
    if cons.get("max_gears", 0) > 0 and len(sorted_gids) > int(cons["max_gears"]):
        add_diag("GEAR_COUNT_EXCEEDED", "BUDGET", "ERROR", f"{len(sorted_gids)} gears > max {cons['max_gears']}")

    for sid in sorted_sids:
        sm = shafts_by_id[sid]
        if not sm["has_gear"]:
            viol_shafts.add(sid)
            add_diag("EMPTY_SHAFT", "SCHEMA", "ERROR", f"shaft {sid} has no gears", [sid])
            if sm["max_layer"] < sm["min_layer"]:
                sm["min_layer"], sm["max_layer"] = 0, 0

    wc = float(chassis["wall_clearance_mm"])
    mc = float(cons["min_clearance_mm"])
    cw, ch = float(chassis["width_mm"]), float(chassis["height_mm"])

    for sid in sorted_sids:
        sm = shafts_by_id[sid]
        sx, sy, sr = sm["x"], sm["y"], sm["r"]
        if sx - sr < wc - FLOAT_ZERO_TOL or sx + sr > cw - wc + FLOAT_ZERO_TOL or sy - sr < wc - FLOAT_ZERO_TOL or sy + sr > ch - wc + FLOAT_ZERO_TOL:
            viol_shafts.add(sid)
            add_diag("SHAFT_OUT_OF_CHASSIS", "GEOMETRY", "ERROR", f"shaft {sid} out of chassis", [sid])
        for obs in obstacles:
            for l in range(sm["min_layer"], sm["max_layer"] + 1):
                if not _blocks_layer(obs, l):
                    continue
                if _circle_rect_dist(sx, sy, float(obs["x_mm"]), float(obs["y_mm"]), float(obs["width_mm"]), float(obs["height_mm"])) < sr + mc - FLOAT_ZERO_TOL:
                    viol_shafts.add(sid)
                    add_diag("SHAFT_OBSTACLE_COLLISION", "GEOMETRY", "ERROR", f"shaft {sid} hits {obs['id']}", [sid, obs["id"]])
                    break

    for i in range(len(sorted_sids)):
        s1 = shafts_by_id[sorted_sids[i]]
        for j in range(i + 1, len(sorted_sids)):
            s2 = shafts_by_id[sorted_sids[j]]
            if s1["max_layer"] < s2["min_layer"] or s2["max_layer"] < s1["min_layer"]:
                continue
            if math.hypot(s1["x"] - s2["x"], s1["y"] - s2["y"]) < s1["r"] + s2["r"] + mc - FLOAT_ZERO_TOL:
                viol_shafts.add(s1["id"])
                viol_shafts.add(s2["id"])
                add_diag("SHAFT_SHAFT_COLLISION", "GEOMETRY", "ERROR", f"shafts {s1['id']} and {s2['id']} collide", [s1["id"], s2["id"]])

    gears_by_layer: dict[int, list[dict[str, Any]]] = {}
    for gid in sorted_gids:
        g = gears_by_id[gid]
        sm = shafts_by_id[g["shaft_id"]]
        sx, sy, ra = sm["x"], sm["y"], g["ra"]
        gears_by_layer.setdefault(g["layer"], []).append(g)

        if min(sx - ra - wc, cw - wc - (sx + ra), sy - ra - wc, ch - wc - (sy + ra)) < -FLOAT_ZERO_TOL:
            viol_gears.add(gid)
            add_diag("GEAR_OUT_OF_CHASSIS", "GEOMETRY", "ERROR", f"gear {gid} out of chassis", [gid])
        for obs in obstacles:
            if not _blocks_layer(obs, g["layer"]):
                continue
            if _circle_rect_dist(sx, sy, float(obs["x_mm"]), float(obs["y_mm"]), float(obs["width_mm"]), float(obs["height_mm"])) < ra + mc - FLOAT_ZERO_TOL:
                viol_gears.add(gid)
                add_diag("GEAR_OBSTACLE_COLLISION", "GEOMETRY", "ERROR", f"gear {gid} hits {obs['id']}", [gid, obs["id"]])
        for osid in sorted_sids:
            if osid == g["shaft_id"]:
                continue
            other = shafts_by_id[osid]
            if g["layer"] < other["min_layer"] or g["layer"] > other["max_layer"]:
                continue
            if math.hypot(sx - other["x"], sy - other["y"]) < ra + other["r"] + mc - FLOAT_ZERO_TOL:
                viol_gears.add(gid)
                viol_shafts.add(osid)
                add_diag("GEAR_PASSING_SHAFT_COLLISION", "GEOMETRY", "ERROR", f"gear {gid} hits passing shaft {osid}", [gid, osid])

    meshes: list[dict[str, Any]] = []
    mesh_tol = float(cons["mesh_tolerance_mm"])
    for layer in range(int(chassis["num_layers"])):
        lg = gears_by_layer.get(layer) or []
        for i in range(len(lg)):
            g1 = lg[i]
            s1 = shafts_by_id[g1["shaft_id"]]
            for j in range(i + 1, len(lg)):
                g2 = lg[j]
                s2 = shafts_by_id[g2["shaft_id"]]
                if g1["shaft_id"] == g2["shaft_id"]:
                    viol_gears.add(g1["id"])
                    viol_gears.add(g2["id"])
                    add_diag("SAME_SHAFT_LAYER_COLLISION", "GEOMETRY", "ERROR", f"same shaft layer {g1['id']}/{g2['id']}", [g1["id"], g2["id"], g1["shaft_id"]])
                    continue
                d = math.hypot(s1["x"] - s2["x"], s1["y"] - s2["y"])
                same_mod = abs(g1["mod"] - g2["mod"]) <= MODULE_EQ_TOL
                ideal_c = g1["rp"] + g2["rp"]
                dist_err = d - ideal_c
                if same_mod and abs(dist_err) <= mesh_tol + FLOAT_ZERO_TOL:
                    meshes.append({
                        "gear_a": g1["id"],
                        "gear_b": g2["id"],
                        "shaft_a": g1["shaft_id"],
                        "shaft_b": g2["shaft_id"],
                        "layer": layer,
                        "mod": g1["mod"],
                    })
                    continue
                min_non_mesh = g1["ra"] + g2["ra"] + mc
                if d < min_non_mesh - FLOAT_ZERO_TOL:
                    if not same_mod:
                        code = "MODULE_MISMATCH_COLLISION"
                    elif abs(dist_err) <= 2.5 * g1["mod"]:
                        code = "MESH_TOLERANCE_VIOLATION"
                    else:
                        code = "GEAR_CLEARANCE_COLLISION"
                    viol_gears.add(g1["id"])
                    viol_gears.add(g2["id"])
                    add_diag(code, "GEOMETRY", "ERROR", f"{code} {g1['id']}-{g2['id']}", [g1["id"], g2["id"]])

    # Kinematics
    shaft_res: dict[str, dict[str, Any]] = {
        sid: {"id": sid, "connected": False, "signed_rpm": 0.0, "abs_rpm": 0.0, "dir": "", "depth": -1}
        for sid in sorted_sids
    }
    adj: dict[str, list[tuple[int, str, str, str, float]]] = {sid: [] for sid in sorted_sids}
    for idx, m in enumerate(meshes):
        gA, gB = gears_by_id[m["gear_a"]], gears_by_id[m["gear_b"]]
        if gA["teeth"] > 0 and gB["teeth"] > 0:
            adj[m["shaft_a"]].append((idx, m["shaft_b"], gA["id"], gB["id"], -float(gA["teeth"]) / float(gB["teeth"])))
            adj[m["shaft_b"]].append((idx, m["shaft_a"], gB["id"], gA["id"], -float(gB["teeth"]) / float(gA["teeth"])))

    has_lock = False
    bfs_order: list[str] = []
    upstream_meshes: dict[str, list[int]] = {}
    in_sid = in_spec["shaft_id"]
    if in_sid in shaft_res:
        in_rpm = float(in_spec["rpm"]) * _dir_sign(in_spec["direction"])
        sr = shaft_res[in_sid]
        sr["connected"] = True
        sr["signed_rpm"] = in_rpm
        sr["abs_rpm"] = abs(in_rpm)
        sr["dir"] = _dir_from_signed(in_rpm)
        sr["depth"] = 0
        bfs_order.append(in_sid)
        seen_mesh = [False] * len(meshes)
        head = 0
        while head < len(bfs_order):
            u = bfs_order[head]
            head += 1
            u_res = shaft_res[u]
            for midx, v, gf, gt, ratio in adj[u]:
                v_res = shaft_res[v]
                exp_rpm = u_res["signed_rpm"] * ratio
                if not v_res["connected"]:
                    v_res["connected"] = True
                    v_res["signed_rpm"] = exp_rpm
                    v_res["abs_rpm"] = abs(exp_rpm)
                    v_res["dir"] = _dir_from_signed(exp_rpm)
                    v_res["depth"] = u_res["depth"] + 1
                    upstream_meshes.setdefault(v, []).append(midx)
                    seen_mesh[midx] = True
                    bfs_order.append(v)
                    continue
                if seen_mesh[midx]:
                    continue
                seen_mesh[midx] = True
                rel_tol = 1e-5 * max(1.0, abs(v_res["signed_rpm"]))
                if abs(v_res["signed_rpm"] - exp_rpm) > rel_tol:
                    has_lock = True
                    add_diag("KINEMATIC_LOCK", "KINEMATICS", "ERROR", f"lock {u}-{v}", [u, v, gf, gt])
                else:
                    if v_res["depth"] == u_res["depth"] + 1:
                        upstream_meshes.setdefault(v, []).append(midx)
                    add_diag("REDUNDANT_KINEMATIC_LOOP", "KINEMATICS", "WARNING", f"redundant loop {gf}-{gt}", [u, v, gf, gt])

    for sid in sorted_sids:
        if not shaft_res[sid]["connected"] and sid != in_sid:
            add_diag("DISCONNECTED_SHAFT", "KINEMATICS", "ERROR", f"disconnected shaft {sid}", [sid])

    out_reports: list[dict[str, Any]] = []
    for o in out_specs:
        osid = o["shaft_id"]
        sr = shaft_res.get(osid)
        if sr is None or not sr["connected"]:
            add_diag("OUTPUT_DISCONNECTED", "KINEMATICS", "ERROR", f"output {osid} disconnected", [osid])
            out_reports.append({"shaft_id": osid, "connected": False, "dir_match": False, "within_tol": False, "err_pct": 0.0, "power": 0.0})
            continue
        tgt_rpm = float(o["target_rpm"])
        err_pct = abs(sr["abs_rpm"] - tgt_rpm) / tgt_rpm * 100.0 if tgt_rpm > 0 else 0.0
        dir_match = sr["dir"] == o["direction"]
        within_tol = err_pct <= float(o["rpm_tolerance_pct"]) + 1e-9
        power = float(o["required_torque_nm"]) * (2.0 * math.pi * sr["abs_rpm"] / 60.0)
        if not dir_match:
            add_diag("OUTPUT_WRONG_DIRECTION", "KINEMATICS", "ERROR", f"output {osid} wrong dir", [osid])
        if not within_tol:
            add_diag("OUTPUT_RPM_OUT_OF_TOLERANCE", "KINEMATICS", "ERROR", f"output {osid} rpm err {err_pct:.3f}%", [osid])
        out_reports.append({"shaft_id": osid, "connected": True, "dir_match": dir_match, "within_tol": within_tol, "err_pct": err_pct, "power": power})

    # Stress & mass
    rho = float(mat.get("density_g_per_mm3") or 7.85e-3)
    allow_mpa = float(mat.get("allowable_bending_mpa") or 250.0)
    allow_contact_mpa = float(mat.get("allowable_contact_mpa") or 950.0)
    cp = float(mat.get("elastic_coeff_cp") or 191.0)
    eta = float(cons.get("mesh_efficiency") or 0.98)
    if eta <= 0 or eta > 1.0:
        eta = 0.98
    tan20 = math.tan(20.0 * math.pi / 180.0)

    total_mass = 0.0
    for gid in sorted_gids:
        g = gears_by_id[gid]
        sm = shafts_by_id[g["shaft_id"]]
        area = max(0.0, math.pi * (g["rp"] ** 2 - sm["r"] ** 2))
        total_mass += area * g["fw"] * rho
    for sid in sorted_sids:
        sm = shafts_by_id[sid]
        layers = max(1, sm["max_layer"] - sm["min_layer"] + 1)
        total_mass += math.pi * (sm["r"] ** 2) * (layers * float(chassis["layer_thickness_mm"])) * rho

    max_mass = float(cons.get("max_mass_grams") or 0.0)
    if max_mass > 0 and total_mass > max_mass + FLOAT_ZERO_TOL:
        add_diag("MASS_BUDGET_EXCEEDED", "BUDGET", "ERROR", f"mass {total_mass:.2f} > {max_mass:.2f}")

    max_gear_stress: dict[str, float] = {}
    bearing_fx: dict[str, float] = {sid: 0.0 for sid in sorted_sids}
    bearing_fy: dict[str, float] = {sid: 0.0 for sid in sorted_sids}
    req_in_torque = 0.0
    min_contact_sf = float("inf")
    max_bearing_load = 0.0

    if not has_lock and bfs_order:
        power_need: dict[str, float] = {}
        for orep in out_reports:
            if orep["connected"] and orep["power"] > 0:
                power_need[orep["shaft_id"]] = power_need.get(orep["shaft_id"], 0.0) + orep["power"]
        for i in range(len(bfs_order) - 1, -1, -1):
            v = bfs_order[i]
            p_need = power_need.get(v, 0.0)
            if v == in_sid:
                omega_in = 2.0 * math.pi * abs(float(in_spec["rpm"])) / 60.0
                if omega_in > 0:
                    req_in_torque = p_need / omega_in
                continue
            if p_need <= 0:
                continue
            parents = upstream_meshes.get(v) or []
            if not parents:
                continue
            per_drawn = (p_need / float(len(parents))) / eta
            for midx in parents:
                m = meshes[midx]
                if m["shaft_a"] == v:
                    u_sid = m["shaft_b"]
                    g_drive, g_driven = gears_by_id[m["gear_b"]], gears_by_id[m["gear_a"]]
                else:
                    u_sid = m["shaft_a"]
                    g_drive, g_driven = gears_by_id[m["gear_a"]], gears_by_id[m["gear_b"]]
                power_need[u_sid] = power_need.get(u_sid, 0.0) + per_drawn
                u_res = shaft_res[u_sid]
                omega_u = 2.0 * math.pi * u_res["abs_rpm"] / 60.0
                rp_drive = g_drive["rp"]
                if omega_u > 0 and rp_drive > 0:
                    t_drive = per_drawn / omega_u
                    ft = (t_drive * 1000.0) / rp_drive
                    v_pitch = math.pi * (2.0 * rp_drive) * u_res["abs_rpm"] / 60000.0
                    kv = (6.1 + abs(v_pitch)) / 6.1
                    b_eff = min(g_drive["fw"], g_driven["fw"])
                    if b_eff > 0 and g_drive["mod"] > 0 and g_driven["mod"] > 0:
                        y1, y2 = _lewis_y(g_drive["teeth"]), _lewis_y(g_driven["teeth"])
                        if b_eff * g_drive["mod"] * y1 > 0:
                            s1 = kv * ft / (b_eff * g_drive["mod"] * y1)
                            max_gear_stress[g_drive["id"]] = max(max_gear_stress.get(g_drive["id"], 0.0), s1)
                        if b_eff * g_driven["mod"] * y2 > 0:
                            s2 = kv * ft / (b_eff * g_driven["mod"] * y2)
                            max_gear_stress[g_driven["id"]] = max(max_gear_stress.get(g_driven["id"], 0.0), s2)

                    dp_min = 2.0 * min(rp_drive, g_driven["rp"])
                    z_min = float(min(g_drive["teeth"], g_driven["teeth"]))
                    z_max = float(max(g_drive["teeth"], g_driven["teeth"]))
                    if b_eff > 0 and dp_min > 0 and z_min > 0 and ft > 0 and kv > 0 and cp > 0:
                        u_ratio = z_max / z_min
                        radicand = (kv * ft / (b_eff * dp_min)) * ((u_ratio + 1.0) / u_ratio)
                        if radicand > 0:
                            sigma_h = cp * math.sqrt(radicand)
                            if sigma_h > 0:
                                csf = allow_contact_mpa / sigma_h
                                min_contact_sf = min(min_contact_sf, csf)
                                req_csf = float(cons.get("min_contact_safety_factor") or 0.0)
                                if req_csf > 0 and csf < req_csf - 1e-6:
                                    add_diag("CONTACT_STRESS_FAILURE", "STRESS", "ERROR", f"mesh {g_drive['id']}-{g_driven['id']} contact SF {csf:.2f} < {req_csf:.2f}", [g_drive["id"], g_driven["id"]])

                    u_meta, v_meta = shafts_by_id[u_sid], shafts_by_id[v]
                    if ft > 0:
                        dx, dy = v_meta["x"] - u_meta["x"], v_meta["y"] - u_meta["y"]
                        dist = math.hypot(dx, dy)
                        if dist > 0:
                            ux, uy = dx / dist, dy / dist
                            fr = ft * tan20
                            spin = -1.0 if u_res["signed_rpm"] < 0 else 1.0
                            tux, tuy = -spin * uy, spin * ux
                            fx_v = fr * ux + ft * tux
                            fy_v = fr * uy + ft * tuy
                            bearing_fx[v] += fx_v
                            bearing_fy[v] += fy_v
                            bearing_fx[u_sid] -= fx_v
                            bearing_fy[u_sid] -= fy_v

        max_bl_limit = float(cons.get("max_bearing_load_n") or 0.0)
        for sid in sorted_sids:
            fb = math.hypot(bearing_fx[sid], bearing_fy[sid])
            max_bearing_load = max(max_bearing_load, fb)
            if max_bl_limit > 0 and fb > max_bl_limit + 1e-6:
                add_diag("BEARING_LOAD_EXCEEDED", "STRESS", "ERROR", f"shaft {sid} bearing load {fb:.1f}N > {max_bl_limit:.1f}N", [sid])

        max_in_t = float(in_spec.get("max_torque_nm") or 0.0)
        if max_in_t > 0 and req_in_torque > max_in_t + 1e-6:
            add_diag("INPUT_TORQUE_EXCEEDED", "STRESS", "ERROR", f"input torque {req_in_torque:.3f} > {max_in_t:.3f}", [in_sid])

    min_sf = float("inf")
    stressed_total = 0
    stressed_safe = 0
    req_sf = float(cons["min_safety_factor"])
    for gid in sorted_gids:
        sigma = max_gear_stress.get(gid, 0.0)
        if sigma > 0:
            sf = allow_mpa / sigma
            stressed_total += 1
            min_sf = min(min_sf, sf)
            if sf >= req_sf - 1e-6:
                stressed_safe += 1
            else:
                add_diag("LEWIS_STRESS_FAILURE", "STRESS", "ERROR", f"gear {gid} SF {sf:.2f} < {req_sf:.2f}", [gid, gears_by_id[gid]["shaft_id"]])

    if math.isinf(min_sf):
        min_sf = 0.0
    if math.isinf(min_contact_sf):
        min_contact_sf = 0.0

    err_count = sum(1 for d in diags if d["severity"] == "ERROR")
    feasible = err_count == 0 and len(raw_gears) > 0 and len(raw_shafts) > 0

    # Score breakdown (exact parity with internal/physics/verifier.go)
    geo_score = 0.0
    total_ent = len(sorted_gids) + len(sorted_sids)
    if total_ent > 0 and not schema_fatal:
        bad = sum(1 for gid in sorted_gids if gid in viol_gears) + sum(1 for sid in sorted_sids if sid in viol_shafts)
        geo_score = 25.0 * max(0, total_ent - bad) / float(total_ent)
        for d in diags:
            if d["code"] == "MISSING_PORT_SHAFT":
                geo_score *= 0.5

    kin_score = 0.0
    if out_reports and not has_lock:
        per_out = 25.0 / float(len(out_reports))
        for orep in out_reports:
            if not orep["connected"]:
                continue
            pts = 0.30 + (0.20 if orep["dir_match"] else 0.0)
            pts += 0.50 if orep["within_tol"] else 0.50 * math.exp(-orep["err_pct"] / 20.0)
            kin_score += per_out * pts
        disc = sum(1 for sr in shaft_res.values() if not sr["connected"])
        if disc > 0 and shaft_res:
            kin_score *= float(len(shaft_res) - disc) / float(len(shaft_res))

    stress_score = 0.0
    if not has_lock and stressed_total > 0:
        sf_frac = float(stressed_safe) / float(stressed_total)
        torque_ok = 1.0
        max_in_t = float(in_spec.get("max_torque_nm") or 0.0)
        if max_in_t > 0 and req_in_torque > max_in_t and req_in_torque > 0:
            torque_ok = max(0.0, max_in_t / req_in_torque)
        stress_score = 20.0 * (0.75 * sf_frac + 0.25 * torque_ok)

    feas_bonus = 15.0 if feasible else 0.0
    eff_score = 0.0
    if feasible:
        ref_mass = float(baseline.get("total_mass_grams") or 0.0)
        if ref_mass > 0 and total_mass > 0:
            eff = min(1.25, ref_mass / total_mass)
            eff_score = 15.0 * (eff / 1.25)
        else:
            eff_score = 12.0

    total_score = _round2(geo_score + kin_score + stress_score + feas_bonus + eff_score)
    return {
        "task_id": spec["id"],
        "feasible": feasible,
        "error_count": err_count,
        "diagnostics": diags,
        "score": {
            "geometry_score": _round2(geo_score),
            "kinematics_score": _round2(kin_score),
            "stress_score": _round2(stress_score),
            "feasibility_bonus": feas_bonus,
            "efficiency_score": _round2(eff_score),
            "total_score": total_score,
        },
        "total_mass_grams": total_mass,
        "min_safety_factor": min_sf,
        "min_contact_safety_factor": min_contact_sf,
        "max_bearing_load_n": max_bearing_load,
    }


SYSTEM_PROMPT = 'You are a mechanical gearbox design engineer being evaluated on GearBench (2.5D involute spur gearbox synthesis).\n\nCRITICAL PHYSICAL RULES (verified deterministically from coordinates — no self-declared mesh graph):\n1. Involute Spur Gear Geometry (20-degree pressure angle):\n   - Pitch radius: r_p = m * z / 2\n   - Tip radius:   r_a = m * (z + 2) / 2\n   - Root radius:  r_f = m * (z - 2.5) / 2\n   - Hub wall:     r_f >= shaft_radius + min_hub_wall\n   - Face width:   min_face_width_mm <= face_width_mm <= min(max_face_width_mm, layer_thickness_mm)\n2. Purely Geometric Meshing & Clearances (same axial layer):\n   - Two gears on the SAME layer mesh IFF they have IDENTICAL module m AND center distance d satisfies |d - m*(z1+z2)/2| <= mesh_tolerance_mm.\n   - Any non-meshing pair on the same layer MUST have d >= r_a1 + r_a2 + min_clearance_mm.\n   - Shafts span continuously from min(port_layer, gear_layers) to max(port_layer, gear_layers). Passing shafts MUST clear all other gears on intermediate layers by r_a + r_shaft + min_clearance_mm.\n   - All gears (tip circle) and shafts must stay inside [wall_clearance, W-wall_clearance] x [wall_clearance, H-wall_clearance] and clear all obstacles on affected layers by radius + min_clearance_mm.\n3. Kinematics & Parity:\n   - Each external spur mesh reverses spin direction: omega_2 = -(z_1 / z_2) * omega_1.\n   - Coaxial gears on the SAME shaft rotate at identical angular velocity (compound gear!).\n   - Closed gear loops with inconsistent speed ratios cause a KINEMATIC_LOCK error.\n   - Every fixed input/output port shaft MUST appear in "shafts" with exact (x_mm, y_mm, radius_mm).\n4. Torque, Efficiency & Lewis Bending Stress:\n   - Each mesh transmits power with efficiency eta (default 0.98). Required input torque must not exceed max_torque_nm.\n   - Tangential force F_t = (T * 1000) / r_p [N]. Pitch velocity v = pi * 2*r_p * |RPM| / 60000 [m/s].\n   - AGMA velocity factor K_v = (6.1 + v) / 6.1.\n   - Lewis bending stress sigma = K_v * F_t / (min(b1,b2) * m * Y(z)) [MPa].\n   - Safety factor SF = allowable_bending_mpa / sigma >= min_safety_factor.\n   - Hertzian contact/pitting stress (enforced when min_contact_safety_factor > 0):\n     sigma_H = C_p * sqrt((K_v * F_t / (b_eff * d_p_min)) * ((u + 1) / u)) [MPa], where d_p_min = 2*min(r_p1, r_p2), u = max(z1, z2)/min(z1, z2), and contact_sf = allowable_contact_mpa / sigma_H >= min_contact_safety_factor.\n   - 2D vector bearing radial load (enforced when max_bearing_load_n > 0):\n     Each loaded mesh applies separating radial force F_r = F_t * tan(20 deg) along the center line and tangential force F_t perpendicular to it (action on driven shaft, equal-and-opposite reaction on driver); resultant F_bearing = hypot(sum(Fx), sum(Fy)) <= max_bearing_load_n on every shaft.\n\nOUTPUT FORMAT:\nReturn ONLY a single valid JSON object matching this schema (no prose outside JSON or code block):\n{\n  "shafts": [{"id": "input", "x_mm": 40.0, "y_mm": 60.0, "radius_mm": 5.0}],\n  "gears":  [{"id": "g1", "shaft_id": "input", "layer": 0, "module_mm": 2.0, "teeth": 20, "face_width_mm": 10.0}]\n}'

EMBEDDED_SPECS = json.loads('[\n  {\n    "id": "gb-t5-052026",\n    "version": "1.0.0",\n    "seed": 52026,\n    "tier": 5,\n    "tier_name": "tight-industrial",\n    "description": "Tier 5 (Tight Industrial): Multi-output 4-layer gearbox with layer-specific keep-out obstacles, 0.5% RPM precision, high-torque Lewis stress constraints, and strict mass & gear-count budgets.",\n    "chassis": {\n      "width_mm": 390,\n      "height_mm": 280,\n      "num_layers": 4,\n      "layer_thickness_mm": 14,\n      "wall_clearance_mm": 5\n    },\n    "obstacles": [\n      {\n        "id": "obs_shelf_2",\n        "x_mm": 141.95,\n        "y_mm": 86.25,\n        "width_mm": 26,\n        "height_mm": 26,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_boss_3",\n        "x_mm": 82.32,\n        "y_mm": 7.86,\n        "width_mm": 29.69,\n        "height_mm": 32.67,\n        "layers": [\n          2,\n          3\n        ]\n      }\n    ],\n    "input": {\n      "shaft_id": "input",\n      "x_mm": 59.563,\n      "y_mm": 152.899,\n      "shaft_radius_mm": 5,\n      "port_layer": 0,\n      "rpm": 900,\n      "direction": "CW",\n      "max_torque_nm": 9.007\n    },\n    "outputs": [\n      {\n        "shaft_id": "output_a",\n        "x_mm": 205.331,\n        "y_mm": 210.655,\n        "shaft_radius_mm": 6.5,\n        "port_layer": 2,\n        "target_rpm": 91.746,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.5,\n        "required_torque_nm": 34.31\n      },\n      {\n        "shaft_id": "output_b",\n        "x_mm": 224.656,\n        "y_mm": 113.43,\n        "shaft_radius_mm": 6,\n        "port_layer": 3,\n        "target_rpm": 133.333,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.5,\n        "required_torque_nm": 22.17\n      }\n    ],\n    "material": {\n      "name": "AISI-4140-Alloy-Steel",\n      "density_g_per_mm3": 0.00785,\n      "allowable_bending_mpa": 250,\n      "allowable_contact_mpa": 950,\n      "elastic_coeff_cp": 191\n    },\n    "constraints": {\n      "allowed_modules_mm": [\n        1,\n        1.5,\n        2,\n        2.5,\n        3\n      ],\n      "min_teeth": 12,\n      "max_teeth": 120,\n      "min_face_width_mm": 4,\n      "max_face_width_mm": 14,\n      "min_shaft_radius_mm": 3,\n      "max_shaft_radius_mm": 12,\n      "min_hub_wall_mm": 2,\n      "mesh_tolerance_mm": 0.05,\n      "min_clearance_mm": 1,\n      "mesh_efficiency": 0.98,\n      "min_safety_factor": 1.5,\n      "max_mass_grams": 4628.13,\n      "max_gears": 14\n    },\n    "reference_baseline": {\n      "total_mass_grams": 2892.58,\n      "gear_count": 10,\n      "shaft_count": 6,\n      "min_safety_factor": 2.68,\n      "input_torque_nm": 7.206\n    }\n  },\n  {\n    "id": "gb-t6-062026",\n    "version": "1.0.0",\n    "seed": 62026,\n    "tier": 6,\n    "tier_name": "labyrinth-corridor",\n    "description": "Tier 6 (Labyrinth Corridor): Route a 5-stage 2.5D serpentine gear train across 3 layers through a densely packed obstacle maze with 0.02 mm mesh tolerance, 0.1% RPM precision, Hertzian contact stress limit, and tight mass/gear budgets.",\n    "chassis": {\n      "width_mm": 380,\n      "height_mm": 260,\n      "num_layers": 3,\n      "layer_thickness_mm": 12,\n      "wall_clearance_mm": 5\n    },\n    "obstacles": [\n      {\n        "id": "obs_corridor_1",\n        "x_mm": 202.83,\n        "y_mm": 137.25,\n        "width_mm": 28,\n        "height_mm": 18\n      },\n      {\n        "id": "obs_corridor_2",\n        "x_mm": 111.9,\n        "y_mm": 116.97,\n        "width_mm": 16,\n        "height_mm": 16,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_corridor_3",\n        "x_mm": 109.65,\n        "y_mm": 136.75,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_pocket_4",\n        "x_mm": 37.87,\n        "y_mm": 174.86,\n        "width_mm": 16,\n        "height_mm": 22\n      },\n      {\n        "id": "obs_pocket_5",\n        "x_mm": 185.06,\n        "y_mm": 23.77,\n        "width_mm": 22,\n        "height_mm": 16\n      },\n      {\n        "id": "obs_pocket_6",\n        "x_mm": 246.69,\n        "y_mm": 157.41,\n        "width_mm": 16,\n        "height_mm": 22,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_pocket_7",\n        "x_mm": 58.87,\n        "y_mm": 33.49,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_pocket_8",\n        "x_mm": 146.08,\n        "y_mm": 184.52,\n        "width_mm": 16,\n        "height_mm": 16\n      },\n      {\n        "id": "obs_pocket_9",\n        "x_mm": 324.97,\n        "y_mm": 215.9,\n        "width_mm": 28,\n        "height_mm": 18\n      },\n      {\n        "id": "obs_pocket_10",\n        "x_mm": 225.43,\n        "y_mm": 204.93,\n        "width_mm": 18,\n        "height_mm": 28,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_pocket_11",\n        "x_mm": 107.24,\n        "y_mm": 13.06,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_pocket_12",\n        "x_mm": 281.34,\n        "y_mm": 37.33,\n        "width_mm": 24,\n        "height_mm": 24\n      },\n      {\n        "id": "obs_pocket_13",\n        "x_mm": 287.12,\n        "y_mm": 156.43,\n        "width_mm": 18,\n        "height_mm": 28\n      },\n      {\n        "id": "obs_pocket_14",\n        "x_mm": 292.53,\n        "y_mm": 193.84,\n        "width_mm": 24,\n        "height_mm": 24,\n        "layers": [\n          0,\n          1\n        ]\n      }\n    ],\n    "input": {\n      "shaft_id": "input",\n      "x_mm": 58.313,\n      "y_mm": 94.694,\n      "shaft_radius_mm": 5,\n      "port_layer": 0,\n      "rpm": 1200,\n      "direction": "CCW",\n      "max_torque_nm": 7.524\n    },\n    "outputs": [\n      {\n        "shaft_id": "output_a",\n        "x_mm": 266.661,\n        "y_mm": 122.671,\n        "shaft_radius_mm": 6,\n        "port_layer": 2,\n        "target_rpm": 411.429,\n        "direction": "CW",\n        "rpm_tolerance_pct": 0.1,\n        "required_torque_nm": 15.87\n      }\n    ],\n    "material": {\n      "name": "AISI-4140-Alloy-Steel",\n      "density_g_per_mm3": 0.00785,\n      "allowable_bending_mpa": 250,\n      "allowable_contact_mpa": 950,\n      "elastic_coeff_cp": 191\n    },\n    "constraints": {\n      "allowed_modules_mm": [\n        1,\n        1.5,\n        2,\n        2.5,\n        3\n      ],\n      "min_teeth": 12,\n      "max_teeth": 120,\n      "min_face_width_mm": 4,\n      "max_face_width_mm": 12,\n      "min_shaft_radius_mm": 3,\n      "max_shaft_radius_mm": 12,\n      "min_hub_wall_mm": 2,\n      "mesh_tolerance_mm": 0.02,\n      "min_clearance_mm": 1,\n      "mesh_efficiency": 0.98,\n      "min_safety_factor": 1.5,\n      "min_contact_safety_factor": 1.25,\n      "max_mass_grams": 1523.04,\n      "max_gears": 10\n    },\n    "reference_baseline": {\n      "total_mass_grams": 1324.38,\n      "gear_count": 8,\n      "shaft_count": 6,\n      "min_safety_factor": 1.77,\n      "input_torque_nm": 6.019\n    }\n  },\n  {\n    "id": "gb-t7-072026",\n    "version": "1.0.0",\n    "seed": 72026,\n    "tier": 7,\n    "tier_name": "force-balanced-compound",\n    "description": "Tier 7 (Force-Balanced Compound): 4-layer 3-output power-splitting gearbox with dense obstacles, 0.05% RPM precision, Hertzian contact stress limit, 2D vector radial bearing load limit, and tight mass/gear budgets.",\n    "chassis": {\n      "width_mm": 420,\n      "height_mm": 300,\n      "num_layers": 4,\n      "layer_thickness_mm": 14,\n      "wall_clearance_mm": 5\n    },\n    "obstacles": [\n      {\n        "id": "obs_corridor_1",\n        "x_mm": 67.93,\n        "y_mm": 169.85,\n        "width_mm": 28,\n        "height_mm": 18\n      },\n      {\n        "id": "obs_corridor_2",\n        "x_mm": 145.92,\n        "y_mm": 75.27,\n        "width_mm": 38,\n        "height_mm": 24,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_corridor_3",\n        "x_mm": 104.55,\n        "y_mm": 166.88,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          2,\n          3\n        ]\n      },\n      {\n        "id": "obs_pocket_4",\n        "x_mm": 323.84,\n        "y_mm": 260.88,\n        "width_mm": 24,\n        "height_mm": 24,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_pocket_5",\n        "x_mm": 14.72,\n        "y_mm": 255.03,\n        "width_mm": 26,\n        "height_mm": 36\n      },\n      {\n        "id": "obs_pocket_6",\n        "x_mm": 68.11,\n        "y_mm": 210.21,\n        "width_mm": 16,\n        "height_mm": 22\n      },\n      {\n        "id": "obs_pocket_7",\n        "x_mm": 46.21,\n        "y_mm": 21,\n        "width_mm": 16,\n        "height_mm": 16,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_pocket_8",\n        "x_mm": 132.73,\n        "y_mm": 206.46,\n        "width_mm": 24,\n        "height_mm": 24,\n        "layers": [\n          2,\n          3\n        ]\n      }\n    ],\n    "input": {\n      "shaft_id": "input",\n      "x_mm": 60.659,\n      "y_mm": 140.929,\n      "shaft_radius_mm": 5,\n      "port_layer": 0,\n      "rpm": 900,\n      "direction": "CW",\n      "max_torque_nm": 21.355\n    },\n    "outputs": [\n      {\n        "shaft_id": "output_a",\n        "x_mm": 197.413,\n        "y_mm": 182.954,\n        "shaft_radius_mm": 6,\n        "port_layer": 1,\n        "target_rpm": 253.444,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 14.24\n      },\n      {\n        "shaft_id": "output_b",\n        "x_mm": 202.593,\n        "y_mm": 109.703,\n        "shaft_radius_mm": 6,\n        "port_layer": 2,\n        "target_rpm": 308.108,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 20.65\n      },\n      {\n        "shaft_id": "output_c",\n        "x_mm": 155.019,\n        "y_mm": 148.831,\n        "shaft_radius_mm": 5.5,\n        "port_layer": 3,\n        "target_rpm": 531.486,\n        "direction": "CW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 8.64\n      }\n    ],\n    "material": {\n      "name": "AISI-4140-Alloy-Steel",\n      "density_g_per_mm3": 0.00785,\n      "allowable_bending_mpa": 250,\n      "allowable_contact_mpa": 950,\n      "elastic_coeff_cp": 191\n    },\n    "constraints": {\n      "allowed_modules_mm": [\n        1,\n        1.5,\n        2,\n        2.5,\n        3\n      ],\n      "min_teeth": 12,\n      "max_teeth": 120,\n      "min_face_width_mm": 4,\n      "max_face_width_mm": 14,\n      "min_shaft_radius_mm": 3,\n      "max_shaft_radius_mm": 12,\n      "min_hub_wall_mm": 2,\n      "mesh_tolerance_mm": 0.02,\n      "min_clearance_mm": 1,\n      "mesh_efficiency": 0.98,\n      "min_safety_factor": 1.5,\n      "min_contact_safety_factor": 1.3,\n      "max_bearing_load_n": 2556.01,\n      "max_mass_grams": 2434.88,\n      "max_gears": 12\n    },\n    "reference_baseline": {\n      "total_mass_grams": 2174,\n      "gear_count": 10,\n      "shaft_count": 7,\n      "min_safety_factor": 1.75,\n      "input_torque_nm": 17.084\n    }\n  },\n  {\n    "id": "gb-t8-082026",\n    "version": "1.0.0",\n    "seed": 82026,\n    "tier": 8,\n    "tier_name": "frontier-industrial-4out",\n    "description": "Tier 8 (Frontier Industrial 4-Output): 5-layer 4-output industrial gearbox with dense full-height and layer-specific obstacles, 0.05% RPM precision, Hertzian pitting & 2D bearing load limits, and ultra-tight mass/gear budgets.",\n    "chassis": {\n      "width_mm": 460,\n      "height_mm": 340,\n      "num_layers": 5,\n      "layer_thickness_mm": 14,\n      "wall_clearance_mm": 5\n    },\n    "obstacles": [\n      {\n        "id": "obs_corridor_1",\n        "x_mm": 76.66,\n        "y_mm": 198.15,\n        "width_mm": 16,\n        "height_mm": 16\n      },\n      {\n        "id": "obs_corridor_2",\n        "x_mm": 155.28,\n        "y_mm": 95.8,\n        "width_mm": 34,\n        "height_mm": 34,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_corridor_3",\n        "x_mm": 64.02,\n        "y_mm": 127.42,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_corridor_4",\n        "x_mm": 173.4,\n        "y_mm": 148.39,\n        "width_mm": 16,\n        "height_mm": 16,\n        "layers": [\n          2,\n          3\n        ]\n      },\n      {\n        "id": "obs_pocket_5",\n        "x_mm": 356.75,\n        "y_mm": 14.21,\n        "width_mm": 28,\n        "height_mm": 18,\n        "layers": [\n          3,\n          4\n        ]\n      },\n      {\n        "id": "obs_pocket_6",\n        "x_mm": 267.76,\n        "y_mm": 304.98,\n        "width_mm": 24,\n        "height_mm": 24\n      },\n      {\n        "id": "obs_pocket_7",\n        "x_mm": 209.64,\n        "y_mm": 25.2,\n        "width_mm": 26,\n        "height_mm": 36\n      },\n      {\n        "id": "obs_pocket_8",\n        "x_mm": 369.69,\n        "y_mm": 268.01,\n        "width_mm": 24,\n        "height_mm": 24,\n        "layers": [\n          0,\n          1\n        ]\n      },\n      {\n        "id": "obs_pocket_9",\n        "x_mm": 289.56,\n        "y_mm": 17.68,\n        "width_mm": 16,\n        "height_mm": 16,\n        "layers": [\n          1,\n          2\n        ]\n      },\n      {\n        "id": "obs_pocket_10",\n        "x_mm": 363.17,\n        "y_mm": 65.11,\n        "width_mm": 26,\n        "height_mm": 36,\n        "layers": [\n          2,\n          3\n        ]\n      },\n      {\n        "id": "obs_pocket_11",\n        "x_mm": 133.36,\n        "y_mm": 207.73,\n        "width_mm": 16,\n        "height_mm": 16,\n        "layers": [\n          3,\n          4\n        ]\n      },\n      {\n        "id": "obs_pocket_12",\n        "x_mm": 138.62,\n        "y_mm": 239.93,\n        "width_mm": 28,\n        "height_mm": 18\n      }\n    ],\n    "input": {\n      "shaft_id": "input",\n      "x_mm": 59.947,\n      "y_mm": 167.946,\n      "shaft_radius_mm": 5.5,\n      "port_layer": 0,\n      "rpm": 900,\n      "direction": "CW",\n      "max_torque_nm": 27.903\n    },\n    "outputs": [\n      {\n        "shaft_id": "output_a",\n        "x_mm": 209.535,\n        "y_mm": 210.409,\n        "shaft_radius_mm": 6.5,\n        "port_layer": 1,\n        "target_rpm": 242.424,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 17.51\n      },\n      {\n        "shaft_id": "output_b",\n        "x_mm": 203.969,\n        "y_mm": 97.251,\n        "shaft_radius_mm": 6.5,\n        "port_layer": 2,\n        "target_rpm": 350,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 18.47\n      },\n      {\n        "shaft_id": "output_c",\n        "x_mm": 152.907,\n        "y_mm": 160.568,\n        "shaft_radius_mm": 5.5,\n        "port_layer": 3,\n        "target_rpm": 750,\n        "direction": "CW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 5.16\n      },\n      {\n        "shaft_id": "output_d",\n        "x_mm": 202.704,\n        "y_mm": 116.912,\n        "shaft_radius_mm": 6.5,\n        "port_layer": 4,\n        "target_rpm": 212.982,\n        "direction": "CCW",\n        "rpm_tolerance_pct": 0.05,\n        "required_torque_nm": 20.69\n      }\n    ],\n    "material": {\n      "name": "AISI-4140-Alloy-Steel",\n      "density_g_per_mm3": 0.00785,\n      "allowable_bending_mpa": 250,\n      "allowable_contact_mpa": 950,\n      "elastic_coeff_cp": 191\n    },\n    "constraints": {\n      "allowed_modules_mm": [\n        1,\n        1.5,\n        2,\n        2.5,\n        3\n      ],\n      "min_teeth": 12,\n      "max_teeth": 120,\n      "min_face_width_mm": 4,\n      "max_face_width_mm": 14,\n      "min_shaft_radius_mm": 3,\n      "max_shaft_radius_mm": 12,\n      "min_hub_wall_mm": 2,\n      "mesh_tolerance_mm": 0.02,\n      "min_clearance_mm": 1,\n      "mesh_efficiency": 0.98,\n      "min_safety_factor": 1.5,\n      "min_contact_safety_factor": 1.3,\n      "max_bearing_load_n": 2680.02,\n      "max_mass_grams": 3397.4,\n      "max_gears": 14\n    },\n    "reference_baseline": {\n      "total_mass_grams": 3145.74,\n      "gear_count": 12,\n      "shaft_count": 8,\n      "min_safety_factor": 1.54,\n      "input_torque_nm": 22.322\n    }\n  }\n]')


def build_prompt(spec: dict[str, Any]) -> str:
    spec_str = json.dumps(spec, indent=2)
    return (
        SYSTEM_PROMPT
        + "\n\nDesign a valid 2.5D spur gearbox satisfying every constraint in the following GearBench TaskSpec. "
        + "Return ONLY the JSON Design object.\n\n```json\n"
        + spec_str
        + "\n```"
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
            top = ", ".join(f"{k}x{v}" for k, v in Counter(errs).most_common(4)) or "PASS"
        except Exception as exc:
            ok = False
            sc = 0.0
            errs = ["PARSE_OR_RUNTIME_ERROR"]
            top = f"{type(exc).__name__}: {str(exc)[:100]}"

        if ok:
            passed += 1
        scores.append(sc)
        print(f"[GearBench] {tid} [T{tier}]: feasible={ok} score={sc:.2f} errs={len(errs)} [{top}]", flush=True)
        kbench.assertions.assert_true(
            ok,
            expectation=f"{tid} (T{tier}): feasible (score={sc:.1f}/100, {top})",
        )

    pass_rate = passed / float(len(EMBEDDED_SPECS))
    mean_score = sum(scores) / float(len(scores))
    print(f"[GearBench SUMMARY] Pass@1={passed}/{len(EMBEDDED_SPECS)} ({100.0*pass_rate:.1f}%) | MeanScore={mean_score:.2f}/100", flush=True)
    return pass_rate


gearbench_hard.run(kbench.llm)
