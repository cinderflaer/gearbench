package generator

import (
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/schema"
)

const BenchmarkVersion = "1.0.0"

// Generate deterministically synthesizes a guaranteed-solvable GearBench task and
// its verified reference design for the given difficulty tier and seed.
func Generate(tier schema.Tier, seed int64) (schema.TaskBundle, error) {
	if tier < schema.TierSingleStage || tier > schema.TierFrontierIndustrial {
		return schema.TaskBundle{}, fmt.Errorf("invalid tier %d (must be 1..8)", tier)
	}

	const maxAttempts = 250
	for attempt := uint64(0); attempt < maxAttempts; attempt++ {
		s1 := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(tier)*0xbf58476d1ce4e5b9 ^ (attempt + 1)*0x94d049bb133111eb
		s2 := uint64(seed)*0x517cc1b727220a95 ^ (attempt+17)*0x2545f4914f6cdd1d
		rng := rand.New(rand.NewPCG(s1, s2))

		bundle, ok := tryGenerate(rng, tier, seed)
		if !ok {
			continue
		}
		res := physics.Evaluate(bundle.Spec, bundle.ReferenceDesign)
		if !res.Feasible || res.ErrorCount > 0 || res.WarningCount > 0 {
			continue
		}

		// Populate baseline metrics from verified evaluation.
		bundle.Spec.Baseline = schema.ReferenceBaseline{
			TotalMassGrams:  round2(res.TotalMassGrams),
			GearCount:       len(bundle.ReferenceDesign.Gears),
			ShaftCount:      len(bundle.ReferenceDesign.Shafts),
			MinSafetyFactor: round2(res.MinSafetyFactor),
			InputTorqueNM:   round3(res.RequiredInputTorque),
		}

		// Apply tight Tier 5..8 budgets relative to verified reference.
		switch tier {
		case schema.TierTightIndustrial:
			bundle.Spec.Constraints.MaxMassGrams = round2(res.TotalMassGrams * 1.60)
			bundle.Spec.Constraints.MaxGears = len(bundle.ReferenceDesign.Gears) + 4
		case schema.TierLabyrinthCorridor:
			bundle.Spec.Constraints.MaxMassGrams = round2(res.TotalMassGrams * 1.15)
			bundle.Spec.Constraints.MaxGears = len(bundle.ReferenceDesign.Gears) + 2
		case schema.TierForceBalanced:
			bundle.Spec.Constraints.MaxMassGrams = round2(res.TotalMassGrams * 1.12)
			bundle.Spec.Constraints.MaxGears = len(bundle.ReferenceDesign.Gears) + 2
			if res.MaxBearingLoadN > 0 {
				bundle.Spec.Constraints.MaxBearingLoadN = round2(res.MaxBearingLoadN * 1.20)
			}
		case schema.TierFrontierIndustrial:
			bundle.Spec.Constraints.MaxMassGrams = round2(res.TotalMassGrams * 1.08)
			bundle.Spec.Constraints.MaxGears = len(bundle.ReferenceDesign.Gears) + 2
			if res.MaxBearingLoadN > 0 {
				bundle.Spec.Constraints.MaxBearingLoadN = round2(res.MaxBearingLoadN * 1.15)
			}
		}
		if tier >= schema.TierTightIndustrial {
			// Re-verify with budgets active.
			recheck := physics.Evaluate(bundle.Spec, bundle.ReferenceDesign)
			if !recheck.Feasible || recheck.ErrorCount > 0 || recheck.WarningCount > 0 {
				continue
			}
		}

		return bundle, nil
	}

	return schema.TaskBundle{}, fmt.Errorf("failed to synthesize tier %d task for seed %d after %d attempts", tier, seed, maxAttempts)
}

// GenerateSuite generates n tasks per tier (total 5*n tasks) deterministically from baseSeed.
func GenerateSuite(baseSeed int64, perTier int) ([]schema.TaskBundle, error) {
	if perTier <= 0 {
		return nil, fmt.Errorf("perTier must be > 0, got %d", perTier)
	}
	bundles := make([]schema.TaskBundle, 0, 5*perTier)
	for t := schema.TierSingleStage; t <= schema.TierTightIndustrial; t++ {
		for i := 0; i < perTier; i++ {
			seed := baseSeed + int64(t)*10000 + int64(i)
			b, err := Generate(t, seed)
			if err != nil {
				return nil, fmt.Errorf("suite tier %d index %d: %w", t, i, err)
			}
			bundles = append(bundles, b)
		}
	}
	return bundles, nil
}

