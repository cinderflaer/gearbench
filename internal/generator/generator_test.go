package generator_test

import (
	"testing"

	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/schema"
)

func TestGenerateAllTiersDeterministicAndFeasible(t *testing.T) {
	const seedsPerTier = 15
	for tier := schema.TierSingleStage; tier <= schema.TierTightIndustrial; tier++ {
		for s := int64(1); s <= seedsPerTier; s++ {
			b1, err := generator.Generate(tier, s)
			if err != nil {
				t.Fatalf("Generate(tier=%d, seed=%d) failed: %v", tier, s, err)
			}
			res := physics.Evaluate(b1.Spec, b1.ReferenceDesign)
			if !res.Feasible || res.ErrorCount > 0 || res.WarningCount > 0 {
				t.Fatalf("tier=%d seed=%d reference design failed evaluation: feasible=%v errs=%d warns=%d diags=%+v",
					tier, s, res.Feasible, res.ErrorCount, res.WarningCount, res.Diagnostics)
			}
			if res.Score.TotalScore < 95.0 {
				t.Fatalf("tier=%d seed=%d reference score %.2f unexpectedly low", tier, s, res.Score.TotalScore)
			}
			if b1.Spec.Constraints.MaxFaceWidth > b1.Spec.Chassis.LayerThickness {
				t.Fatalf("tier=%d seed=%d max_face_width_mm (%.2f) exceeds layer_thickness_mm (%.2f)",
					tier, s, b1.Spec.Constraints.MaxFaceWidth, b1.Spec.Chassis.LayerThickness)
			}

			// Verify strict determinism on same (tier, seed).
			b2, err := generator.Generate(tier, s)
			if err != nil {
				t.Fatalf("second Generate(tier=%d, seed=%d) failed: %v", tier, s, err)
			}
			if b1.Spec.ID != b2.Spec.ID || len(b1.ReferenceDesign.Gears) != len(b2.ReferenceDesign.Gears) ||
				b1.Spec.Baseline.TotalMassGrams != b2.Spec.Baseline.TotalMassGrams {
				t.Fatalf("non-deterministic generation for tier=%d seed=%d", tier, s)
			}

			// Tier-specific structural assertions.
			switch tier {
			case schema.TierObstacleRouting:
				if len(b1.Spec.Obstacles) < 1 {
					t.Fatalf("tier 2 seed=%d expected >=1 obstacle, got 0", s)
				}
			case schema.TierBranchedOutputs:
				if len(b1.Spec.Outputs) < 2 {
					t.Fatalf("tier 4 seed=%d expected >=2 outputs, got %d", s, len(b1.Spec.Outputs))
				}
			case schema.TierTightIndustrial:
				if len(b1.Spec.Outputs) < 2 || len(b1.Spec.Obstacles) < 2 || b1.Spec.Constraints.MaxMassGrams <= 0 {
					t.Fatalf("tier 5 seed=%d missing tight industrial properties", s)
				}
			}
		}
	}
}

func TestGenerateHardTiersDeterministicAndFeasible(t *testing.T) {
	const seedsPerTier = 12
	for tier := schema.TierLabyrinthCorridor; tier <= schema.TierFrontierIndustrial; tier++ {
		for s := int64(1); s <= seedsPerTier; s++ {
			b1, err := generator.Generate(tier, s)
			if err != nil {
				t.Fatalf("Generate(tier=%d, seed=%d) failed: %v", tier, s, err)
			}
			res := physics.Evaluate(b1.Spec, b1.ReferenceDesign)
			if !res.Feasible || res.ErrorCount > 0 || res.WarningCount > 0 {
				t.Fatalf("tier=%d seed=%d reference design failed evaluation: feasible=%v errs=%d warns=%d diags=%+v",
					tier, s, res.Feasible, res.ErrorCount, res.WarningCount, res.Diagnostics)
			}
			if res.Score.TotalScore < 95.0 {
				t.Fatalf("tier=%d seed=%d reference score %.2f unexpectedly low", tier, s, res.Score.TotalScore)
			}
			if b1.Spec.Constraints.MaxFaceWidth > b1.Spec.Chassis.LayerThickness {
				t.Fatalf("tier=%d seed=%d max_face_width_mm (%.2f) exceeds layer_thickness_mm (%.2f)",
					tier, s, b1.Spec.Constraints.MaxFaceWidth, b1.Spec.Chassis.LayerThickness)
			}
			if b1.Spec.Constraints.MinContactSafetyFactor <= 0 {
				t.Fatalf("tier=%d seed=%d expected active MinContactSafetyFactor", tier, s)
			}
			if b1.Spec.Constraints.MaxFaceWidth > b1.Spec.Chassis.LayerThickness {
				t.Fatalf("tier=%d seed=%d max_face_width_mm (%.2f) exceeds layer_thickness_mm (%.2f)",
					tier, s, b1.Spec.Constraints.MaxFaceWidth, b1.Spec.Chassis.LayerThickness)
			}

			// Verify strict determinism on same (tier, seed).
			b2, err := generator.Generate(tier, s)
			if err != nil {
				t.Fatalf("second Generate(tier=%d, seed=%d) failed: %v", tier, s, err)
			}
			if b1.Spec.ID != b2.Spec.ID || len(b1.ReferenceDesign.Gears) != len(b2.ReferenceDesign.Gears) ||
				len(b1.Spec.Obstacles) != len(b2.Spec.Obstacles) ||
				b1.Spec.Baseline.TotalMassGrams != b2.Spec.Baseline.TotalMassGrams {
				t.Fatalf("non-deterministic generation for tier=%d seed=%d", tier, s)
			}

			switch tier {
			case schema.TierLabyrinthCorridor:
				if len(b1.Spec.Obstacles) < 10 || len(b1.ReferenceDesign.Shafts) < 6 {
					t.Fatalf("tier 6 seed=%d expected >=10 obstacles & >=6 shafts, got obs=%d shafts=%d",
						s, len(b1.Spec.Obstacles), len(b1.ReferenceDesign.Shafts))
				}
			case schema.TierForceBalanced:
				if len(b1.Spec.Outputs) != 3 || len(b1.Spec.Obstacles) < 8 || b1.Spec.Constraints.MaxBearingLoadN <= 0 {
					t.Fatalf("tier 7 seed=%d expected 3 outputs, >=8 obstacles, active bearing limit", s)
				}
			case schema.TierFrontierIndustrial:
				if len(b1.Spec.Outputs) != 4 || len(b1.Spec.Obstacles) < 12 || b1.Spec.Constraints.MaxBearingLoadN <= 0 {
					t.Fatalf("tier 8 seed=%d expected 4 outputs, >=12 obstacles, active bearing limit", s)
				}
			}
		}
	}

	suite, err := generator.GenerateHardSuite(2026, 2)
	if err != nil {
		t.Fatalf("GenerateHardSuite failed: %v", err)
	}
	if len(suite) != 6 {
		t.Fatalf("expected 6 tasks from GenerateHardSuite(2026, 2), got %d", len(suite))
	}
}
