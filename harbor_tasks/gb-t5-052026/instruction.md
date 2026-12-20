# GearBench Task `gb-t5-052026` (Tier 5: tight-industrial)

## Objective

Synthesize a physically valid 2.5D involute spur gearbox satisfying every geometric, kinematic, stress, and budget constraint in `/workspace/spec.json`.

- Input specification file: `/workspace/spec.json`
- Required output file: `/workspace/design.json` (valid JSON `Design` object)
- Evaluation mode: `single-shot` — `/workspace` contains only `/workspace/spec.json`; write the complete JSON `Design` object directly to `/workspace/design.json`.

## Physical & Manufacturing Rules

You are a mechanical gearbox design engineer being evaluated on GearBench (2.5D involute spur gearbox synthesis).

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
}

## Task Specification (`/workspace/spec.json`)

```json
{
  "id": "gb-t5-052026",
  "version": "1.0.0",
  "seed": 52026,
  "tier": 5,
  "tier_name": "tight-industrial",
  "description": "Tier 5 (Tight Industrial): Multi-output 4-layer gearbox with layer-specific keep-out obstacles, 0.5% RPM precision, high-torque Lewis stress constraints, and strict mass \u0026 gear-count budgets.",
  "chassis": {
    "width_mm": 390,
    "height_mm": 280,
    "num_layers": 4,
    "layer_thickness_mm": 14,
    "wall_clearance_mm": 5
  },
  "obstacles": [
    {
      "id": "obs_shelf_2",
      "x_mm": 141.95,
      "y_mm": 86.25,
      "width_mm": 26,
      "height_mm": 26,
      "layers": [
        0,
        1
      ]
    },
    {
      "id": "obs_boss_3",
      "x_mm": 82.32,
      "y_mm": 7.86,
      "width_mm": 29.69,
      "height_mm": 32.67,
      "layers": [
        2,
        3
      ]
    }
  ],
  "input": {
    "shaft_id": "input",
    "x_mm": 59.563,
    "y_mm": 152.899,
    "shaft_radius_mm": 5,
    "port_layer": 0,
    "rpm": 900,
    "direction": "CW",
    "max_torque_nm": 9.007
  },
  "outputs": [
    {
      "shaft_id": "output_a",
      "x_mm": 205.331,
      "y_mm": 210.655,
      "shaft_radius_mm": 6.5,
      "port_layer": 2,
      "target_rpm": 91.746,
      "direction": "CCW",
      "rpm_tolerance_pct": 0.5,
      "required_torque_nm": 34.31
    },
    {
      "shaft_id": "output_b",
      "x_mm": 224.656,
      "y_mm": 113.43,
      "shaft_radius_mm": 6,
      "port_layer": 3,
      "target_rpm": 133.333,
      "direction": "CCW",
      "rpm_tolerance_pct": 0.5,
      "required_torque_nm": 22.17
    }
  ],
  "material": {
    "name": "AISI-4140-Alloy-Steel",
    "density_g_per_mm3": 0.00785,
    "allowable_bending_mpa": 250,
    "allowable_contact_mpa": 950,
    "elastic_coeff_cp": 191
  },
  "constraints": {
    "allowed_modules_mm": [
      1,
      1.5,
      2,
      2.5,
      3
    ],
    "min_teeth": 12,
    "max_teeth": 120,
    "min_face_width_mm": 4,
    "max_face_width_mm": 14,
    "min_shaft_radius_mm": 3,
    "max_shaft_radius_mm": 12,
    "min_hub_wall_mm": 2,
    "mesh_tolerance_mm": 0.05,
    "min_clearance_mm": 1,
    "mesh_efficiency": 0.98,
    "min_safety_factor": 1.5,
    "max_mass_grams": 4628.13,
    "max_gears": 14
  },
  "reference_baseline": {
    "total_mass_grams": 2892.58,
    "gear_count": 10,
    "shaft_count": 6,
    "min_safety_factor": 2.68,
    "input_torque_nm": 7.206
  }
}
```