type synthShaft struct {
	shaft     schema.Shaft
	signedRPM float64
	minLayer  int
	maxLayer  int
	usedLayer map[int]bool
}

type synthBuilder struct {
	rng    *rand.Rand
	spec   schema.TaskSpec
	shafts []*synthShaft
	byID   map[string]*synthShaft
	gears  []schema.Gear
	nextG  int
}

func newBuilder(rng *rand.Rand, spec schema.TaskSpec) *synthBuilder {
	return &synthBuilder{
		rng:   rng,
		spec:  spec,
		byID:  make(map[string]*synthShaft),
		nextG: 1,
	}
}

func (b *synthBuilder) addRootShaft(id string, x, y, r float64, portLayer int, signedRPM float64) *synthShaft {
	ss := &synthShaft{
		shaft:     schema.Shaft{ID: id, X: round3(x), Y: round3(y), Radius: round3(r)},
		signedRPM: signedRPM,
		minLayer:  portLayer,
		maxLayer:  portLayer,
		usedLayer: make(map[int]bool),
	}
	b.shafts = append(b.shafts, ss)
	b.byID[id] = ss
	return ss
}

func (b *synthBuilder) gearInsideChassis(x, y, tipR float64) bool {
	margin := b.spec.Chassis.WallClearance + 2.5
	return x-tipR >= margin && x+tipR <= b.spec.Chassis.Width-margin &&
		y-tipR >= margin && y+tipR <= b.spec.Chassis.Height-margin
}

func (b *synthBuilder) minTeethForShaft(mod, shaftR float64) int {
	if mod <= 0 {
		return b.spec.Constraints.MinTeeth
	}
	// Require root radius m*(z-2.5)/2 >= shaftR + MinHubWall + 0.5mm safety margin.
	reqRoot := shaftR + b.spec.Constraints.MinHubWall + 0.5
	z := int(math.Ceil((2.0*reqRoot)/mod + 2.5))
	if z < b.spec.Constraints.MinTeeth {
		z = b.spec.Constraints.MinTeeth
	}
	return z
}

