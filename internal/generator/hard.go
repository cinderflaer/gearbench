package generator

import (
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/cinderflaer/gearbench/internal/schema"
)

// GenerateHardSuite generates n tasks per Frontier Hard Tier (Tiers 6..8, total 3*n tasks)
// deterministically from baseSeed.
func GenerateHardSuite(baseSeed int64, perTier int) ([]schema.TaskBundle, error) {
	if perTier <= 0 {
		return nil, fmt.Errorf("perTier must be > 0, got %d", perTier)
	}
	bundles := make([]schema.TaskBundle, 0, 3*perTier)
	for t := schema.TierLabyrinthCorridor; t <= schema.TierFrontierIndustrial; t++ {
		for i := 0; i < perTier; i++ {
			seed := baseSeed + int64(t)*10000 + int64(i)
			b, err := Generate(t, seed)
			if err != nil {
				return nil, fmt.Errorf("hard suite tier %d index %d: %w", t, i, err)
			}
			bundles = append(bundles, b)
		}
	}
	return bundles, nil
}

func (b *synthBuilder) rectClearsDesignTight(rx, ry, rw, rh float64, layers []int, gearMargin, obsMargin float64) bool {
	if rx < b.spec.Chassis.WallClearance || ry < b.spec.Chassis.WallClearance ||
		rx+rw > b.spec.Chassis.Width-b.spec.Chassis.WallClearance ||
		ry+rh > b.spec.Chassis.Height-b.spec.Chassis.WallClearance {
		return false
	}
	obs := schema.Obstacle{X: rx, Y: ry, Width: rw, Height: rh, Layers: layers}
	buf := b.spec.Constraints.MinClearance + gearMargin

	for _, g := range b.gears {
		if !obs.BlocksLayer(g.Layer) {
			continue
		}
		s := b.byID[g.ShaftID].shaft
		if pointRectDist(s.X, s.Y, rx, ry, rw, rh) < g.TipRadius()+buf {
			return false
		}
	}
	for _, ss := range b.shafts {
		for l := ss.minLayer; l <= ss.maxLayer; l++ {
			if !obs.BlocksLayer(l) {
				continue
			}
			if pointRectDist(ss.shaft.X, ss.shaft.Y, rx, ry, rw, rh) < ss.shaft.Radius+buf {
				return false
			}
		}
	}
	for _, existing := range b.spec.Obstacles {
		if rectsOverlapWithMargin(rx, ry, rw, rh, existing.X, existing.Y, existing.Width, existing.Height, obsMargin) {
			return false
		}
	}
	return true
}

