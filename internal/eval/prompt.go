package eval

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cinderflaer/gearbench/internal/schema"
)

// SystemPrompt returns the canonical mechanical engineering system prompt for GearBench.
func SystemPrompt() string {
	return `You are a mechanical gearbox design engineer being evaluated on GearBench (2.5D involute spur gearbox synthesis).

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
}`
}

// BuildTaskPrompt serializes a TaskSpec into the initial user prompt.
func BuildTaskPrompt(spec schema.TaskSpec) (string, error) {
	// Redact baseline reference internals or keep only public spec fields?
	// Keep the TaskSpec JSON cleanly formatted (excluding ReferenceDesign, which is never in TaskSpec).
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal task spec: %w", err)
	}
	return "Design a valid 2.5D spur gearbox satisfying every constraint in the following GearBench TaskSpec. Return ONLY the JSON Design object.\n\n```json\n" + string(raw) + "\n```", nil
}

// BuildFeedbackPrompt constructs a structured physical diagnostic report for iterative agent repair.
func BuildFeedbackPrompt(turn int, res schema.EvalResult) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Verification failed on attempt %d (Score: %.2f/100, Errors: %d, Warnings: %d).\n",
		turn, res.Score.TotalScore, res.ErrorCount, res.WarningCount))
	b.WriteString(fmt.Sprintf("Telemetry: mass=%.2fg, min_safety_factor=%.2f, required_input_torque=%.3f Nm, meshes=%d.\n\n",
		res.TotalMassGrams, res.MinSafetyFactor, res.RequiredInputTorque, len(res.Meshes)))

	b.WriteString("Output Shaft Status:\n")
	for _, out := range res.Outputs {
		b.WriteString(fmt.Sprintf("- %s: connected=%v actual=%.3f RPM (%s) vs target=%.3f RPM (%s), err=%.3f%%\n",
			out.ShaftID, out.Connected, out.ActualRPM, out.ActualDirection, out.TargetRPM, out.TargetDirection, out.RPMErrorPct))
	}

	b.WriteString("\nDiagnostics to fix:\n")
	limit := len(res.Diagnostics)
	if limit > 20 {
		limit = 20
	}
	for i := 0; i < limit; i++ {
		d := res.Diagnostics[i]
		b.WriteString(fmt.Sprintf("- [%s/%s] %s: %s\n", d.Severity, d.Category, d.Code, d.Message))
	}
	if len(res.Diagnostics) > limit {
		b.WriteString(fmt.Sprintf("- ... and %d more diagnostics\n", len(res.Diagnostics)-limit))
	}

	b.WriteString("\nRepair the coordinates, tooth counts, layers, modules, or face widths to resolve ALL errors. Return ONLY the complete updated JSON Design object.")
	return b.String()
}

// ExtractDesignJSON parses a schema.Design from raw LLM output (supporting ```json fences or bare JSON).
func ExtractDesignJSON(raw string) (schema.Design, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return schema.Design{}, fmt.Errorf("empty model response")
	}

	// Prefer fenced ```json ... ``` block if present.
	candidate := trimmed
	if start := strings.Index(trimmed, "```json"); start >= 0 {
		rest := trimmed[start+len("```json"):]
		if end := strings.Index(rest, "```"); end >= 0 {
			candidate = strings.TrimSpace(rest[:end])
		}
	} else if start := strings.Index(trimmed, "```"); start >= 0 {
		rest := trimmed[start+len("```"):]
		if end := strings.Index(rest, "```"); end >= 0 {
			candidate = strings.TrimSpace(rest[:end])
		}
	}

	// Fallback: slice outermost { ... }.
	if !strings.HasPrefix(candidate, "{") {
		open := strings.IndexByte(candidate, '{')
		close := strings.LastIndexByte(candidate, '}')
		if open >= 0 && close > open {
			candidate = candidate[open : close+1]
		}
	}

	var design schema.Design
	if err := json.Unmarshal([]byte(candidate), &design); err != nil {
		return schema.Design{}, fmt.Errorf("parse design JSON: %w", err)
	}
	return design, nil
}