// addMeshedStep adds a new shaft (and a meshed gear pair on `layer`) branching from `parent`.
// If `reuseParentGear` is true and parent already has a gear on `layer`, the new gear meshes
// directly with that existing gear on `parent`.
//syubil:requires nonnil(parent)
func (b *synthBuilder) addMeshedStep(
	parent *synthShaft,
	newShaftID string,
	layer int,
	mod float64,
	zParent int,
	zNew int,
	faceWidth float64,
	newShaftRadius float64,
	angleMin float64,
	angleMax float64,
	reuseParentGear bool,
) (*synthShaft, bool) {
	if parent == nil || layer < 0 || layer >= b.spec.Chassis.NumLayers {
		return nil, false
	}

	var existingParentGear *schema.Gear
	if parent.usedLayer[layer] {
		if !reuseParentGear {
			return nil, false
		}
		for i := range b.gears {
			if b.gears[i].ShaftID == parent.shaft.ID && b.gears[i].Layer == layer {
				existingParentGear = &b.gears[i]
				break
			}
		}
		if existingParentGear == nil {
			return nil, false
		}
		mod = existingParentGear.Module
		zParent = existingParentGear.Teeth
		faceWidth = existingParentGear.FaceWidth
	}

	if zParent < b.minTeethForShaft(mod, parent.shaft.Radius) || zParent > b.spec.Constraints.MaxTeeth {
		return nil, false
	}
	if zNew < b.minTeethForShaft(mod, newShaftRadius) || zNew > b.spec.Constraints.MaxTeeth {
		return nil, false
	}

	gParent := schema.Gear{
		ID:        fmt.Sprintf("g%d", b.nextG),
		ShaftID:   parent.shaft.ID,
		Layer:     layer,
		Module:    mod,
		Teeth:     zParent,
		FaceWidth: faceWidth,
	}
	if existingParentGear != nil {
		gParent = *existingParentGear
	}
	gNew := schema.Gear{
		ID:        fmt.Sprintf("g%d", b.nextG+1),
		ShaftID:   newShaftID,
		Layer:     layer,
		Module:    mod,
		Teeth:     zNew,
		FaceWidth: faceWidth,
	}
	if existingParentGear != nil {
		gNew.ID = fmt.Sprintf("g%d", b.nextG)
	}

	// If parent gear is newly added, verify it fits inside chassis and doesn't collide with existing gears/shafts on `layer`.
	if existingParentGear == nil {
		if !b.gearInsideChassis(parent.shaft.X, parent.shaft.Y, gParent.TipRadius()) {
			return nil, false
		}
		if !b.gearClearsExisting(parent.shaft.X, parent.shaft.Y, gParent.TipRadius(), layer, parent.shaft.ID, "") {
			return nil, false
		}
		// Check if extending parent's axial span hits any gear on intermediate layers.
		newMinL := min(parent.minLayer, layer)
		newMaxL := max(parent.maxLayer, layer)
		if !b.shaftSpanClearsGears(parent.shaft.ID, parent.shaft.X, parent.shaft.Y, parent.shaft.Radius, newMinL, newMaxL) {
			return nil, false
		}
	}

	centerDist := gParent.PitchRadius() + gNew.PitchRadius()
	mc := b.spec.Constraints.MinClearance + 1.5 // extra margin to prevent accidental secondary meshes

	// Sample candidate placement angles in [angleMin, angleMax].
	for tries := 0; tries < 40; tries++ {
		ang := angleMin + b.rng.Float64()*(angleMax-angleMin)
		nx := round3(parent.shaft.X + centerDist*math.Cos(ang))
		ny := round3(parent.shaft.Y + centerDist*math.Sin(ang))

		// Verify rounded center distance stays well within MeshTolerance.
		actualDist := math.Hypot(nx-parent.shaft.X, ny-parent.shaft.Y)
		if math.Abs(actualDist-centerDist) > b.spec.Constraints.MeshTolerance*0.25 {
			continue
		}

		if !b.gearInsideChassis(nx, ny, gNew.TipRadius()) {
			continue
		}

		// Verify new shaft clears all existing shafts on overlapping layers.
		shaftOK := true
		for _, os := range b.shafts {
			if layer < os.minLayer || layer > os.maxLayer {
				continue
			}
			if math.Hypot(nx-os.shaft.X, ny-os.shaft.Y) < newShaftRadius+os.shaft.Radius+mc {
				shaftOK = false
				break
			}
		}
		if !shaftOK {
			continue
		}

		// Verify new gear clears all existing gears (except its mate on parent) and passing shafts on `layer`.
		if !b.gearClearsExisting(nx, ny, gNew.TipRadius(), layer, newShaftID, parent.shaft.ID) {
			continue
		}

		// Commit step!
		if existingParentGear == nil {
			b.gears = append(b.gears, gParent)
			b.nextG++
			parent.usedLayer[layer] = true
			if layer < parent.minLayer {
				parent.minLayer = layer
			}
			if layer > parent.maxLayer {
				parent.maxLayer = layer
			}
		}

		denomZ := float64(zNew)
		var newRPM float64
		if denomZ > 0 {
			newRPM = parent.signedRPM * (-float64(zParent) / denomZ)
		} else {
			return nil, false
		}
		ns := &synthShaft{
			shaft:     schema.Shaft{ID: newShaftID, X: nx, Y: ny, Radius: round3(newShaftRadius)},
			signedRPM: newRPM,
			minLayer:  layer,
			maxLayer:  layer,
			usedLayer: map[int]bool{layer: true},
		}
		b.shafts = append(b.shafts, ns)
		b.byID[newShaftID] = ns
		b.gears = append(b.gears, gNew)
		b.nextG++
		return ns, true
	}

	return nil, false
}

func (b *synthBuilder) gearClearsExisting(gx, gy, tipR float64, layer int, ownShaftID, mateShaftID string) bool {
	mc := b.spec.Constraints.MinClearance + 1.5
	for _, eg := range b.gears {
		if eg.Layer != layer {
			continue
		}
		if eg.ShaftID == mateShaftID {
			continue
		}
		es := b.byID[eg.ShaftID]
		d := math.Hypot(gx-es.shaft.X, gy-es.shaft.Y)
		if d < tipR+eg.TipRadius()+mc {
			return false
		}
	}
	for _, os := range b.shafts {
		if os.shaft.ID == ownShaftID || os.shaft.ID == mateShaftID {
			continue
		}
		if layer < os.minLayer || layer > os.maxLayer {
			continue
		}
		d := math.Hypot(gx-os.shaft.X, gy-os.shaft.Y)
		if d < tipR+os.shaft.Radius+mc {
			return false
		}
	}
	return true
}

