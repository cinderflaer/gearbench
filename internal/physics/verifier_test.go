package physics_test

import (
	"math"
	"testing"

	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/schema"
)

func baseSpec() schema.TaskSpec {
	return schema.TaskSpec{
		ID:       "test-spec",
		Version:  "1.0",
		Tier:     schema.TierSingleStage,
		TierName: schema.TierSingleStage.Name(),
		Chassis: schema.ChassisSpec{
			Width:          200,
			Height:         120,
			NumLayers:      3,
			LayerThickness: 12,
			WallClearance:  5,
		},
		Input: schema.InputPortSpec{
			ShaftID:   "in",
			X:         40,
			Y:         60,
			Radius:    5,
			PortLayer: 0,
			RPM:       1200,
			Direction: schema.DirCW,
			MaxTorque: 10.0,
		},
		Outputs: []schema.OutputPortSpec{
			{
				ShaftID:         "out",
				X:               100, // C = 2.0*(20+40)/2 = 60.0 mm
				Y:               60,
				Radius:          5,
				PortLayer:       0,
				TargetRPM:       600,
				Direction:       schema.DirCCW,
				RPMTolerancePct: 1.0,
				RequiredTorque:  4.0,
			},
		},
		Material:    schema.DefaultSteel(),
		Constraints: schema.DefaultConstraints(),
		Baseline: schema.ReferenceBaseline{
			TotalMassGrams: 500,
		},
	}
}

func hasDiagCode(res schema.EvalResult, code string) bool {
	for _, d := range res.Diagnostics {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestEvaluateValidSingleMeshAndLewisPhysics(t *testing.T) {
	spec := baseSpec()
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g_out", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
		},
	}

	res := physics.Evaluate(spec, design)
	if !res.Feasible {
		t.Fatalf("expected feasible design, got errors: %+v", res.Diagnostics)
	}
	if len(res.Meshes) != 1 {
		t.Fatalf("expected 1 mesh, got %d", len(res.Meshes))
	}
	if res.Score.TotalScore < 85.0 {
		t.Fatalf("expected feasible score >= 85, got %.2f", res.Score.TotalScore)
	}

	// Verify exact textbook physics:
	// P_out = 4.0 * (2*pi*600/60) = 251.3274 W
	// P_in  = P_out / 0.98 = 256.4565 W
	// T_in  = P_in / (2*pi*1200/60) = 2.040816 N*m
	// r_p1  = 2.0 * 20 / 2 = 20 mm => Ft = 2040.816 / 20 = 102.0408 N
	// v     = pi * 40 * 1200 / 60000 = 2.513274 m/s => Kv = (6.1 + v)/6.1 = 1.412012
	// Y(20) = 0.322 => sigma_1 = Kv * Ft / (10 * 2.0 * 0.322) = 22.373 MPa
	wantTin := (4.0 * 600.0 / 1200.0) / 0.98
	if math.Abs(res.RequiredInputTorque-wantTin) > 1e-4 {
		t.Errorf("RequiredInputTorque = %.6f, want %.6f", res.RequiredInputTorque, wantTin)
	}
	wantFt := (wantTin * 1000.0) / 20.0
	if math.Abs(res.Meshes[0].TangentialN-wantFt) > 1e-3 {
		t.Errorf("TangentialN = %.4f, want %.4f", res.Meshes[0].TangentialN, wantFt)
	}
	wantV := math.Pi * 40.0 * 1200.0 / 60000.0
	wantKv := (6.1 + wantV) / 6.1
	wantSigmaIn := wantKv * wantFt / (10.0 * 2.0 * physics.LewisFormFactor(20))
	var gotSigmaIn float64
	for _, gs := range res.GearStresses {
		if gs.GearID == "g_in" {
			gotSigmaIn = gs.MaxStressMPa
		}
	}
	if math.Abs(gotSigmaIn-wantSigmaIn) > 1e-3 {
		t.Errorf("g_in stress = %.4f MPa, want %.4f MPa", gotSigmaIn, wantSigmaIn)
	}
}

