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