func (b *synthBuilder) shaftSpanClearsGears(shaftID string, sx, sy, sr float64, minL, maxL int) bool {
	mc := b.spec.Constraints.MinClearance + 1.5
	for _, eg := range b.gears {
		if eg.ShaftID == shaftID {
			continue
		}
		if eg.Layer < minL || eg.Layer > maxL {
			continue
		}
		es := b.byID[eg.ShaftID]
		d := math.Hypot(sx-es.shaft.X, sy-es.shaft.Y)
		if d < eg.TipRadius()+sr+mc {
			return false
		}
	}
	return true
}

func (b *synthBuilder) rectClearsDesign(rx, ry, rw, rh float64, layers []int) bool {
	if rx < b.spec.Chassis.WallClearance || ry < b.spec.Chassis.WallClearance ||
		rx+rw > b.spec.Chassis.Width-b.spec.Chassis.WallClearance ||
		ry+rh > b.spec.Chassis.Height-b.spec.Chassis.WallClearance {
		return false
	}
	obs := schema.Obstacle{X: rx, Y: ry, Width: rw, Height: rh, Layers: layers}
	buf := b.spec.Constraints.MinClearance + 2.5

	for _, g := range b.gears {
		if !obs.BlocksLayer(g.Layer) {
			continue
		}
		s := b.byID[g.ShaftID].shaft
		d := pointRectDist(s.X, s.Y, rx, ry, rw, rh)
		if d < g.TipRadius()+buf {
			return false
		}
	}
	for _, ss := range b.shafts {
		for l := ss.minLayer; l <= ss.maxLayer; l++ {
			if !obs.BlocksLayer(l) {
				continue
			}
			d := pointRectDist(ss.shaft.X, ss.shaft.Y, rx, ry, rw, rh)
			if d < ss.shaft.Radius+buf {
				return false
			}
		}
	}
	for _, existing := range b.spec.Obstacles {
		if rectsOverlapWithMargin(rx, ry, rw, rh, existing.X, existing.Y, existing.Width, existing.Height, 6.0) {
			return false
		}
	}
	return true
}

func pointRectDist(px, py, rx, ry, rw, rh float64) float64 {
	cx := math.Max(rx, math.Min(px, rx+rw))
	cy := math.Max(ry, math.Min(py, ry+rh))
	return math.Hypot(px-cx, py-cy)
}

func rectsOverlapWithMargin(x1, y1, w1, h1, x2, y2, w2, h2, margin float64) bool {
	return x1-margin < x2+w2 && x1+w1+margin > x2 && y1-margin < y2+h2 && y1+h1+margin > y2
}

// tryPlaceBlockingObstacle tries to place a rectangular keep-out obstacle near the direct chord
// between shafts a and c, forcing solvers to route around it while staying clear of the reference train.
//syubil:requires nonnil(a) && nonnil(c)
func (b *synthBuilder) tryPlaceBlockingObstacle(id string, a, c *synthShaft, layers []int) bool {
	if a == nil || c == nil {
		return false
	}
	midX := (a.shaft.X + c.shaft.X) / 2.0
	midY := (a.shaft.Y + c.shaft.Y) / 2.0
	dx := c.shaft.X - a.shaft.X
	dy := c.shaft.Y - a.shaft.Y
	chordLen := math.Hypot(dx, dy)
	if chordLen < 20 {
		return false
	}
	nx, ny := -dy/chordLen, dx/chordLen

	sizes := [][2]float64{{36, 36}, {44, 28}, {28, 44}, {26, 26}, {20, 20}}
	offsets := []float64{0, 10, -10, 20, -20, 30, -30}

	for _, sz := range sizes {
		for _, off := range offsets {
			for _, t := range []float64{0.0, 0.12, -0.12} {
				cx := midX + t*dx + off*nx
				cy := midY + t*dy + off*ny
				rx := round2(cx - sz[0]/2.0)
				ry := round2(cy - sz[1]/2.0)
				if b.rectClearsDesign(rx, ry, sz[0], sz[1], layers) {
					b.spec.Obstacles = append(b.spec.Obstacles, schema.Obstacle{
						ID:     id,
						X:      rx,
						Y:      ry,
						Width:  sz[0],
						Height: sz[1],
						Layers: layers,
					})
					return true
				}
			}
		}
	}
	return false
}

