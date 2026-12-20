package physics

import (
	"fmt"
	"math"
	"sort"

	"github.com/cinderflaer/gearbench/internal/schema"
)

const (
	portPosTol    = 1e-3 // mm tolerance for fixed port shaft coordinates
	portRadTol    = 1e-3 // mm tolerance for fixed port shaft radius
	moduleEqTol   = 1e-6 // mm tolerance for floating-point module equality
	floatZeroTol  = 1e-9
)

type shaftMeta struct {
	shaft    schema.Shaft
	minLayer int
	maxLayer int
	hasGear  bool
	gears    []schema.Gear
}

type geometryAnalysis struct {
	shaftsByID       map[string]*shaftMeta
	gearsByID        map[string]schema.Gear
	sortedShaftIDs   []string
	sortedGearIDs    []string
	meshes           []schema.MeshEdge
	diagnostics      []schema.Diagnostic
	violatingGears   map[string]bool
	violatingShafts  map[string]bool
	schemaFatal      bool
}

func intPtr(v int) *int { return &v }

func dist2D(x1, y1, x2, y2 float64) float64 {
	return math.Hypot(x1-x2, y1-y2)
}

func circleRectDistance(cx, cy, rx, ry, rw, rh float64) float64 {
	closestX := math.Max(rx, math.Min(cx, rx+rw))
	closestY := math.Max(ry, math.Min(cy, ry+rh))
	return math.Hypot(cx-closestX, cy-closestY)
}

func isAllowedModule(m float64, allowed []float64) bool {
	for _, a := range allowed {
		if math.Abs(m-a) <= moduleEqTol {
			return true
		}
	}
	return false
}

