package solver

import (
	"math"

	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/schema"
)

// Solver produces a candidate Design for a TaskSpec.
type Solver interface {
	Name() string
	Solve(spec schema.TaskSpec) schema.Design
}

// NaiveInlineSolver places a naive fixed-tooth pair directly on the input and first output shaft.
// Serves as a lower-bound calibration baseline illustrating why ungrounded geometry fails.
type NaiveInlineSolver struct{}

func (NaiveInlineSolver) Name() string { return "naive-inline" }

func (NaiveInlineSolver) Solve(spec schema.TaskSpec) schema.Design {
	d := schema.Design{
		Shafts: []schema.Shaft{
			{ID: spec.Input.ShaftID, X: spec.Input.X, Y: spec.Input.Y, Radius: spec.Input.Radius},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: spec.Input.ShaftID, Layer: spec.Input.PortLayer, Module: 2.0, Teeth: 20, FaceWidth: 8.0},
		},
	}
	for i, out := range spec.Outputs {
		d.Shafts = append(d.Shafts, schema.Shaft{ID: out.ShaftID, X: out.X, Y: out.Y, Radius: out.Radius})
		if i == 0 {
			ratio := 1.0
			if out.TargetRPM > 0 {
				ratio = spec.Input.RPM / out.TargetRPM
			}
			zOut := int(math.Round(20.0 * ratio))
			if zOut < spec.Constraints.MinTeeth {
				zOut = spec.Constraints.MinTeeth
			}
			if zOut > spec.Constraints.MaxTeeth {
				zOut = spec.Constraints.MaxTeeth
			}
			d.Gears = append(d.Gears, schema.Gear{
				ID:        "g_out0",
				ShaftID:   out.ShaftID,
				Layer:     out.PortLayer,
				Module:    2.0,
				Teeth:     zOut,
				FaceWidth: 8.0,
			})
		}
	}
	return d
}

// DirectPairSearchSolver searches single-stage (2-gear) and simple idler (3-gear) analytical
// placements for single-output tasks. Solves most Tier 1 tasks cleanly while failing multi-layer
// compound reduction, obstacle routing, and multi-output branching (Tiers 2-5).
type DirectPairSearchSolver struct{}

func (DirectPairSearchSolver) Name() string { return "direct-pair-search" }

func (DirectPairSearchSolver) Solve(spec schema.TaskSpec) schema.Design {
	best := NaiveInlineSolver{}.Solve(spec)
	if len(spec.Outputs) != 1 {
		return best
	}
	out := spec.Outputs[0]
	if out.TargetRPM <= 0 || spec.Input.PortLayer != out.PortLayer {
		return best
	}

	bestScore := physics.Evaluate(spec, best).Score.TotalScore
	dist := math.Hypot(out.X-spec.Input.X, out.Y-spec.Input.Y)
	targetRatio := spec.Input.RPM / out.TargetRPM
	layer := spec.Input.PortLayer
	fw := math.Min(spec.Constraints.MaxFaceWidth, spec.Chassis.LayerThickness)

	// 1. Try direct 2-gear mesh (opposite rotation direction).
	if spec.Input.Direction != out.Direction {
		denomRatio := 1.0 + targetRatio
		if denomRatio > 0 {
			for _, mod := range spec.Constraints.AllowedModules {
				if mod > 0 {
					sumZ := int(math.Round(2.0 * dist / mod))
					if sumZ < 2*spec.Constraints.MinTeeth || sumZ > 2*spec.Constraints.MaxTeeth {
						continue
					}
					zIn := int(math.Round(float64(sumZ) / denomRatio))
					for dz := -2; dz <= 2; dz++ {
						zi := zIn + dz
						zo := sumZ - zi
						if zi < spec.Constraints.MinTeeth || zi > spec.Constraints.MaxTeeth ||
							zo < spec.Constraints.MinTeeth || zo > spec.Constraints.MaxTeeth {
							continue
						}
						cand := schema.Design{
							Shafts: []schema.Shaft{
								{ID: spec.Input.ShaftID, X: spec.Input.X, Y: spec.Input.Y, Radius: spec.Input.Radius},
								{ID: out.ShaftID, X: out.X, Y: out.Y, Radius: out.Radius},
							},
							Gears: []schema.Gear{
								{ID: "g_in", ShaftID: spec.Input.ShaftID, Layer: layer, Module: mod, Teeth: zi, FaceWidth: fw},
								{ID: "g_out", ShaftID: out.ShaftID, Layer: layer, Module: mod, Teeth: zo, FaceWidth: fw},
							},
						}
						res := physics.Evaluate(spec, cand)
						if res.Feasible {
							return cand
						}
						if res.Score.TotalScore > bestScore {
							bestScore = res.Score.TotalScore
							best = cand
						}
					}
				}
			}
		}
	}

	// 2. Try 3-gear idler bridge (same rotation direction) via circle-circle intersection.
	if spec.Input.Direction == out.Direction && dist > 1e-6 {
		dx := (out.X - spec.Input.X) / dist
		dy := (out.Y - spec.Input.Y) / dist
		nx, ny := -dy, dx

		for _, mod := range spec.Constraints.AllowedModules {
			if mod <= 0 {
				continue
			}
			for zi := spec.Constraints.MinTeeth; zi <= 45; zi += 2 {
				zo := int(math.Round(float64(zi) * targetRatio))
				if zo < spec.Constraints.MinTeeth || zo > spec.Constraints.MaxTeeth {
					continue
				}
				for zm := spec.Constraints.MinTeeth; zm <= 50; zm += 2 {
					r1 := mod * float64(zi+zm) / 2.0
					r2 := mod * float64(zm+zo) / 2.0
					if r1+r2 <= dist || math.Abs(r1-r2) >= dist {
						continue
					}
					a := (r1*r1 - r2*r2 + dist*dist) / (2.0 * dist)
					hSq := r1*r1 - a*a
					if !(hSq >= 0) {
						continue
					}
					h := math.Sqrt(math.Max(0, hSq))
					for _, sign := range []float64{1.0, -1.0} {
						ix := spec.Input.X + a*dx + sign*h*nx
						iy := spec.Input.Y + a*dy + sign*h*ny
						cand := schema.Design{
							Shafts: []schema.Shaft{
								{ID: spec.Input.ShaftID, X: spec.Input.X, Y: spec.Input.Y, Radius: spec.Input.Radius},
								{ID: "idler", X: ix, Y: iy, Radius: spec.Constraints.MinShaftRadius + 1.0},
								{ID: out.ShaftID, X: out.X, Y: out.Y, Radius: out.Radius},
							},
							Gears: []schema.Gear{
								{ID: "g_in", ShaftID: spec.Input.ShaftID, Layer: layer, Module: mod, Teeth: zi, FaceWidth: fw},
								{ID: "g_mid", ShaftID: "idler", Layer: layer, Module: mod, Teeth: zm, FaceWidth: fw},
								{ID: "g_out", ShaftID: out.ShaftID, Layer: layer, Module: mod, Teeth: zo, FaceWidth: fw},
							},
						}
						res := physics.Evaluate(spec, cand)
						if res.Feasible {
							return cand
						}
						if res.Score.TotalScore > bestScore {
							bestScore = res.Score.TotalScore
							best = cand
						}
					}
				}
			}
		}
	}

	return best
}