// tryPlaceFreeObstacle places an additional spatial keep-out zone anywhere valid inside the chassis.
func (b *synthBuilder) tryPlaceFreeObstacle(id string, layers []int) bool {
	for tries := 0; tries < 80; tries++ {
		w := round2(22.0 + b.rng.Float64()*28.0)
		h := round2(22.0 + b.rng.Float64()*28.0)
		x := round2(b.spec.Chassis.WallClearance + b.rng.Float64()*(b.spec.Chassis.Width-2*b.spec.Chassis.WallClearance-w))
		y := round2(b.spec.Chassis.WallClearance + b.rng.Float64()*(b.spec.Chassis.Height-2*b.spec.Chassis.WallClearance-h))
		if b.rectClearsDesign(x, y, w, h, layers) {
			b.spec.Obstacles = append(b.spec.Obstacles, schema.Obstacle{
				ID:     id,
				X:      x,
				Y:      y,
				Width:  w,
				Height: h,
				Layers: layers,
			})
			return true
		}
	}
	return false
}

//syubil:requires nonnil(rng)
func tryGenerate(rng *rand.Rand, tier schema.Tier, seed int64) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	constraints := schema.DefaultConstraints()
	material := schema.DefaultSteel()

	spec := schema.TaskSpec{
		ID:          fmt.Sprintf("gb-t%d-%06d", tier, seed),
		Version:     BenchmarkVersion,
		Seed:        seed,
		Tier:        tier,
		TierName:    tier.Name(),
		Material:    material,
		Constraints: constraints,
	}

	inputRPMs := []float64{900, 1200, 1500, 1800, 2400}
	inRPM := inputRPMs[rng.IntN(len(inputRPMs))]
	inDir := schema.DirCW
	if rng.IntN(2) == 0 {
		inDir = schema.DirCCW
	}

	switch tier {
	case schema.TierSingleStage:
		return buildTier1(rng, spec, inRPM, inDir)
	case schema.TierObstacleRouting:
		return buildTier2(rng, spec, inRPM, inDir)
	case schema.TierCompoundReduction:
		return buildTier3(rng, spec, inRPM, inDir)
	case schema.TierBranchedOutputs:
		return buildTier4(rng, spec, inRPM, inDir)
	case schema.TierTightIndustrial:
		return buildTier5(rng, spec, inRPM, inDir)
	case schema.TierLabyrinthCorridor:
		return buildTier6(rng, spec, inRPM, inDir)
	case schema.TierForceBalanced:
		return buildTier7(rng, spec, inRPM, inDir)
	case schema.TierFrontierIndustrial:
		return buildTier8(rng, spec, inRPM, inDir)
	default:
		return schema.TaskBundle{}, false
	}
}

//syubil:requires nonnil(rng)
func buildTier1(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          240,
		Height:         150,
		NumLayers:      2,
		LayerThickness: 12,
		WallClearance:  5,
	}
	spec.Description = "Tier 1 (Single-Stage): Design a collision-free spur gear train matching exact pitch center distance, target output RPM, rotation direction, and tooth bending safety factor."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 45+rng.Float64()*20, 55+rng.Float64()*40, 5.0, 0, inRPM*inDir.Sign())

	mod := []float64{1.5, 2.0}[rng.IntN(2)]
	stages := 1 + rng.IntN(2) // 1 or 2 meshes
	curr := inShaft
	for i := 0; i < stages; i++ {
		z1 := 16 + rng.IntN(12)
		z2 := 24 + rng.IntN(24)
		sid := fmt.Sprintf("s%d", i+1)
		if i == stages-1 {
			sid = "output_a"
		}
		var ok bool
		curr, ok = b.addMeshedStep(curr, sid, 0, mod, z1, z2, 8.0, 5.0, -0.55, 0.55, i > 0)
		if !ok {
			return schema.TaskBundle{}, false
		}
	}

	outTorque := round2(3.0 + rng.Float64()*6.0)
	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: curr, portLayer: 0, tolPct: 1.0, torque: outTorque},
	}, 1.35)
}

