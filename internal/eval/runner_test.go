package eval_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cinderflaer/gearbench/internal/eval"
	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/schema"
)

func TestExtractDesignJSONFencedAndBare(t *testing.T) {
	fenced := "Here is my gearbox:\n```json\n{\"shafts\":[{\"id\":\"in\",\"x_mm\":40,\"y_mm\":60,\"radius_mm\":5}],\"gears\":[]}\n```\nDone."
	d, err := eval.ExtractDesignJSON(fenced)
	if err != nil {
		t.Fatalf("ExtractDesignJSON failed: %v", err)
	}
	if len(d.Shafts) != 1 || d.Shafts[0].ID != "in" {
		t.Fatalf("unexpected parsed design: %+v", d)
	}
}

func TestRunTaskIterativeRepairLoopWithMockServer(t *testing.T) {
	bundle, err := generator.Generate(schema.TierSingleStage, 42)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	// Turn 1 returns a broken design (wrong coordinate); Turn 2 returns the valid reference design after reading diagnostics!
	broken := bundle.ReferenceDesign
	broken.Shafts = append([]schema.Shaft(nil), bundle.ReferenceDesign.Shafts...)
	broken.Shafts[len(broken.Shafts)-1].X += 5.0 // break mesh & port alignment

	brokenBytes, err := json.Marshal(broken)
	if err != nil {
		t.Fatalf("marshal broken: %v", err)
	}
	validBytes, err := json.Marshal(bundle.ReferenceDesign)
	if err != nil {
		t.Fatalf("marshal valid: %v", err)
	}

	turn := 0
	var sawFeedback bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []eval.Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		turn++
		content := string(brokenBytes)
		if turn >= 2 {
			last := req.Messages[len(req.Messages)-1].Content
			if strings.Contains(last, "Diagnostics to fix:") {
				sawFeedback = true
			}
			content = "```json\n" + string(validBytes) + "\n```"
		}
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": content}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := &eval.OpenAIClient{
		BaseURL:    srv.URL,
		Model:      "mock-engineer",
		HTTPClient: srv.Client(),
	}

	sum, err := eval.RunTask(context.Background(), client, bundle.Spec, 3)
	if err != nil {
		t.Fatalf("RunTask failed: %v", err)
	}
	if sum.PassAt1 {
		t.Fatal("expected PassAt1=false on broken turn 1")
	}
	if !sum.Feasible || sum.TurnsUsed != 2 {
		t.Fatalf("expected feasible repair on turn 2, got feasible=%v turns=%d", sum.Feasible, sum.TurnsUsed)
	}
	if !sawFeedback {
		t.Fatal("expected structured diagnostic feedback to be sent on turn 2")
	}

	rep := eval.Aggregate("mock-engineer", 3, []eval.TaskEvalSummary{sum})
	if rep.FeasibleRate != 1.0 || rep.PassAt1Rate != 0.0 {
		t.Fatalf("unexpected aggregate report: %+v", rep)
	}
}
