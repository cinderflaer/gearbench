package render_test

import (
	"strings"
	"testing"

	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/render"
	"github.com/cinderflaer/gearbench/internal/schema"
)

func TestRenderSVGContainsExpectedElements(t *testing.T) {
	bundle, err := generator.Generate(schema.TierTightIndustrial, 7)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	res := physics.Evaluate(bundle.Spec, bundle.ReferenceDesign)
	svg := render.RenderSVG(bundle.Spec, bundle.ReferenceDesign, res)

	for _, want := range []string{"<svg", "GEARBENCH", "FEASIBLE", bundle.Spec.ID, "</svg>"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("rendered SVG missing %q", want)
		}
	}
}