//syubil:requires nonnil(rng)
func buildTier2(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          310,
		Height:         210,
		NumLayers:      2,
		LayerThickness: 12,
		WallClearance:  5,
	}
	spec.Description = "Tier 2 (Obstacle Routing): Route a multi-gear drive train around structural keep-out obstacles blocking the direct line-of-sight between input and output shafts."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 45+rng.Float64()*15, 90+rng.Float64()*30, 5.0, 0, inRPM*inDir.Sign())

	mod := []float64{1.5, 2.0}[rng.IntN(2)]
	arcSign := 1.0
	if rng.IntN(2) == 0 {
		arcSign = -1.0
	}

	// Build a 3- or 4-hop curved arc (up then across then down) to create a central corridor for a blocking obstacle.
	angles := [][2]float64{
		{arcSign * 0.70, arcSign * 1.15},
		{-0.15, 0.15},
		{-arcSign * 1.15, -arcSign * 0.65},
	}
	curr := inShaft
	for i, ar := range angles {
		lo, hi := ar[0], ar[1]
		if lo > hi {
			lo, hi = hi, lo
		}
		z1 := 16 + rng.IntN(10)
		z2 := 20 + rng.IntN(18)
		sid := fmt.Sprintf("idler_%d", i+1)
		if i == len(angles)-1 {
			sid = "output_a"
		}
		var ok bool
		curr, ok = b.addMeshedStep(curr, sid, 0, mod, z1, z2, 9.0, 5.0, lo, hi, i > 0)
		if !ok {
			return schema.TaskBundle{}, false
		}
	}

	// Place a blocking obstacle across the direct chord between input and output_a.
	if !b.tryPlaceBlockingObstacle("obs_spar_1", inShaft, curr, nil) {
		return schema.TaskBundle{}, false
	}
	_ = b.tryPlaceFreeObstacle("obs_housing_2", nil)

	outTorque := round2(5.0 + rng.Float64()*8.0)
	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: curr, portLayer: 0, tolPct: 1.0, torque: outTorque},
	}, 1.35)
}

//syubil:requires nonnil(rng)
func buildTier3(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          300,
		Height:         210,
		NumLayers:      3,
		LayerThickness: 14,
		WallClearance:  5,
	}
	spec.Description = "Tier 3 (Compound 2.5D Reduction): Synthesize a multi-layer compound gear train achieving high speed reduction and surviving high-torque Lewis tooth bending stress on the output stage."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 55+rng.Float64()*20, 75+rng.Float64()*60, 5.0, 0, inRPM*inDir.Sign())

	// Stage 1 (Layer 0): high-speed / lower-torque, m=1.5
	z1a := 14 + rng.IntN(6)
	z1b := 36 + rng.IntN(20)
	s1, ok := b.addMeshedStep(inShaft, "compound_1", 0, 1.5, z1a, z1b, 8.0, 5.0, -0.6, 0.6, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Stage 2 (Layer 1): compound reduction, stepped-up module m=2.0 or 2.5 and wider face width for torque!
	mod2 := []float64{2.0, 2.5}[rng.IntN(2)]
	z2a := 14 + rng.IntN(6)
	z2b := 34 + rng.IntN(22)
	s2, ok := b.addMeshedStep(s1, "output_a", 1, mod2, z2a, z2b, 13.0, 6.0, -0.9, 0.9, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Optional 3rd layer hop for extra reduction ~20% of the time or keep 2-stage high reduction.
	outShaft := s2
	outLayer := 1
	if rng.IntN(2) == 0 {
		s2.shaft.ID = "compound_2"
		b.byID["compound_2"] = s2
		delete(b.byID, "output_a")
		for i := range b.gears {
			if b.gears[i].ShaftID == "output_a" {
				b.gears[i].ShaftID = "compound_2"
			}
		}
		s3, ok := b.addMeshedStep(s2, "output_a", 2, 2.5, 16+rng.IntN(5), 28+rng.IntN(16), 14.0, 7.0, -1.2, 1.2, false)
		if !ok {
			return schema.TaskBundle{}, false
		}
		outShaft = s3
		outLayer = 2
	}

	_ = b.tryPlaceFreeObstacle("obs_frame_1", nil)

	// Choose torque high enough that thin m=1.0 gears would fail Lewis stress, while reference passes with SF >= 1.7.
	outRPM := math.Abs(outShaft.signedRPM)
	if outRPM <= 0 {
		return schema.TaskBundle{}, false
	}
	ratio := math.Abs(inRPM) / outRPM
	outTorque := round2(math.Min(55.0, math.Max(16.0, ratio*2.8)))
	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: outShaft, portLayer: outLayer, tolPct: 1.0, torque: outTorque},
	}, 1.30)
}