// analyzeGeometry performs deterministic schema validation, 2.5D clearance/collision checks,
// and purely geometric mesh inference.
func analyzeGeometry(spec schema.TaskSpec, design schema.Design) *geometryAnalysis {
	ga := &geometryAnalysis{
		shaftsByID:      make(map[string]*shaftMeta, len(design.Shafts)),
		gearsByID:       make(map[string]schema.Gear, len(design.Gears)),
		violatingGears:  make(map[string]bool),
		violatingShafts: make(map[string]bool),
	}

	addDiag := func(d schema.Diagnostic) {
		if !schema.IsFinite(d.Measured) {
			d.Measured = 0
		}
		if !schema.IsFinite(d.Limit) {
			d.Limit = 0
		}
		ga.diagnostics = append(ga.diagnostics, d)
	}

	// 1. Validate shafts.
	for _, s := range design.Shafts {
		if s.ID == "" {
			addDiag(schema.Diagnostic{
				Code:     "EMPTY_SHAFT_ID",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Message:  "shaft has empty id",
			})
			ga.schemaFatal = true
			continue
		}
		if _, dup := ga.shaftsByID[s.ID]; dup {
			addDiag(schema.Diagnostic{
				Code:     "DUPLICATE_SHAFT_ID",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{s.ID},
				Message:  fmt.Sprintf("duplicate shaft id %q", s.ID),
			})
			ga.schemaFatal = true
			continue
		}
		if !schema.IsFinite(s.X) || !schema.IsFinite(s.Y) || !schema.IsFinite(s.Radius) {
			addDiag(schema.Diagnostic{
				Code:     "NON_FINITE_SHAFT_VALUE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{s.ID},
				Message:  fmt.Sprintf("shaft %q has NaN/Inf coordinate or radius", s.ID),
			})
			ga.violatingShafts[s.ID] = true
			ga.schemaFatal = true
			continue
		}
		if s.Radius < spec.Constraints.MinShaftRadius-floatZeroTol || s.Radius > spec.Constraints.MaxShaftRadius+floatZeroTol {
			addDiag(schema.Diagnostic{
				Code:     "SHAFT_RADIUS_OUT_OF_RANGE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{s.ID},
				Message:  fmt.Sprintf("shaft %q radius %.3f mm outside [%.3f, %.3f] mm", s.ID, s.Radius, spec.Constraints.MinShaftRadius, spec.Constraints.MaxShaftRadius),
				Measured: s.Radius,
				Limit:    spec.Constraints.MinShaftRadius,
			})
			ga.violatingShafts[s.ID] = true
		}

		ga.shaftsByID[s.ID] = &shaftMeta{
			shaft:    s,
			minLayer: spec.Chassis.NumLayers,
			maxLayer: -1,
		}
		ga.sortedShaftIDs = append(ga.sortedShaftIDs, s.ID)
	}
	sort.Strings(ga.sortedShaftIDs)

	// 2. Validate required fixed input and output port shafts.
	checkPort := func(id string, x, y, rad float64, portLayer int, role string) {
		sm, ok := ga.shaftsByID[id]
		if !ok {
			addDiag(schema.Diagnostic{
				Code:     "MISSING_PORT_SHAFT",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{id},
				Message:  fmt.Sprintf("required %s port shaft %q missing from design", role, id),
			})
			return
		}
		if portLayer < sm.minLayer {
			sm.minLayer = portLayer
		}
		if portLayer > sm.maxLayer {
			sm.maxLayer = portLayer
		}
		posErr := dist2D(sm.shaft.X, sm.shaft.Y, x, y)
		if posErr > portPosTol {
			addDiag(schema.Diagnostic{
				Code:     "PORT_SHAFT_POSITION_MISMATCH",
				Category: schema.CatGeometry,
				Severity: schema.SeverityError,
				Entities: []string{id},
				Message:  fmt.Sprintf("%s shaft %q placed at (%.3f, %.3f), expected (%.3f, %.3f) (delta %.4f mm)", role, id, sm.shaft.X, sm.shaft.Y, x, y, posErr),
				Measured: posErr,
				Limit:    portPosTol,
			})
			ga.violatingShafts[id] = true
		}
		radErr := math.Abs(sm.shaft.Radius - rad)
		if radErr > portRadTol {
			addDiag(schema.Diagnostic{
				Code:     "PORT_SHAFT_RADIUS_MISMATCH",
				Category: schema.CatGeometry,
				Severity: schema.SeverityError,
				Entities: []string{id},
				Message:  fmt.Sprintf("%s shaft %q radius %.3f mm, expected %.3f mm", role, id, sm.shaft.Radius, rad),
				Measured: sm.shaft.Radius,
				Limit:    rad,
			})
			ga.violatingShafts[id] = true
		}
	}

	checkPort(spec.Input.ShaftID, spec.Input.X, spec.Input.Y, spec.Input.Radius, spec.Input.PortLayer, "input")
	for _, out := range spec.Outputs {
		checkPort(out.ShaftID, out.X, out.Y, out.Radius, out.PortLayer, "output")
	}

	// 3. Validate gears and attach them to shafts.
	for _, g := range design.Gears {
		if g.ID == "" {
			addDiag(schema.Diagnostic{
				Code:     "EMPTY_GEAR_ID",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Message:  "gear has empty id",
			})
			ga.schemaFatal = true
			continue
		}
		if _, dup := ga.gearsByID[g.ID]; dup {
			addDiag(schema.Diagnostic{
				Code:     "DUPLICATE_GEAR_ID",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Message:  fmt.Sprintf("duplicate gear id %q", g.ID),
			})
			ga.schemaFatal = true
			continue
		}
		if !schema.IsFinite(g.Module) || !schema.IsFinite(g.FaceWidth) {
			addDiag(schema.Diagnostic{
				Code:     "NON_FINITE_GEAR_VALUE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Message:  fmt.Sprintf("gear %q has NaN/Inf module or face width", g.ID),
			})
			ga.violatingGears[g.ID] = true
			ga.schemaFatal = true
			continue
		}
		sm, ok := ga.shaftsByID[g.ShaftID]
		if !ok {
			addDiag(schema.Diagnostic{
				Code:     "UNKNOWN_SHAFT_REF",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID, g.ShaftID},
				Message:  fmt.Sprintf("gear %q references unknown shaft %q", g.ID, g.ShaftID),
			})
			ga.violatingGears[g.ID] = true
			continue
		}
		if g.Layer < 0 || g.Layer >= spec.Chassis.NumLayers {
			addDiag(schema.Diagnostic{
				Code:     "LAYER_OUT_OF_RANGE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q layer %d outside [0, %d]", g.ID, g.Layer, spec.Chassis.NumLayers-1),
				Measured: float64(g.Layer),
				Limit:    float64(spec.Chassis.NumLayers - 1),
			})
			ga.violatingGears[g.ID] = true
			continue
		}
		if !isAllowedModule(g.Module, spec.Constraints.AllowedModules) {
			addDiag(schema.Diagnostic{
				Code:     "DISALLOWED_MODULE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q module %.3f mm not in allowed set %v", g.ID, g.Module, spec.Constraints.AllowedModules),
				Measured: g.Module,
			})
			ga.violatingGears[g.ID] = true
		}
		if g.Teeth < spec.Constraints.MinTeeth || g.Teeth > spec.Constraints.MaxTeeth {
			addDiag(schema.Diagnostic{
				Code:     "TEETH_OUT_OF_RANGE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q teeth %d outside [%d, %d]", g.ID, g.Teeth, spec.Constraints.MinTeeth, spec.Constraints.MaxTeeth),
				Measured: float64(g.Teeth),
				Limit:    float64(spec.Constraints.MinTeeth),
			})
			ga.violatingGears[g.ID] = true
		}
		maxFW := math.Min(spec.Constraints.MaxFaceWidth, spec.Chassis.LayerThickness)
		if g.FaceWidth < spec.Constraints.MinFaceWidth-floatZeroTol || g.FaceWidth > maxFW+floatZeroTol {
			addDiag(schema.Diagnostic{
				Code:     "FACE_WIDTH_OUT_OF_RANGE",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q face width %.3f mm outside [%.3f, %.3f] mm", g.ID, g.FaceWidth, spec.Constraints.MinFaceWidth, maxFW),
				Measured: g.FaceWidth,
				Limit:    maxFW,
			})
			ga.violatingGears[g.ID] = true
		}

		// Bore/hub wall check: root radius must clear shaft + min hub wall.
		minRoot := sm.shaft.Radius + spec.Constraints.MinHubWall
		if g.RootRadius() < minRoot-floatZeroTol {
			addDiag(schema.Diagnostic{
				Code:     "INSUFFICIENT_HUB_WALL",
				Category: schema.CatGeometry,
				Severity: schema.SeverityError,
				Entities: []string{g.ID, sm.shaft.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q root radius %.3f mm < shaft %q radius %.3f + min hub wall %.3f (%.3f mm)", g.ID, g.RootRadius(), sm.shaft.ID, sm.shaft.Radius, spec.Constraints.MinHubWall, minRoot),
				Measured: g.RootRadius(),
				Limit:    minRoot,
			})
			ga.violatingGears[g.ID] = true
		}

		ga.gearsByID[g.ID] = g
		ga.sortedGearIDs = append(ga.sortedGearIDs, g.ID)
		sm.gears = append(sm.gears, g)
		sm.hasGear = true
		if g.Layer < sm.minLayer {
			sm.minLayer = g.Layer
		}
		if g.Layer > sm.maxLayer {
			sm.maxLayer = g.Layer
		}
	}
	sort.Strings(ga.sortedGearIDs)

	if spec.Constraints.MaxGears > 0 && len(ga.sortedGearIDs) > spec.Constraints.MaxGears {
		addDiag(schema.Diagnostic{
			Code:     "GEAR_COUNT_EXCEEDED",
			Category: schema.CatBudget,
			Severity: schema.SeverityError,
			Message:  fmt.Sprintf("design uses %d gears, exceeding max_gears=%d", len(ga.sortedGearIDs), spec.Constraints.MaxGears),
			Measured: float64(len(ga.sortedGearIDs)),
			Limit:    float64(spec.Constraints.MaxGears),
		})
	}

	// Check orphan shafts (shafts with no gears).
	for _, sid := range ga.sortedShaftIDs {
		sm := ga.shaftsByID[sid]
		if !sm.hasGear {
			addDiag(schema.Diagnostic{
				Code:     "EMPTY_SHAFT",
				Category: schema.CatSchema,
				Severity: schema.SeverityError,
				Entities: []string{sid},
				Message:  fmt.Sprintf("shaft %q has no gears mounted on it", sid),
			})
			ga.violatingShafts[sid] = true
			if sm.maxLayer < sm.minLayer {
				sm.minLayer = 0
				sm.maxLayer = 0
			}
		}
	}

	// 4. Chassis boundary & obstacle checks for shafts (across their full axial span).
	wc := spec.Chassis.WallClearance
	mc := spec.Constraints.MinClearance

	for _, sid := range ga.sortedShaftIDs {
		sm := ga.shaftsByID[sid]
		s := sm.shaft
		if s.X-s.Radius < wc-floatZeroTol || s.X+s.Radius > spec.Chassis.Width-wc+floatZeroTol ||
			s.Y-s.Radius < wc-floatZeroTol || s.Y+s.Radius > spec.Chassis.Height-wc+floatZeroTol {
			addDiag(schema.Diagnostic{
				Code:     "SHAFT_OUT_OF_CHASSIS",
				Category: schema.CatGeometry,
				Severity: schema.SeverityError,
				Entities: []string{s.ID},
				Message:  fmt.Sprintf("shaft %q at (%.2f, %.2f) r=%.2f violates chassis bounds [%.1f, %.1f]x[%.1f, %.1f]", s.ID, s.X, s.Y, s.Radius, wc, spec.Chassis.Width-wc, wc, spec.Chassis.Height-wc),
			})
			ga.violatingShafts[s.ID] = true
		}

		for _, obs := range spec.Obstacles {
			for layer := sm.minLayer; layer <= sm.maxLayer; layer++ {
				if !obs.BlocksLayer(layer) {
					continue
				}
				d := circleRectDistance(s.X, s.Y, obs.X, obs.Y, obs.Width, obs.Height)
				req := s.Radius + mc
				if d < req-floatZeroTol {
					addDiag(schema.Diagnostic{
						Code:     "SHAFT_OBSTACLE_COLLISION",
						Category: schema.CatGeometry,
						Severity: schema.SeverityError,
						Entities: []string{s.ID, obs.ID},
						Layer:    intPtr(layer),
						Message:  fmt.Sprintf("shaft %q on layer %d collides with obstacle %q (dist %.3f mm < required %.3f mm)", s.ID, layer, obs.ID, d, req),
						Measured: d,
						Limit:    req,
					})
					ga.violatingShafts[s.ID] = true
					break
				}
			}
		}
	}

	// 5. Shaft-to-shaft collision check (for overlapping axial spans).
	for i := 0; i < len(ga.sortedShaftIDs); i++ {
		s1 := ga.shaftsByID[ga.sortedShaftIDs[i]]
		for j := i + 1; j < len(ga.sortedShaftIDs); j++ {
			s2 := ga.shaftsByID[ga.sortedShaftIDs[j]]
			if s1.maxLayer < s2.minLayer || s2.maxLayer < s1.minLayer {
				continue
			}
			d := dist2D(s1.shaft.X, s1.shaft.Y, s2.shaft.X, s2.shaft.Y)
			req := s1.shaft.Radius + s2.shaft.Radius + mc
			if d < req-floatZeroTol {
				addDiag(schema.Diagnostic{
					Code:     "SHAFT_SHAFT_COLLISION",
					Category: schema.CatGeometry,
					Severity: schema.SeverityError,
					Entities: []string{s1.shaft.ID, s2.shaft.ID},
					Message:  fmt.Sprintf("shafts %q and %q overlap axially and collide (dist %.3f mm < %.3f mm)", s1.shaft.ID, s2.shaft.ID, d, req),
					Measured: d,
					Limit:    req,
				})
				ga.violatingShafts[s1.shaft.ID] = true
				ga.violatingShafts[s2.shaft.ID] = true
			}
		}
	}

	// 6. Gear bounds, gear-obstacle, and gear-passing-shaft clearance checks.
	gearsByLayer := make(map[int][]schema.Gear)
	for _, gid := range ga.sortedGearIDs {
		g := ga.gearsByID[gid]
		sm := ga.shaftsByID[g.ShaftID]
		s := sm.shaft
		ra := g.TipRadius()
		gearsByLayer[g.Layer] = append(gearsByLayer[g.Layer], g)

		// Chassis wall clearance.
		minMargin := math.Min(
			math.Min(s.X-ra-wc, spec.Chassis.Width-wc-(s.X+ra)),
			math.Min(s.Y-ra-wc, spec.Chassis.Height-wc-(s.Y+ra)),
		)
		if minMargin < -floatZeroTol {
			addDiag(schema.Diagnostic{
				Code:     "GEAR_OUT_OF_CHASSIS",
				Category: schema.CatGeometry,
				Severity: schema.SeverityError,
				Entities: []string{g.ID},
				Layer:    intPtr(g.Layer),
				Message:  fmt.Sprintf("gear %q (tip radius %.2f mm at (%.2f, %.2f)) exceeds chassis wall clearance by %.3f mm", g.ID, ra, s.X, s.Y, -minMargin),
				Measured: minMargin,
				Limit:    0,
			})
			ga.violatingGears[g.ID] = true
		}

		// Keep-out obstacles on gear layer.
		for _, obs := range spec.Obstacles {
			if !obs.BlocksLayer(g.Layer) {
				continue
			}
			d := circleRectDistance(s.X, s.Y, obs.X, obs.Y, obs.Width, obs.Height)
			req := ra + mc
			if d < req-floatZeroTol {
				addDiag(schema.Diagnostic{
					Code:     "GEAR_OBSTACLE_COLLISION",
					Category: schema.CatGeometry,
					Severity: schema.SeverityError,
					Entities: []string{g.ID, obs.ID},
					Layer:    intPtr(g.Layer),
					Message:  fmt.Sprintf("gear %q on layer %d collides with obstacle %q (dist %.3f mm < tip+clearance %.3f mm)", g.ID, g.Layer, obs.ID, d, req),
					Measured: d,
					Limit:    req,
				})
				ga.violatingGears[g.ID] = true
			}
		}

		// Passing shaft interference: any other shaft spanning g.Layer must clear g's tip circle.
		for _, otherSID := range ga.sortedShaftIDs {
			if otherSID == g.ShaftID {
				continue
			}
			other := ga.shaftsByID[otherSID]
			if g.Layer < other.minLayer || g.Layer > other.maxLayer {
				continue
			}
			d := dist2D(s.X, s.Y, other.shaft.X, other.shaft.Y)
			req := ra + other.shaft.Radius + mc
			if d < req-floatZeroTol {
				addDiag(schema.Diagnostic{
					Code:     "GEAR_PASSING_SHAFT_COLLISION",
					Category: schema.CatGeometry,
					Severity: schema.SeverityError,
					Entities: []string{g.ID, other.shaft.ID},
					Layer:    intPtr(g.Layer),
					Message:  fmt.Sprintf("gear %q on layer %d collides with passing shaft %q (dist %.3f mm < required %.3f mm)", g.ID, g.Layer, other.shaft.ID, d, req),
					Measured: d,
					Limit:    req,
				})
				ga.violatingGears[g.ID] = true
				ga.violatingShafts[other.shaft.ID] = true
			}
		}
	}

	// 7. Pairwise gear-to-gear checks on each layer: purely geometric mesh inference & collisions.
	for layer := 0; layer < spec.Chassis.NumLayers; layer++ {
		layerGears := gearsByLayer[layer]
		for i := 0; i < len(layerGears); i++ {
			g1 := layerGears[i]
			s1 := ga.shaftsByID[g1.ShaftID].shaft
			for j := i + 1; j < len(layerGears); j++ {
				g2 := layerGears[j]
				s2 := ga.shaftsByID[g2.ShaftID].shaft

				if g1.ShaftID == g2.ShaftID {
					addDiag(schema.Diagnostic{
						Code:     "SAME_SHAFT_LAYER_COLLISION",
						Category: schema.CatGeometry,
						Severity: schema.SeverityError,
						Entities: []string{g1.ID, g2.ID, g1.ShaftID},
						Layer:    intPtr(layer),
						Message:  fmt.Sprintf("gears %q and %q both occupy layer %d on shaft %q", g1.ID, g2.ID, layer, g1.ShaftID),
					})
					ga.violatingGears[g1.ID] = true
					ga.violatingGears[g2.ID] = true
					continue
				}

				d := dist2D(s1.X, s1.Y, s2.X, s2.Y)
				sameMod := math.Abs(g1.Module-g2.Module) <= moduleEqTol
				idealC := g1.PitchRadius() + g2.PitchRadius()
				distErr := d - idealC

				if sameMod && math.Abs(distErr) <= spec.Constraints.MeshTolerance+floatZeroTol {
					ga.meshes = append(ga.meshes, schema.MeshEdge{
						GearA:          g1.ID,
						GearB:          g2.ID,
						ShaftA:         g1.ShaftID,
						ShaftB:         g2.ShaftID,
						Layer:          layer,
						Module:         g1.Module,
						CenterDistance: d,
						IdealDistance:  idealC,
						DistanceError:  distErr,
					})
					continue
				}

				minNonMesh := g1.TipRadius() + g2.TipRadius() + mc
				if d < minNonMesh-floatZeroTol {
					code := "GEAR_CLEARANCE_COLLISION"
					msg := fmt.Sprintf("non-meshing gears %q and %q on layer %d collide/violate tip clearance (dist %.3f mm < required %.3f mm)", g1.ID, g2.ID, layer, d, minNonMesh)
					if !sameMod {
						code = "MODULE_MISMATCH_COLLISION"
						msg = fmt.Sprintf("gears %q (m=%.2f) and %q (m=%.2f) on layer %d collide with incompatible modules (dist %.3f mm < %.3f mm)", g1.ID, g1.Module, g2.ID, g2.Module, layer, d, minNonMesh)
					} else if math.Abs(distErr) <= 2.5*g1.Module {
						code = "MESH_TOLERANCE_VIOLATION"
						msg = fmt.Sprintf("gears %q and %q on layer %d miss exact mesh center distance %.3f mm by %+.3f mm (actual %.3f mm, tol ±%.3f mm)", g1.ID, g2.ID, layer, idealC, distErr, d, spec.Constraints.MeshTolerance)
					}
					addDiag(schema.Diagnostic{
						Code:     code,
						Category: schema.CatGeometry,
						Severity: schema.SeverityError,
						Entities: []string{g1.ID, g2.ID},
						Layer:    intPtr(layer),
						Message:  msg,
						Measured: d,
						Limit:    idealC,
					})
					ga.violatingGears[g1.ID] = true
					ga.violatingGears[g2.ID] = true
				}
			}
		}
	}

	return ga
}