func TestEvaluateMeshToleranceViolation(t *testing.T) {
	spec := baseSpec()
	spec.Outputs[0].X = 100.3 // 0.3 mm off ideal 60.0 mm (> 0.05 mm tol)
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100.3, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g_out", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible {
		t.Fatal("expected infeasible design due to mesh tolerance violation")
	}
	if !hasDiagCode(res, "MESH_TOLERANCE_VIOLATION") {
		t.Fatalf("expected MESH_TOLERANCE_VIOLATION, got %+v", res.Diagnostics)
	}
}

func TestEvaluateKinematicLockOddTriangle(t *testing.T) {
	// Equilateral triangle of three identical 20-tooth m=2.0 gears (C = 40mm): physically jammed!
	spec := baseSpec()
	spec.Outputs[0].X = 80
	spec.Outputs[0].Y = 60
	spec.Outputs[0].TargetRPM = 1200
	spec.Outputs[0].Direction = schema.DirCCW

	h := 40.0 * math.Sqrt(3) / 2.0
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 80, Y: 60, Radius: 5},
			{ID: "idler", X: 60, Y: 60 + h, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g1", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g2", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g3", ShaftID: "idler", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible || !res.HasKinematicLock {
		t.Fatalf("expected kinematic lock on odd 3-gear triangle, got feasible=%v lock=%v", res.Feasible, res.HasKinematicLock)
	}
	if !hasDiagCode(res, "KINEMATIC_LOCK") {
		t.Fatalf("expected KINEMATIC_LOCK diagnostic, got %+v", res.Diagnostics)
	}
}

func TestEvaluateParallelLayerRatioLock(t *testing.T) {
	// Same two shafts meshed on layer 0 with 20:40 and layer 1 with 30:30 (same center dist 60mm, incompatible ratio!).
	spec := baseSpec()
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in0", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g_out0", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
			{ID: "g_in1", ShaftID: "in", Layer: 1, Module: 2.0, Teeth: 30, FaceWidth: 10},
			{ID: "g_out1", ShaftID: "out", Layer: 1, Module: 2.0, Teeth: 30, FaceWidth: 10},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible || !res.HasKinematicLock {
		t.Fatalf("expected kinematic lock on mismatched dual-layer compound pair, got feasible=%v lock=%v", res.Feasible, res.HasKinematicLock)
	}
}