// packDenseObstacles packs chord-blocking and pocket-filling obstacles tightly around
// the reference gear train, leaving narrow ~3-6 mm corridors to defeat trivial shortcuts.
func (b *synthBuilder) packDenseObstacles(chords [][2]*synthShaft, maxCount int, layerPatterns [][]int) int {
	if len(layerPatterns) == 0 {
		layerPatterns = [][]int{nil}
	}
	const (
		gearMargin = 2.0 // leaves ~3 mm clearance around reference gears/shafts
		obsMargin  = 3.0
	)

	// 1. Place chord-blocking obstacles across key input->output lines of sight.
	chordSizes := [][2]float64{{34, 34}, {38, 24}, {24, 38}, {28, 18}, {18, 28}, {22, 22}, {16, 16}}
	chordOffsets := []float64{0, 10, -10, 20, -20, 30, -30}
	chordTs := []float64{0.0, 0.14, -0.14, 0.28, -0.28}

	for ci, pair := range chords {
		if len(b.spec.Obstacles) >= maxCount {
			break
		}
		a, c := pair[0], pair[1]
		if a == nil || c == nil {
			continue
		}
		midX := (a.shaft.X + c.shaft.X) / 2.0
		midY := (a.shaft.Y + c.shaft.Y) / 2.0
		dx := c.shaft.X - a.shaft.X
		dy := c.shaft.Y - a.shaft.Y
		chordLen := math.Hypot(dx, dy)
		if chordLen >= 20 {
			nx, ny := -dy/chordLen, dx/chordLen
			var layers []int
			if len(layerPatterns) > 0 {
				idx := ci % len(layerPatterns)
				if idx >= 0 && idx < len(layerPatterns) {
					layers = layerPatterns[idx]
				}
			}
			placed := false
			for _, sz := range chordSizes {
				for _, off := range chordOffsets {
					for _, t := range chordTs {
						cx := midX + t*dx + off*nx
						cy := midY + t*dy + off*ny
						rx := round2(cx - sz[0]/2.0)
						ry := round2(cy - sz[1]/2.0)
						if b.rectClearsDesignTight(rx, ry, sz[0], sz[1], layers, gearMargin, obsMargin) {
							b.spec.Obstacles = append(b.spec.Obstacles, schema.Obstacle{
								ID:     fmt.Sprintf("obs_corridor_%d", len(b.spec.Obstacles)+1),
								X:      rx,
								Y:      ry,
								Width:  sz[0],
								Height: sz[1],
								Layers: layers,
							})
							placed = true
							break
						}
					}
					if placed {
						break
					}
				}
				if placed {
					break
				}
			}
		}
	}

	// 2. Pack open pockets throughout the chassis using mixed small & medium blocks.
	pocketSizes := [][2]float64{
		{36, 26}, {26, 36}, {30, 30}, {28, 18}, {18, 28},
		{24, 24}, {22, 16}, {16, 22}, {16, 16},
	}
	wSpan := b.spec.Chassis.Width - 2*b.spec.Chassis.WallClearance
	hSpan := b.spec.Chassis.Height - 2*b.spec.Chassis.WallClearance
	for tries := 0; tries < 600 && len(b.spec.Obstacles) < maxCount; tries++ {
		sz := pocketSizes[b.rng.IntN(len(pocketSizes))]
		if wSpan <= sz[0] || hSpan <= sz[1] {
			continue
		}
		x := round2(b.spec.Chassis.WallClearance + b.rng.Float64()*(wSpan-sz[0]))
		y := round2(b.spec.Chassis.WallClearance + b.rng.Float64()*(hSpan-sz[1]))
		var layers []int
		if len(layerPatterns) > 0 {
			idx := len(b.spec.Obstacles) % len(layerPatterns)
			if idx >= 0 && idx < len(layerPatterns) {
				layers = layerPatterns[idx]
			}
		}
		if b.rectClearsDesignTight(x, y, sz[0], sz[1], layers, gearMargin, obsMargin) {
			b.spec.Obstacles = append(b.spec.Obstacles, schema.Obstacle{
				ID:     fmt.Sprintf("obs_pocket_%d", len(b.spec.Obstacles)+1),
				X:      x,
				Y:      y,
				Width:  sz[0],
				Height: sz[1],
				Layers: layers,
			})
		}
	}

	return len(b.spec.Obstacles)
}

func orderedAngleRange(a, b float64) (float64, float64) {
	if a <= b {
		return a, b
	}
	return b, a
}

