# GearBench Task `gb-t7-072026` (Tier 7: force-balanced-compound)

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
  "id": "gb-t7-072026",
  "version": "1.0.0",
  "seed": 72026,
  "tier": 7,
  "tier_name": "force-balanced-compound",
  "description": "Tier 7 (Force-Balanced Compound): 4-layer 3-output power-splitting gearbox with dense obstacles, 0.05% RPM precision, Hertzian contact stress limit, 2D vector radial bearing load limit, and tight mass/gear budgets.",
  "chassis": {
    "width_mm": 420,
    "height_mm": 300,
    "num_layers": 4,
    "layer_thickness_mm": 14,
    "wall_clearance_mm": 5
  },
  "obstacles": [
    {
      "id": "obs_corridor_1",
      "x_mm": 67.93,
      "y_mm": 169.85,
      "width_mm": 28,
      "height_mm": 18
    },
    {
      "id": "obs_corridor_2",
      "x_mm": 145.92,
      "y_mm": 75.27,
      "width_mm": 38,
      "height_mm": 24,
      "layers": [
        0,
        1
      ]
    },
    {
      "id": "obs_corridor_3",
      "x_mm": 104.55,
      "y_mm": 166.88,
      "width_mm": 28,
      "height_mm": 18,
      "layers": [
        2,
        3
      ]
    },
    {
      "id": "obs_pocket_4",
      "x_mm": 323.84,
      "y_mm": 260.88,
      "width_mm": 24,
      "height_mm": 24,
      "layers": [
        1,
        2
      ]
    },
    {
      "id": "obs_pocket_5",
      "x_mm": 14.72,
      "y_mm": 255.03,
      "width_mm": 26,
      "height_mm": 36
    },
    {
      "id": "obs_pocket_6",
      "x_mm": 68.11,
      "y_mm": 210.21,
      "width_mm": 16,
      "height_mm": 22
    },
    {
      "id": "obs_pocket_7",
      "x_mm": 46.21,
      "y_mm": 21,
      "width_mm": 16,
      "height_mm": 16,
      "layers": [
        0,
        1
      ]
    },
    {
      "id": "obs_pocket_8",
      "x_mm": 132.73,
      "y_mm": 206.46,
      "width_mm": 24,
      "height_mm": 24,
      "layers": [
        2,
        3
      ]
    }
  ],
  "input": {
    "shaft_id": "input",
    "x_mm": 60.659,
    "y_mm": 140.929,
    "shaft_radius_mm": 5,
    "port_layer": 0,
    "rpm": 900,
    "direction": "CW",
    "max_torque_nm": 21.355
  },
  "outputs": [
    {
      "shaft_id": "output_a",
      "x_mm": 197.413,
      "y_mm": 182.954,
      "shaft_radius_mm": 6,
      "port_layer": 1,
      "target_rpm": 253.444,
      "direction": "CCW",
      "rpm_tolerance_pct": 0.05,
      "required_torque_nm": 14.24
    },
    {
      "shaft_id": "output_b",
      "x_mm": 202.593,
      "y_mm": 109.703,
      "shaft_radius_mm": 6,
      "port_layer": 2,
      "target_rpm": 308.108,
      "direction": "CCW",
      "rpm_tolerance_pct": 0.05,
      "required_torque_nm": 20.65
    },
    {
      "shaft_id": "output_c",
      "x_mm": 155.019,
      "y_mm": 148.831,
      "shaft_radius_mm": 5.5,
      "port_layer": 3,
      "target_rpm": 531.486,
      "direction": "CW",
      "rpm_tolerance_pct": 0.05,
      "required_torque_nm": 8.64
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
    "max_face_width_mm": 15,
    "min_shaft_radius_mm": 3,
    "max_shaft_radius_mm": 12,
    "min_hub_wall_mm": 2,
    "mesh_tolerance_mm": 0.02,
    "min_clearance_mm": 1,
    "mesh_efficiency": 0.98,
    "min_safety_factor": 1.5,
    "min_contact_safety_factor": 1.3,
    "max_bearing_load_n": 2556.01,
    "max_mass_grams": 2434.88,
    "max_gears": 12
  },
  "reference_baseline": {
    "total_mass_grams": 2174,
    "gear_count": 10,
    "shaft_count": 7,
    "min_safety_factor": 1.75,
    "input_torque_nm": 17.084
  }
}
```