func TestEvaluatePassingShaftCollision(t *testing.T) {
	// Input shaft spans layers 0..2; an intermediate gear on layer 1 crashes into the bare input shaft cylinder!
	spec := baseSpec()
	spec.Outputs[0].X = 130
	spec.Outputs[0].Y = 60
	spec.Outputs[0].PortLayer = 2
	spec.Outputs[0].TargetRPM = 600
	spec.Outputs[0].Direction = schema.DirCW

	// in at (40,60) has gear on layer 0 (m=2, z=20, rp=20) AND port_layer=0, plus gear on layer 2?
	// Make shaft "s_pass" have gears on layer 0 and layer 2 (so it passes through layer 1),
	// and put a giant gear on layer 1 whose tip hits s_pass!
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "mid", X: 80, Y: 60, Radius: 5},
			{ID: "out", X: 130, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			// Layer 0: in(20) meshes with mid(20) at C=40 (x:40->80)
			{ID: "g0a", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g0b", ShaftID: "mid", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			// Layer 2: mid(20) meshes with out(30) at C=50 (x:80->130) -> mid spans layers 0..2!
			{ID: "g2a", ShaftID: "mid", Layer: 2, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g2b", ShaftID: "out", Layer: 2, Module: 2.0, Teeth: 30, FaceWidth: 10},
			// Layer 1: giant gear on "in" with z=40, m=2 -> tip radius = 42 mm, hits "mid" shaft (40mm away, r=5)!
			{ID: "g1_crash", ShaftID: "in", Layer: 1, Module: 2.0, Teeth: 40, FaceWidth: 10},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible {
		t.Fatal("expected infeasible design due to passing shaft collision")
	}
	if !hasDiagCode(res, "GEAR_PASSING_SHAFT_COLLISION") {
		t.Fatalf("expected GEAR_PASSING_SHAFT_COLLISION, got %+v", res.Diagnostics)
	}
}

func TestEvaluateLewisStressFailure(t *testing.T) {
	spec := baseSpec()
	spec.Input.MaxTorque = 100.0
	spec.Outputs[0].RequiredTorque = 80.0 // Huge torque on thin m=1.0? Use m=2.0 thin face width=4mm => high stress!
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 4.0},
			{ID: "g_out", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 4.0},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible {
		t.Fatal("expected Lewis bending stress failure")
	}
	if !hasDiagCode(res, "LEWIS_STRESS_FAILURE") {
		t.Fatalf("expected LEWIS_STRESS_FAILURE, got %+v", res.Diagnostics)
	}
}

func TestEvaluateHertzianContactStressFailure(t *testing.T) {
	spec := baseSpec()
	spec.Input.MaxTorque = 50.0
	spec.Outputs[0].RequiredTorque = 16.0
	spec.Constraints.MinContactSafetyFactor = 4.0

	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10.0},
			{ID: "g_out", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10.0},
		},
	}

	res := physics.Evaluate(spec, design)
	if len(res.Meshes) != 1 || res.Meshes[0].ContactStressMPa <= 0 || res.Meshes[0].ContactSafetyFactor <= 0 {
		t.Fatalf("expected positive contact stress & SF, got meshes=%+v", res.Meshes)
	}
	if res.Feasible {
		t.Fatalf("expected CONTACT_STRESS_FAILURE with MinContactSafetyFactor=3.0, got contact_sf=%.3f", res.MinContactSafetyFactor)
	}
	if !hasDiagCode(res, "CONTACT_STRESS_FAILURE") {
		t.Fatalf("expected CONTACT_STRESS_FAILURE, got %+v", res.Diagnostics)
	}

	// Verify exact textbook Hertzian contact equation:
	// sigma_H = Cp * sqrt((Kv * Ft / (bEff * dpMin)) * ((u + 1) / u))
	m := res.Meshes[0]
	wantSigmaH := 191.0 * math.Sqrt((m.DynamicFactor*m.TangentialN/(10.0*40.0))*((2.0+1.0)/2.0))
	if math.Abs(m.ContactStressMPa-wantSigmaH) > 1e-3 {
		t.Errorf("ContactStressMPa = %.4f, want %.4f", m.ContactStressMPa, wantSigmaH)
	}

	// Disabling opt-in constraint (0) keeps design feasible when Lewis bending passes.
	spec.Constraints.MinContactSafetyFactor = 0
	resOff := physics.Evaluate(spec, design)
	if !resOff.Feasible || hasDiagCode(resOff, "CONTACT_STRESS_FAILURE") {
		t.Fatalf("expected feasible design when contact constraint is inactive, got %+v", resOff.Diagnostics)
	}
}

func TestEvaluateBearingLoadAndVectorCancellation(t *testing.T) {
	// Symmetric 2-output splitter: input shaft at (120, 60) drives out_r at (180, 60) and out_l at (60, 60)
	// with identical gears and identical output torque => 2D forces on "in" cancel to 0 N!
	spec := baseSpec()
	spec.Chassis.Width = 260
	spec.Input.X = 120
	spec.Input.Y = 60
	spec.Input.MaxTorque = 20.0
	spec.Outputs = []schema.OutputPortSpec{
		{
			ShaftID: "out_r", X: 180, Y: 60, Radius: 5, PortLayer: 0,
			TargetRPM: 600, Direction: schema.DirCCW, RPMTolerancePct: 1.0, RequiredTorque: 4.0,
		},
		{
			ShaftID: "out_l", X: 60, Y: 60, Radius: 5, PortLayer: 0,
			TargetRPM: 600, Direction: schema.DirCCW, RPMTolerancePct: 1.0, RequiredTorque: 4.0,
		},
	}

	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 120, Y: 60, Radius: 5},
			{ID: "out_r", X: 180, Y: 60, Radius: 5},
			{ID: "out_l", X: 60, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g_r", ShaftID: "out_r", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
			{ID: "g_l", ShaftID: "out_l", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
		},
	}

	res := physics.Evaluate(spec, design)
	if !res.Feasible {
		t.Fatalf("expected feasible symmetric splitter, got %+v", res.Diagnostics)
	}

	var inBear, outRBear, outLBear float64
	for _, sr := range res.Shafts {
		switch sr.ID {
		case "in":
			inBear = sr.BearingLoadN
		case "out_r":
			outRBear = sr.BearingLoadN
		case "out_l":
			outLBear = sr.BearingLoadN
		}
	}
	if inBear > 1e-6 {
		t.Errorf("expected exact 2D vector cancellation on input shaft, got BearingLoadN = %.6f N", inBear)
	}
	if outRBear <= 50.0 || math.Abs(outRBear-outLBear) > 1e-6 {
		t.Errorf("expected equal positive bearing loads on out_r/out_l, got %.4f and %.4f", outRBear, outLBear)
	}

	// Enforce a tight bearing load limit below outRBear -> must emit BEARING_LOAD_EXCEEDED.
	spec.Constraints.MaxBearingLoadN = outRBear * 0.5
	resFail := physics.Evaluate(spec, design)
	if resFail.Feasible {
		t.Fatalf("expected BEARING_LOAD_EXCEEDED when limit=%.2f < load=%.2f", spec.Constraints.MaxBearingLoadN, outRBear)
	}
	if !hasDiagCode(resFail, "BEARING_LOAD_EXCEEDED") {
		t.Fatalf("expected BEARING_LOAD_EXCEEDED, got %+v", resFail.Diagnostics)
	}
}

