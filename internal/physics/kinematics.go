package physics

import (
	"fmt"
	"math"

	"github.com/cinderflaer/gearbench/internal/schema"
)

type adjEdge struct {
	meshIdx int
	toShaft string
	gearFrom string
	gearTo   string
	ratio    float64 // omega_to = omega_from * ratio (negative for external spur mesh)
}

type kinematicsAnalysis struct {
	shaftResults     map[string]*schema.ShaftResult
	outputReports    []schema.OutputReport
	diagnostics      []schema.Diagnostic
	hasLock          bool
	bfsOrder         []string
	upstreamMeshIdxs map[string][]int // shaftID -> mesh indices from depth-1 parents
}

//syubil:requires nonnil(ga)
func analyzeKinematics(spec schema.TaskSpec, ga *geometryAnalysis) *kinematicsAnalysis {
	if ga == nil {
		return &kinematicsAnalysis{}
	}
	ka := &kinematicsAnalysis{
		shaftResults:     make(map[string]*schema.ShaftResult, len(ga.sortedShaftIDs)),
		upstreamMeshIdxs: make(map[string][]int),
	}

	for _, sid := range ga.sortedShaftIDs {
		sm := ga.shaftsByID[sid]
		ka.shaftResults[sid] = &schema.ShaftResult{
			ID:       sid,
			MinLayer: sm.minLayer,
			MaxLayer: sm.maxLayer,
			BFSDepth: -1,
		}
	}

	// Build deterministic adjacency list from inferred meshes.
	adj := make(map[string][]adjEdge, len(ga.sortedShaftIDs))
	for idx, m := range ga.meshes {
		gA := ga.gearsByID[m.GearA]
		gB := ga.gearsByID[m.GearB]
		teethA := float64(gA.Teeth)
		teethB := float64(gB.Teeth)
		if teethA > 0 && teethB > 0 {
			adj[m.ShaftA] = append(adj[m.ShaftA], adjEdge{
				meshIdx:  idx,
				toShaft:  m.ShaftB,
				gearFrom: gA.ID,
				gearTo:   gB.ID,
				ratio:    -teethA / teethB,
			})
			adj[m.ShaftB] = append(adj[m.ShaftB], adjEdge{
				meshIdx:  idx,
				toShaft:  m.ShaftA,
				gearFrom: gB.ID,
				gearTo:   gA.ID,
				ratio:    -teethB / teethA,
			})
		}
	}

	// BFS propagation from input shaft.
	inRes, hasInput := ka.shaftResults[spec.Input.ShaftID]
	if hasInput {
		inRPM := spec.Input.SignedRPM()
		inRes.Connected = true
		inRes.SignedRPM = inRPM
		inRes.AbsRPM = math.Abs(inRPM)
		inRes.Direction = schema.DirectionFromSigned(inRPM)
		inRes.BFSDepth = 0

		queue := []string{spec.Input.ShaftID}
		ka.bfsOrder = append(ka.bfsOrder, spec.Input.ShaftID)

		seenMesh := make([]bool, len(ga.meshes))
		for head := 0; head < len(queue); head++ {
			u := queue[head]
			uRes := ka.shaftResults[u]
			for _, e := range adj[u] {
				v := e.toShaft
				vRes := ka.shaftResults[v]
				expectedRPM := uRes.SignedRPM * e.ratio

				if !vRes.Connected {
					vRes.Connected = true
					vRes.SignedRPM = expectedRPM
					vRes.AbsRPM = math.Abs(expectedRPM)
					vRes.Direction = schema.DirectionFromSigned(expectedRPM)
					vRes.BFSDepth = uRes.BFSDepth + 1
					ka.upstreamMeshIdxs[v] = append(ka.upstreamMeshIdxs[v], e.meshIdx)
					seenMesh[e.meshIdx] = true
					queue = append(queue, v)
					ka.bfsOrder = append(ka.bfsOrder, v)
					continue
				}

				if seenMesh[e.meshIdx] {
					continue
				}
				seenMesh[e.meshIdx] = true

				// Verify kinematic consistency across closed loop or parallel mesh.
				relTol := 1e-5 * math.Max(1.0, math.Abs(vRes.SignedRPM))
				if math.Abs(vRes.SignedRPM-expectedRPM) > relTol {
					ka.hasLock = true
					ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
						Code:     "KINEMATIC_LOCK",
						Category: schema.CatKinematics,
						Severity: schema.SeverityError,
						Entities: []string{u, v, e.gearFrom, e.gearTo},
						Layer:    intPtr(ga.meshes[e.meshIdx].Layer),
						Message:  fmt.Sprintf("kinematic lock/jam between shafts %q and %q via gears %q-%q: path implies %.3f RPM, existing %.3f RPM", u, v, e.gearFrom, e.gearTo, expectedRPM, vRes.SignedRPM),
						Measured: expectedRPM,
						Limit:    vRes.SignedRPM,
					})
				} else {
					if vRes.BFSDepth == uRes.BFSDepth+1 {
						ka.upstreamMeshIdxs[v] = append(ka.upstreamMeshIdxs[v], e.meshIdx)
					}
					ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
						Code:     "REDUNDANT_KINEMATIC_LOOP",
						Category: schema.CatKinematics,
						Severity: schema.SeverityWarning,
						Entities: []string{u, v, e.gearFrom, e.gearTo},
						Layer:    intPtr(ga.meshes[e.meshIdx].Layer),
						Message:  fmt.Sprintf("closed kinematically consistent gear loop via %q-%q (statically indeterminate load sharing assumed symmetric)", e.gearFrom, e.gearTo),
					})
				}
			}
		}
	}

	// Flag disconnected shafts.
	for _, sid := range ga.sortedShaftIDs {
		sr := ka.shaftResults[sid]
		if !sr.Connected && sid != spec.Input.ShaftID {
			ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
				Code:     "DISCONNECTED_SHAFT",
				Category: schema.CatKinematics,
				Severity: schema.SeverityError,
				Entities: []string{sid},
				Message:  fmt.Sprintf("shaft %q is not mechanically connected to input shaft %q", sid, spec.Input.ShaftID),
			})
		}
	}

	// Check every required output port.
	for _, out := range spec.Outputs {
		rep := schema.OutputReport{
			ShaftID:         out.ShaftID,
			TargetRPM:       out.TargetRPM,
			TargetDirection: out.Direction,
			RequiredTorque:  out.RequiredTorque,
		}
		sr, ok := ka.shaftResults[out.ShaftID]
		if !ok || !sr.Connected {
			ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
				Code:     "OUTPUT_DISCONNECTED",
				Category: schema.CatKinematics,
				Severity: schema.SeverityError,
				Entities: []string{out.ShaftID},
				Message:  fmt.Sprintf("output shaft %q is not driven by input shaft %q", out.ShaftID, spec.Input.ShaftID),
			})
			ka.outputReports = append(ka.outputReports, rep)
			continue
		}

		rep.Connected = true
		rep.ActualRPM = sr.AbsRPM
		rep.ActualDirection = sr.Direction
		rep.DirectionMatch = (sr.Direction == out.Direction)
		if out.TargetRPM > 0 {
			rep.RPMErrorPct = math.Abs(sr.AbsRPM-out.TargetRPM) / out.TargetRPM * 100.0
		}
		rep.WithinTolerance = rep.RPMErrorPct <= out.RPMTolerancePct+1e-9
		rep.PowerWatts = out.RequiredTorque * (2.0 * math.Pi * sr.AbsRPM / 60.0)

		if !rep.DirectionMatch {
			ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
				Code:     "OUTPUT_WRONG_DIRECTION",
				Category: schema.CatKinematics,
				Severity: schema.SeverityError,
				Entities: []string{out.ShaftID},
				Message:  fmt.Sprintf("output shaft %q rotates %s, expected %s", out.ShaftID, rep.ActualDirection, out.Direction),
			})
		}
		if !rep.WithinTolerance {
			ka.diagnostics = append(ka.diagnostics, schema.Diagnostic{
				Code:     "OUTPUT_RPM_OUT_OF_TOLERANCE",
				Category: schema.CatKinematics,
				Severity: schema.SeverityError,
				Entities: []string{out.ShaftID},
				Message:  fmt.Sprintf("output shaft %q runs at %.3f RPM, target %.3f RPM (error %.3f%% > tol %.3f%%)", out.ShaftID, rep.ActualRPM, out.TargetRPM, rep.RPMErrorPct, out.RPMTolerancePct),
				Measured: rep.RPMErrorPct,
				Limit:    out.RPMTolerancePct,
			})
		}
		ka.outputReports = append(ka.outputReports, rep)
	}

	return ka
}