//syubil:requires nonnil(rng)
func buildTier4(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          360,
		Height:         260,
		NumLayers:      3,
		LayerThickness: 14,
		WallClearance:  5,
	}
	spec.Description = "Tier 4 (Branched Multi-Output): Design a power-splitting 2.5D gearbox driving two independent output shafts at distinct RPMs, spin directions, and torque loads without kinematic locks or obstacle collisions."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 55+rng.Float64()*15, 115+rng.Float64()*30, 5.0, 0, inRPM*inDir.Sign())

	// Shared primary shaft (Layer 0).
	hub, ok := b.addMeshedStep(inShaft, "splitter", 0, 2.0, 18+rng.IntN(6), 30+rng.IntN(14), 11.0, 6.0, -0.35, 0.35, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Upper branch (Layer 1): compound reduction to output_a.
	midA, ok := b.addMeshedStep(hub, "branch_a1", 1, 2.0, 16+rng.IntN(6), 28+rng.IntN(14), 11.0, 5.5, 0.35, 1.10, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outA, ok := b.addMeshedStep(midA, "output_a", 1, 2.0, 0, 22+rng.IntN(14), 11.0, 5.5, -0.45, 0.35, true)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Lower branch (Layer 2): direct compound step to output_b (different speed & opposite parity vs midA).
	outB, ok := b.addMeshedStep(hub, "output_b", 2, 2.5, 16+rng.IntN(6), 32+rng.IntN(16), 13.0, 6.0, -1.15, -0.25, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	obsPlaced := 0
	if b.tryPlaceBlockingObstacle("obs_core_1", inShaft, outA, nil) || b.tryPlaceFreeObstacle("obs_core_1", nil) {
		obsPlaced++
	}
	if b.tryPlaceFreeObstacle("obs_core_2", nil) {
		obsPlaced++
	}
	if obsPlaced < 1 {
		return schema.TaskBundle{}, false
	}

	tA := round2(10.0 + rng.Float64()*10.0)
	tB := round2(14.0 + rng.Float64()*14.0)
	return finalizeBundle(b, inShaft, inRPM, inDir, []outSpecReq{
		{shaft: outA, portLayer: 1, tolPct: 1.0, torque: tA},
		{shaft: outB, portLayer: 2, tolPct: 1.0, torque: tB},
	}, 1.30)
}

//syubil:requires nonnil(rng)
func buildTier5(rng *rand.Rand, spec schema.TaskSpec, inRPM float64, inDir schema.Direction) (schema.TaskBundle, bool) {
	if rng == nil {
		return schema.TaskBundle{}, false
	}
	spec.Chassis = schema.ChassisSpec{
		Width:          390,
		Height:         280,
		NumLayers:      4,
		LayerThickness: 14,
		WallClearance:  5,
	}
	spec.Description = "Tier 5 (Tight Industrial): Multi-output 4-layer gearbox with layer-specific keep-out obstacles, 0.5% RPM precision, high-torque Lewis stress constraints, and strict mass & gear-count budgets."

	b := newBuilder(rng, spec)
	inShaft := b.addRootShaft("input", 55+rng.Float64()*15, 125+rng.Float64()*30, 5.0, 0, inRPM*inDir.Sign())

	// Primary splitter on Layer 0.
	hub, ok := b.addMeshedStep(inShaft, "main_counter", 0, 2.0, 16+rng.IntN(6), 32+rng.IntN(14), 12.0, 6.0, -0.35, 0.35, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch A (Layer 1 -> Layer 2): compound high-reduction heavy output.
	a1, ok := b.addMeshedStep(hub, "stage_a1", 1, 2.0, 15+rng.IntN(5), 32+rng.IntN(12), 12.0, 6.0, 0.35, 1.05, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outA, ok := b.addMeshedStep(a1, "output_a", 2, 2.5, 15+rng.IntN(5), 30+rng.IntN(14), 14.0, 6.5, -0.50, 0.45, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Branch B (Layer 2 -> Layer 3): lower routed output.
	b1, ok := b.addMeshedStep(hub, "stage_b1", 2, 2.0, 18+rng.IntN(6), 26+rng.IntN(12), 12.0, 5.5, -1.05, -0.35, false)
	if !ok {
		return schema.TaskBundle{}, false
	}
	outB, ok := b.addMeshedStep(b1, "output_b", 3, 2.5, 16+rng.IntN(5), 26+rng.IntN(14), 13.0, 6.0, -0.40, 0.55, false)
	if !ok {
		return schema.TaskBundle{}, false
	}

	// Optional 3rd auxiliary fast output off main_counter on Layer 3.
	reqs := []outSpecReq{
		{shaft: outA, portLayer: 2, tolPct: 0.5, torque: round2(22.0 + rng.Float64()*14.0)},
		{shaft: outB, portLayer: 3, tolPct: 0.5, torque: round2(18.0 + rng.Float64()*12.0)},
	}
	if outC, ok := b.addMeshedStep(hub, "output_c", 3, 1.5, 24+rng.IntN(8), 16+rng.IntN(6), 9.0, 5.0, -0.35, 0.35, false); ok {
		reqs = append(reqs, outSpecReq{shaft: outC, portLayer: 3, tolPct: 0.5, torque: round2(4.0 + rng.Float64()*4.0)})
	}

	// Place at least 2 obstacles including at least 1 layer-specific keep-out block!
	placed := 0
	layerSpecific := 0
	if b.tryPlaceBlockingObstacle("obs_bulkhead_1", inShaft, outA, nil) {
		placed++
	}
	if b.tryPlaceBlockingObstacle("obs_shelf_2", inShaft, outB, []int{0, 1}) {
		placed++
		layerSpecific++
	}
	if b.tryPlaceFreeObstacle("obs_boss_3", []int{2, 3}) {
		placed++
		layerSpecific++
	}
	if layerSpecific == 0 {
		if b.tryPlaceFreeObstacle("obs_layer_guard", []int{0, 1}) {
			placed++
			layerSpecific++
		}
	}
	if placed < 2 || layerSpecific < 1 {
		return schema.TaskBundle{}, false
	}

	return finalizeBundle(b, inShaft, inRPM, inDir, reqs, 1.25)
}

type outSpecReq struct {
	shaft     *synthShaft
	portLayer int
	tolPct    float64
	torque    float64
}

//syubil:requires nonnil(b) && nonnil(inShaft)
func finalizeBundle(b *synthBuilder, inShaft *synthShaft, inRPM float64, inDir schema.Direction, outs []outSpecReq, torqueMargin float64) (schema.TaskBundle, bool) {
	if b == nil || inShaft == nil {
		return schema.TaskBundle{}, false
	}
	if b.spec.Chassis.LayerThickness > 0 {
		b.spec.Constraints.MaxFaceWidth = math.Min(b.spec.Constraints.MaxFaceWidth, b.spec.Chassis.LayerThickness)
	}
	b.spec.Input = schema.InputPortSpec{
		ShaftID:   inShaft.shaft.ID,
		X:         inShaft.shaft.X,
		Y:         inShaft.shaft.Y,
		Radius:    inShaft.shaft.Radius,
		PortLayer: 0,
		RPM:       inRPM,
		Direction: inDir,
		MaxTorque: 1000.0, // temporary wide limit for initial torque measurement
	}

	b.spec.Outputs = make([]schema.OutputPortSpec, 0, len(outs))
	for _, o := range outs {
		b.spec.Outputs = append(b.spec.Outputs, schema.OutputPortSpec{
			ShaftID:         o.shaft.shaft.ID,
			X:               o.shaft.shaft.X,
			Y:               o.shaft.shaft.Y,
			Radius:          o.shaft.shaft.Radius,
			PortLayer:       o.portLayer,
			TargetRPM:       round3(math.Abs(o.shaft.signedRPM)),
			Direction:       schema.DirectionFromSigned(o.shaft.signedRPM),
			RPMTolerancePct: o.tolPct,
			RequiredTorque:  o.torque,
		})
	}

	design := schema.Design{
		Shafts: make([]schema.Shaft, 0, len(b.shafts)),
		Gears:  append([]schema.Gear(nil), b.gears...),
	}
	for _, s := range b.shafts {
		design.Shafts = append(design.Shafts, s.shaft)
	}

	// Evaluate once to compute true required input torque (including mesh efficiency losses)
	// and verify stress safety factor.
	res := physics.Evaluate(b.spec, design)
	if !res.Feasible {
		return schema.TaskBundle{}, false
	}

	// Set realistic input torque limit with headroom above required torque.
	b.spec.Input.MaxTorque = round3(math.Max(1.0, res.RequiredInputTorque*torqueMargin))

	return schema.TaskBundle{
		Spec:            b.spec,
		ReferenceDesign: design,
	}, true
}

func round2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}

func round3(v float64) float64 {
	return math.Round(v*1000.0) / 1000.0
}