func TestEvaluateObstacleAndNaNRejection(t *testing.T) {
	spec := baseSpec()
	spec.Obstacles = []schema.Obstacle{
		{ID: "obs1", X: 65, Y: 50, Width: 10, Height: 20},
	}
	design := schema.Design{
		Shafts: []schema.Shaft{
			{ID: "in", X: 40, Y: 60, Radius: 5},
			{ID: "out", X: 100, Y: 60, Radius: 5},
		},
		Gears: []schema.Gear{
			{ID: "g_in", ShaftID: "in", Layer: 0, Module: 2.0, Teeth: 20, FaceWidth: 10},
			{ID: "g_out", ShaftID: "out", Layer: 0, Module: 2.0, Teeth: 40, FaceWidth: 10},
		},
	}
	res := physics.Evaluate(spec, design)
	if res.Feasible || !hasDiagCode(res, "GEAR_OBSTACLE_COLLISION") {
		t.Fatalf("expected GEAR_OBSTACLE_COLLISION, got feasible=%v diags=%+v", res.Feasible, res.Diagnostics)
	}

	// NaN input must never panic and must be rejected cleanly.
	design.Shafts[0].X = math.NaN()
	resNaN := physics.Evaluate(spec, design)
	if resNaN.Feasible || !hasDiagCode(resNaN, "NON_FINITE_SHAFT_VALUE") {
		t.Fatalf("expected NON_FINITE_SHAFT_VALUE, got %+v", resNaN.Diagnostics)
	}
}

func FuzzEvaluateNeverPanics(f *testing.F) {
	f.Add(40.0, 60.0, 100.0, 60.0, 20, 40, 2.0, 10.0)
	f.Add(0.0, 0.0, -5.0, 999.0, 0, -3, 0.0, -1.0)
	f.Fuzz(func(t *testing.T, x1, y1, x2, y2 float64, z1, z2 int, mod, fw float64) {
		spec := baseSpec()
		design := schema.Design{
			Shafts: []schema.Shaft{
				{ID: "in", X: x1, Y: y1, Radius: 5},
				{ID: "out", X: x2, Y: y2, Radius: 5},
			},
			Gears: []schema.Gear{
				{ID: "g1", ShaftID: "in", Layer: 0, Module: mod, Teeth: z1, FaceWidth: fw},
				{ID: "g2", ShaftID: "out", Layer: 0, Module: mod, Teeth: z2, FaceWidth: fw},
			},
		}
		res := physics.Evaluate(spec, design)
		if math.IsNaN(res.Score.TotalScore) || res.Score.TotalScore < 0 || res.Score.TotalScore > 100.01 {
			t.Fatalf("invalid score %.4f", res.Score.TotalScore)
		}
	})
}
