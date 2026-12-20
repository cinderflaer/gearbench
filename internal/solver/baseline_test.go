package solver_test

import (
	"testing"

	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/solver"
)

func TestBaselinesCalibrationGradient(t *testing.T) {
	bundles, err := generator.GenerateSuite(2026, 4)
	if err != nil {
		t.Fatalf("GenerateSuite failed: %v", err)
	}

	naive := solver.NaiveInlineSolver{}
	direct := solver.DirectPairSearchSolver{}

	var naivePass, directPass, refPass int
	for _, b := range bundles {
		if physics.Evaluate(b.Spec, naive.Solve(b.Spec)).Feasible {
			naivePass++
		}
		if physics.Evaluate(b.Spec, direct.Solve(b.Spec)).Feasible {
			directPass++
		}
		if physics.Evaluate(b.Spec, b.ReferenceDesign).Feasible {
			refPass++
		}
	}

	if refPass != len(bundles) {
		t.Fatalf("reference oracle passed %d/%d, expected 100%%", refPass, len(bundles))
	}
	// Calibration sanity: direct search should beat naive, and neither simple baseline should solve Tiers 3-5 completely.
	if directPass < naivePass {
		t.Fatalf("expected direct solver (%d) >= naive solver (%d)", directPass, naivePass)
	}
	if directPass == len(bundles) {
		t.Fatalf("direct single-layer baseline solved 100%% of all 5 tiers — benchmark too easy!")
	}
}
