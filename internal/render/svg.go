package render

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/cinderflaer/gearbench/internal/schema"
)

var layerColors = []string{
	"#38BDF8", // Layer 0: cyan
	"#F59E0B", // Layer 1: amber
	"#A78BFA", // Layer 2: violet
	"#34D399", // Layer 3: emerald
	"#FB7185", // Layer 4+: rose
}

func appendf(b *strings.Builder, format string, args ...any) {
	if b == nil {
		return
	}
	b.WriteString(fmt.Sprintf(format, args...))
}

func layerColor(layer int) string {
	n := len(layerColors)
	if layer < 0 || n <= 0 {
		return "#94A3B8"
	}
	return layerColors[layer%n]
}

// RenderSVG renders a GearBench TaskSpec, Design, and EvalResult into a self-contained
// dark CAD blueprint SVG highlighting layers, obstacles, pitch/tip circles, meshes, and faults.
func RenderSVG(spec schema.TaskSpec, design schema.Design, res schema.EvalResult) string {
	const (
		scale   = 2.6
		pad     = 32.0
		panelW  = 310.0
		headerH = 44.0
	)

	chassisW := spec.Chassis.Width
	chassisH := spec.Chassis.Height
	if chassisW <= 0 {
		chassisW = 240
	}
	if chassisH <= 0 {
		chassisH = 160
	}

	viewW := pad*2 + chassisW*scale + panelW
	viewH := math.Max(460.0, headerH+pad*2+chassisH*scale)

	toX := func(x float64) float64 { return pad + x*scale }
	toY := func(y float64) float64 { return headerH + pad + (chassisH-y)*scale }

	badEntity := make(map[string]bool)
	for _, d := range res.Diagnostics {
		if d.Severity == schema.SeverityError {
			for _, e := range d.Entities {
				badEntity[e] = true
			}
		}
	}

	shaftByID := make(map[string]schema.Shaft, len(design.Shafts))
	for _, s := range design.Shafts {
		shaftByID[s.ID] = s
	}
	shaftResByID := make(map[string]schema.ShaftResult, len(res.Shafts))
	for _, sr := range res.Shafts {
		shaftResByID[sr.ID] = sr
	}

	var b strings.Builder
	b.Grow(16384)

	appendf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f">`+"\n", viewW, viewH, viewW, viewH)
	b.WriteString(`<defs>
  <pattern id="grid" width="26" height="26" patternUnits="userSpaceOnUse">
    <path d="M 26 0 L 0 0 0 26" fill="none" stroke="#1E293B" stroke-width="0.6"/>
  </pattern>
  <pattern id="hatch" width="8" height="8" patternTransform="rotate(45 0 0)" patternUnits="userSpaceOnUse">
    <line x1="0" y1="0" x2="0" y2="8" stroke="#EF4444" stroke-width="1.4" stroke-opacity="0.45"/>
  </pattern>
</defs>` + "\n")

	appendf(&b, `<rect width="%.0f" height="%.0f" fill="#0B0F17"/>`+"\n", viewW, viewH)
	appendf(&b, `<rect x="0" y="0" width="%.0f" height="%.0f" fill="#111827"/>`+"\n", viewW, headerH)
	appendf(&b, `<line x1="0" y1="%.0f" x2="%.0f" y2="%.0f" stroke="#1F2937" stroke-width="1"/>`+"\n", headerH, viewW, headerH)

	statusText := "INFEASIBLE"
	statusColor := "#EF4444"
	if res.Feasible {
		statusText = "FEASIBLE"
		statusColor = "#22C55E"
	}

	appendf(&b, `<text x="16" y="28" fill="#F8FAFC" font-family="monospace" font-size="15" font-weight="700">GEARBENCH // %s  [Tier %d: %s]</text>`+"\n",
		html.EscapeString(spec.ID), spec.Tier, html.EscapeString(spec.TierName))
	appendf(&b, `<rect x="%.0f" y="10" width="110" height="24" rx="2" fill="%s" fill-opacity="0.18" stroke="%s" stroke-width="1"/>`+"\n",
		viewW-126, statusColor, statusColor)
	appendf(&b, `<text x="%.0f" y="26" text-anchor="middle" fill="%s" font-family="monospace" font-size="12" font-weight="700">%s</text>`+"\n",
		viewW-71, statusColor, statusText)

	cx0 := toX(0)
	cy0 := toY(chassisH)
	cw := chassisW * scale
	ch := chassisH * scale
	appendf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#0F172A" stroke="#64748B" stroke-width="1.5"/>`+"\n", cx0, cy0, cw, ch)
	appendf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="url(#grid)"/>`+"\n", cx0, cy0, cw, ch)

	wc := spec.Chassis.WallClearance * scale
	if wc > 0 && cw > 2*wc && ch > 2*wc {
		appendf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="none" stroke="#334155" stroke-width="1" stroke-dasharray="4 4"/>`+"\n",
			cx0+wc, cy0+wc, cw-2*wc, ch-2*wc)
	}

	for _, obs := range spec.Obstacles {
		ox := toX(obs.X)
		oy := toY(obs.Y + obs.Height)
		ow := obs.Width * scale
		oh := obs.Height * scale
		appendf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="url(#hatch)" stroke="#EF4444" stroke-width="1.2"/>`+"\n", ox, oy, ow, oh)
		layerTag := "ALL"
		if len(obs.Layers) > 0 {
			parts := make([]string, len(obs.Layers))
			for i, l := range obs.Layers {
				parts[i] = "L" + strconv.Itoa(l)
			}
			layerTag = strings.Join(parts, ",")
		}
		appendf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="#FCA5A5" font-family="monospace" font-size="9">%s [%s]</text>`+"\n",
			ox+ow/2, oy+oh/2+3, html.EscapeString(obs.ID), layerTag)
	}

	gears := append([]schema.Gear(nil), design.Gears...)
	sort.Slice(gears, func(i, j int) bool {
		if gears[i].Layer != gears[j].Layer {
			return gears[i].Layer < gears[j].Layer
		}
		return gears[i].ID < gears[j].ID
	})

	for _, g := range gears {
		s, ok := shaftByID[g.ShaftID]
		if !ok {
			continue
		}
		gx := toX(s.X)
		gy := toY(s.Y)
		rp := g.PitchRadius() * scale
		ra := g.TipRadius() * scale
		rf := math.Max(2.0, g.RootRadius()*scale)

		color := layerColor(g.Layer)
		if badEntity[g.ID] {
			color = "#EF4444"
		}

		appendf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="0.9" stroke-dasharray="3 2"/>`+"\n", gx, gy, ra, color, color)
		appendf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-width="1.8"/>`+"\n", gx, gy, rp, color)
		appendf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-opacity="0.45" stroke-width="0.8"/>`+"\n", gx, gy, rf, color)

		if g.Teeth > 0 && g.Teeth <= 140 {
			step := 2.0 * math.Pi / float64(g.Teeth)
			for k := 0; k < g.Teeth; k++ {
				ang := float64(k) * step
				x1 := gx + rf*math.Cos(ang)
				y1 := gy + rf*math.Sin(ang)
				x2 := gx + ra*math.Cos(ang)
				y2 := gy + ra*math.Sin(ang)
				appendf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-opacity="0.35" stroke-width="0.7"/>`+"\n", x1, y1, x2, y2, color)
			}
		}

		appendf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s" font-family="monospace" font-size="9">z%d m%.1f L%d</text>`+"\n",
			gx, gy-rp-3, color, g.Teeth, g.Module, g.Layer)
	}

	gearByID := make(map[string]schema.Gear, len(design.Gears))
	for _, g := range design.Gears {
		gearByID[g.ID] = g
	}

	for _, m := range res.Meshes {
		sA, okA := shaftByID[m.ShaftA]
		sB, okB := shaftByID[m.ShaftB]
		if !okA || !okB {
			continue
		}
		gA := gearByID[m.GearA]
		dx := sB.X - sA.X
		dy := sB.Y - sA.Y
		d := math.Hypot(dx, dy)
		if d > 1e-6 {
			frac := gA.PitchRadius() / d
			mx := toX(sA.X + dx*frac)
			my := toY(sA.Y + dy*frac)
			appendf(&b, `<circle cx="%.1f" cy="%.1f" r="3.2" fill="#22C55E" stroke="#0B0F17" stroke-width="1"/>`+"\n", mx, my)
		}
	}

	portRole := map[string]string{spec.Input.ShaftID: "IN"}
	for _, out := range spec.Outputs {
		portRole[out.ShaftID] = "OUT"
	}

	for _, s := range design.Shafts {
		sx := toX(s.X)
		sy := toY(s.Y)
		sr := math.Max(3.5, s.Radius*scale)
		stroke := "#E2E8F0"
		fill := "#1E293B"
		switch portRole[s.ID] {
		case "IN":
			stroke = "#22C55E"
			fill = "#14532D"
		case "OUT":
			stroke = "#FACC15"
			fill = "#713F12"
		}
		if badEntity[s.ID] {
			stroke = "#EF4444"
		}
		appendf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s" stroke="%s" stroke-width="1.6"/>`+"\n", sx, sy, sr, fill, stroke)
		label := s.ID
		if srRes, ok := shaftResByID[s.ID]; ok && srRes.Connected {
			label = fmt.Sprintf("%s (%.0f %s)", s.ID, srRes.AbsRPM, srRes.Direction)
		}
		appendf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="#F8FAFC" font-family="monospace" font-size="9" font-weight="700">%s</text>`+"\n",
			sx, sy+sr+11, html.EscapeString(label))
	}

	px := pad*2 + chassisW*scale
	py := headerH + 18.0
	appendf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#111827" stroke="#1F2937" stroke-width="1"/>`+"\n",
		px, headerH+8, panelW-12, viewH-headerH-16)

	writeRow := func(label, val, valColor string) {
		appendf(&b, `<text x="%.1f" y="%.1f" fill="#94A3B8" font-family="monospace" font-size="11">%s</text>`+"\n", px+12, py, html.EscapeString(label))
		appendf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" fill="%s" font-family="monospace" font-size="11" font-weight="700">%s</text>`+"\n", px+panelW-24, py, valColor, html.EscapeString(val))
		py += 19
	}

	py += 10
	writeRow("SCORE", fmt.Sprintf("%.2f / 100", res.Score.TotalScore), statusColor)
	writeRow("GEOMETRY", fmt.Sprintf("%.1f / 25", res.Score.GeometryScore), "#E2E8F0")
	writeRow("KINEMATICS", fmt.Sprintf("%.1f / 25", res.Score.KinematicsScore), "#E2E8F0")
	writeRow("STRESS", fmt.Sprintf("%.1f / 20", res.Score.StressScore), "#E2E8F0")
	writeRow("FEASIBILITY", fmt.Sprintf("%.0f / 15", res.Score.FeasibilityBonus), statusColor)
	writeRow("EFFICIENCY", fmt.Sprintf("%.1f / 15", res.Score.EfficiencyScore), "#E2E8F0")
	py += 6
	writeRow("TOTAL MASS", fmt.Sprintf("%.1f g (ref %.1f)", res.TotalMassGrams, spec.Baseline.TotalMassGrams), "#E2E8F0")
	writeRow("MIN LEWIS SF", fmt.Sprintf("%.2f (req %.2f)", res.MinSafetyFactor, spec.Constraints.MinSafetyFactor), "#E2E8F0")
	writeRow("INPUT TORQUE", fmt.Sprintf("%.2f / %.2f Nm", res.RequiredInputTorque, spec.Input.MaxTorque), "#E2E8F0")
	writeRow("GEARS / MESHES", fmt.Sprintf("%d / %d", len(design.Gears), len(res.Meshes)), "#E2E8F0")

	py += 8
	appendf(&b, `<text x="%.1f" y="%.1f" fill="#64748B" font-family="monospace" font-size="10" font-weight="700">LAYERS</text>`+"\n", px+12, py)
	py += 16
	for l := 0; l < spec.Chassis.NumLayers && l < len(layerColors); l++ {
		lx := px + 12 + float64(l)*66
		appendf(&b, `<rect x="%.1f" y="%.1f" width="10" height="10" fill="%s"/>`+"\n", lx, py-9, layerColors[l])
		appendf(&b, `<text x="%.1f" y="%.1f" fill="#CBD5E1" font-family="monospace" font-size="10">L%d</text>`+"\n", lx+14, py, l)
	}

	py += 24
	appendf(&b, `<text x="%.1f" y="%.1f" fill="#64748B" font-family="monospace" font-size="10" font-weight="700">DIAGNOSTICS (%d ERR / %d WARN)</text>`+"\n",
		px+12, py, res.ErrorCount, res.WarningCount)
	py += 16

	maxDiags := 8
	for i, d := range res.Diagnostics {
		if i >= maxDiags {
			appendf(&b, `<text x="%.1f" y="%.1f" fill="#94A3B8" font-family="monospace" font-size="9">... +%d more</text>`+"\n", px+12, py, len(res.Diagnostics)-maxDiags)
			break
		}
		dc := "#FCA5A5"
		if d.Severity == schema.SeverityWarning {
			dc = "#FDE68A"
		}
		line := d.Code
		if len(d.Entities) > 0 {
			line += " [" + strings.Join(d.Entities, ",") + "]"
		}
		runes := []rune(line)
		if len(runes) > 38 {
			line = string(runes[:35]) + "..."
		}
		appendf(&b, `<text x="%.1f" y="%.1f" fill="%s" font-family="monospace" font-size="9">%s</text>`+"\n", px+12, py, dc, html.EscapeString(line))
		py += 14
	}

	b.WriteString("</svg>\n")
	return b.String()
}