//syubil:requires nonnil(rng)
func buildTier6(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          380,
		Height:         260,
		NumLayers:      3,
		LayerThickness: 12,
		WallClearance:  5,
	}
	spec.Constraints.MeshTolerance = 0.02
	spec.Constraints.MinContactSafetyFactor = 1.25
	spec.Description = "Tier 6 (Labyrinth Corridor): Route a 5-stage 2.5D serpentine gear train across 3 layers through a densely packed obstacle maze with 0.02 mm mesh tolerance, 0.1% RPM precision, Hertzian contact stress limit, and tight mass/gear budgets."

	b := newBuilder(rng, spec)
	flip := 1.0
	inY := 65.0 + rng.Float64()*35.0
	if rng.IntN(2) == 0 {
		flip = -1.0
		inY = 160.0 + rng.Float64()*35.0
	}
	inShaft := b.addRootShaft("input", 45+rng.Float64()*15, inY, 5.0, 0, inRPM*inDir.Sign())

	// 5-stage serpentine path (6 shafts, 8 gears) weaving L0 -> L1 -> L2.
	a1Lo, a1Hi := orderedAngleRange(flip*0.35, flip*0.95)
	s1, ok := b.addMeshedStep(inShaft, "s1", 0, 1.5, 16+rng.IntN(6), 26+rng.IntN(10), 10.0, 5.0, a1Lo, a1Hi, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	a2Lo, a2Hi := orderedAngleRange(-flip*0.95, -flip*0.30)
	s2, ok := b.addMeshedStep(s1, "s2", 1, 2.0, 16+rng.IntN(6), 24+rng.IntN(10), 11.0, 5.5, a2Lo, a2Hi, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	a3Lo, a3Hi := orderedAngleRange(flip*0.30, flip*0.95)
	s3, ok := b.addMeshedStep(s2, "s3", 1, 2.0, 0, 22+rng.IntN(10), 11.0, 5.5, a3Lo, a3Hi, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	a4Lo, a4Hi := orderedAngleRange(-flip*0.90, -flip*0.25)
	s4, ok := b.addMeshedStep(s3, "s4", 2, 2.0, 16+rng.IntN(6), 24+rng.IntN(10), 12.0, 6.0, a4Lo, a4Hi, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	outA, ok := b.addMeshedStep(s4, "output_a", 2, 2.0, 0, 22+rng.IntN(10), 12.0, 6.0, -0.55, 0.55, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	targetObs := 10 + rng.IntN(5) // 10..14 obstacles
	placed := b.packDenseObstacles(
		[][2]*synthShaft{{inShaft, outA}, {inShaft, s3}, {s1, outA}},
		targetObs,
		[][]int{nil, {0, 1}, {1, 2}, nil},
	)
	if placed < 10 {
		return schema.TaskBundle{}, false
	}

	outTorque := round2(10.0 + rng.Float64()*8.0)
	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: outA, portLayer: 2, tolPct: 0.1, torque: outTorque},
	}, 1.25)
}

//syubil:requires nonnil(rng)
func buildTier7(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          420,
		Height:         300,
		NumLayers:      4,
		LayerThickness: 14,
		WallClearance:  5,
	}
	spec.Constraints.MeshTolerance = 0.02
	spec.Constraints.MinContactSafetyFactor = 1.30
	spec.Description = "Tier 7 (Force-Balanced Compound): 4-layer 3-output power-splitting gearbox with dense obstacles, 0.05% RPM precision, Hertzian contact stress limit, 2D vector radial bearing load limit, and tight mass/gear budgets."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 52+rng.Float64()*16, 135+rng.Float64()*30, 5.0, 0, inRPM*inDir.Sign())

	// Primary compound splitter on Layer 0.
	hub, ok := b.addMeshedStep(inShaft, "splitter", 0, 2.0, 18+rng.IntN(6), 28+rng.IntN(10), 13.0, 6.0, -0.25, 0.25, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch A (Layer 1, upper): 2-hop reduction to output_a.
	midA, ok := b.addMeshedStep(hub, "branch_a1", 1, 2.0, 16+rng.IntN(6), 26+rng.IntN(10), 13.0, 6.0, 0.55, 1.20, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outA, ok := b.addMeshedStep(midA, "output_a", 1, 2.0, 0, 22+rng.IntN(12), 13.0, 6.0, -0.45, 0.45, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch B (Layer 2, lower): 2-hop reduction to output_b (balances upper radial load).
	midB, ok := b.addMeshedStep(hub, "branch_b1", 2, 2.0, 16+rng.IntN(6), 28+rng.IntN(10), 14.0, 6.0, -1.20, -0.55, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outB, ok := b.addMeshedStep(midB, "output_b", 2, 2.0, 0, 24+rng.IntN(10), 14.0, 6.0, -0.45, 0.45, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch C (Layer 3, forward auxiliary): direct step off splitter.
	outC, ok := b.addMeshedStep(hub, "output_c", 3, 2.0, 22+rng.IntN(8), 18+rng.IntN(8), 12.0, 5.5, -0.45, 0.45, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	targetObs := 8 + rng.IntN(5) // 8..12 obstacles
	placed := b.packDenseObstacles(
		[][2]*synthShaft{{inShaft, outA}, {inShaft, outB}, {inShaft, outC}},
		targetObs,
		[][]int{nil, {0, 1}, {2, 3}, {1, 2}, nil},
	)
	if placed < 8 {
		return schema.TaskBundle{}, false
	}

	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: outA, portLayer: 1, tolPct: 0.05, torque: round2(12.0 + rng.Float64()*8.0)},
		{shaft: outB, portLayer: 2, tolPct: 0.05, torque: round2(14.0 + rng.Float64()*8.0)},
		{shaft: outC, portLayer: 3, tolPct: 0.05, torque: round2(6.0 + rng.Float64()*5.0)},
	}, 1.25)
}

//syubil:requires nonnil(rng)
func buildTier8(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          460,
		Height:         340,
		NumLayers:      5,
		LayerThickness: 14,
		WallClearance:  5,
	}
	spec.Constraints.MeshTolerance = 0.02
	spec.Constraints.MinContactSafetyFactor = 1.30
	spec.Description = "Tier 8 (Frontier Industrial 4-Output): 5-layer 4-output industrial gearbox with dense full-height and layer-specific obstacles, 0.05% RPM precision, Hertzian pitting & 2D bearing load limits, and ultra-tight mass/gear budgets."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 52+rng.Float64()*16, 155+rng.Float64()*30, 5.5, 0, inRPM*inDir.Sign())

	// Primary countershaft on Layer 0.
	hub, ok := b.addMeshedStep(inShaft, "main_counter", 0, 2.0, 18+rng.IntN(6), 30+rng.IntN(8), 14.0, 6.5, -0.25, 0.25, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch A (Layer 1, upper slow output).
	midA, ok := b.addMeshedStep(hub, "stage_a1", 1, 2.0, 16+rng.IntN(6), 28+rng.IntN(8), 14.0, 6.0, 0.65, 1.25, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outA, ok := b.addMeshedStep(midA, "output_a", 1, 2.0, 0, 24+rng.IntN(10), 14.0, 6.5, -0.40, 0.45, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch B (Layer 2, lower slow output).
	midB, ok := b.addMeshedStep(hub, "stage_b1", 2, 2.0, 16+rng.IntN(6), 28+rng.IntN(10), 14.0, 6.0, -1.25, -0.65, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outB, ok := b.addMeshedStep(midB, "output_b", 2, 2.0, 0, 24+rng.IntN(10), 14.0, 6.5, -0.45, 0.40, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch C (Layer 3, fast auxiliary output off main_counter).
	outC, ok := b.addMeshedStep(hub, "output_c", 3, 1.5, 28+rng.IntN(8), 18+rng.IntN(6), 12.0, 5.5, -0.35, 0.35, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch D (Layer 4, high-torque slow output off stage_b1).
	outD, ok := b.addMeshedStep(midB, "output_d", 4, 2.5, 16+rng.IntN(5), 26+rng.IntN(8), 14.0, 6.5, -0.70, 0.70, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	targetObs := 12 + rng.IntN(5) // 12..16 obstacles
	placed := b.packDenseObstacles(
		[][2]*synthShaft{{inShaft, outA}, {inShaft, outB}, {inShaft, outC}, {inShaft, outD}},
		targetObs,
		[][]int{nil, {0, 1}, {1, 2}, {2, 3}, {3, 4}, nil},
	)
	if placed < 12 {
		return schema.TaskBundle{}, false
	}

	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: outA, portLayer: 1, tolPct: 0.05, torque: round2(14.0 + rng.Float64()*8.0)},
		{shaft: outB, portLayer: 2, tolPct: 0.05, torque: round2(14.0 + rng.Float64()*8.0)},
		{shaft: outC, portLayer: 3, tolPct: 0.05, torque: round2(4.0 + rng.Float64()*4.0)},
		{shaft: outD, portLayer: 4, tolPct: 0.05, torque: round2(18.0 + rng.Float64()*10.0)},
	}, 1.25)
}
