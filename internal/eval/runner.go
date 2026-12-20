package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/schema"
)

const maxHTTPResponseBytes = 8 * 1024 * 1024 // 8 MiB bound

// Message represents a chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatClient abstracts an LLM chat backend (OpenAI-compatible, Gemini, or mock).
type ChatClient interface {
	ModelName() string
	Complete(ctx context.Context, messages []Message) (string, error)
}

// OpenAIClient talks to any OpenAI-compatible /v1/chat/completions endpoint.
type OpenAIClient struct {
	BaseURL     string
	APIKey      string
	Model       string
	Temperature float64
	HTTPClient  *http.Client
}

func (c *OpenAIClient) ModelName() string { return c.Model }

func (c *OpenAIClient) Complete(ctx context.Context, messages []Message) (string, error) {
	if c == nil {
		return "", fmt.Errorf("nil OpenAIClient")
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 90 * time.Second}
	}

	endpoint := strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
	reqBody := struct {
		Model       string    `json:"model"`
		Messages    []Message `json:"messages"`
		Temperature float64   `json:"temperature"`
	}{
		Model:       c.Model,
		Messages:    messages,
		Temperature: c.Temperature,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("build http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http chat completion: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPResponseBytes))
	if err != nil {
		return "", fmt.Errorf("read chat response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("chat endpoint returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode chat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("chat response contained zero choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

// TurnRecord captures one attempt in a single-shot or iterative repair evaluation.
type TurnRecord struct {
	Turn       int               `json:"turn"`
	ParseError string            `json:"parse_error,omitempty"`
	Design     *schema.Design    `json:"design,omitempty"`
	Result     schema.EvalResult `json:"result"`
}

// TaskEvalSummary summarizes an evaluation run on a single TaskSpec.
type TaskEvalSummary struct {
	TaskID        string       `json:"task_id"`
	Tier          schema.Tier  `json:"tier"`
	TierName      string       `json:"tier_name"`
	PassAt1       bool         `json:"pass_at_1"`
	Feasible      bool         `json:"feasible"`
	TurnsUsed     int          `json:"turns_used"`
	BestScore     float64      `json:"best_score"`
	FinalScore    float64      `json:"final_score"`
	BestDesign    schema.Design `json:"best_design"`
	BestResult    schema.EvalResult `json:"best_result"`
	Turns         []TurnRecord `json:"turns"`
}

// TierAggregate aggregates benchmark metrics per difficulty tier.
type TierAggregate struct {
	Tier         schema.Tier `json:"tier"`
	TierName     string      `json:"tier_name"`
	Count        int         `json:"count"`
	PassAt1Rate  float64     `json:"pass_at_1_rate"`
	FeasibleRate float64     `json:"feasible_rate"`
	MeanScore    float64     `json:"mean_score"`
}

// SuiteReport is the complete benchmark evaluation report across a task suite.
type SuiteReport struct {
	Model          string            `json:"model"`
	MaxTurns       int               `json:"max_turns"`
	TotalTasks     int               `json:"total_tasks"`
	PassAt1Count   int               `json:"pass_at_1_count"`
	PassAt1Rate    float64           `json:"pass_at_1_rate"`
	FeasibleCount  int               `json:"feasible_count"`
	FeasibleRate   float64           `json:"feasible_rate"`
	MeanBestScore  float64           `json:"mean_best_score"`
	MeanTurns      float64           `json:"mean_turns"`
	FailureCounts  map[string]int    `json:"failure_counts"`
	PerTier        []TierAggregate   `json:"per_tier"`
	Tasks          []TaskEvalSummary `json:"tasks"`
}

// RunTask executes single-shot (maxTurns=1) or multi-turn diagnostic-repair evaluation on one task.
func RunTask(ctx context.Context, client ChatClient, spec schema.TaskSpec, maxTurns int) (TaskEvalSummary, error) {
	if maxTurns < 1 {
		maxTurns = 1
	}
	taskPrompt, err := BuildTaskPrompt(spec)
	if err != nil {
		return TaskEvalSummary{}, err
	}

	messages := []Message{
		{Role: "system", Content: SystemPrompt()},
		{Role: "user", Content: taskPrompt},
	}

	summary := TaskEvalSummary{
		TaskID:   spec.ID,
		Tier:     spec.Tier,
		TierName: spec.TierName,
	}
	hasValidEval := false

	for turn := 1; turn <= maxTurns; turn++ {
		reply, err := client.Complete(ctx, messages)
		if err != nil {
			return summary, fmt.Errorf("turn %d completion: %w", turn, err)
		}
		messages = append(messages, Message{Role: "assistant", Content: reply})
		summary.TurnsUsed = turn

		design, parseErr := ExtractDesignJSON(reply)
		if parseErr != nil {
			rec := TurnRecord{
				Turn:       turn,
				ParseError: parseErr.Error(),
				Result: schema.EvalResult{
					TaskID:     spec.ID,
					Feasible:   false,
					ErrorCount: 1,
					Diagnostics: []schema.Diagnostic{{
						Code:     "JSON_PARSE_ERROR",
						Category: schema.CatSchema,
						Severity: schema.SeverityError,
						Message:  parseErr.Error(),
					}},
					FailureCategoryCount: map[string]int{string(schema.CatSchema): 1},
				},
			}
			summary.Turns = append(summary.Turns, rec)
			if !hasValidEval {
				summary.BestResult = rec.Result
			}
			if turn < maxTurns {
				messages = append(messages, Message{
					Role:    "user",
					Content: fmt.Sprintf("Failed to parse JSON design: %s. Return ONLY a single valid JSON object with \"shafts\" and \"gears\" arrays.", parseErr.Error()),
				})
			}
			continue
		}

		res := physics.Evaluate(spec, design)
		dCopy := design
		summary.Turns = append(summary.Turns, TurnRecord{
			Turn:   turn,
			Design: &dCopy,
			Result: res,
		})
		summary.FinalScore = res.Score.TotalScore

		if !hasValidEval || res.Score.TotalScore > summary.BestScore || (res.Feasible && !summary.Feasible) {
			hasValidEval = true
			summary.BestScore = res.Score.TotalScore
			summary.BestDesign = design
			summary.BestResult = res
		}
		if turn == 1 && res.Feasible {
			summary.PassAt1 = true
		}
		if res.Feasible {
			summary.Feasible = true
			break
		}

		if turn < maxTurns {
			messages = append(messages, Message{
				Role:    "user",
				Content: BuildFeedbackPrompt(turn, res),
			})
		}
	}

	return summary, nil
}

// Aggregate builds a SuiteReport from per-task evaluation summaries.
func Aggregate(model string, maxTurns int, tasks []TaskEvalSummary) SuiteReport {
	rep := SuiteReport{
		Model:         model,
		MaxTurns:      maxTurns,
		TotalTasks:    len(tasks),
		FailureCounts: make(map[string]int),
		Tasks:         tasks,
	}

	tierStats := make(map[schema.Tier]*TierAggregate)
	var sumScore float64
	var sumTurns int

	for _, t := range tasks {
		sumScore += t.BestScore
		sumTurns += t.TurnsUsed
		if t.PassAt1 {
			rep.PassAt1Count++
		}
		if t.Feasible {
			rep.FeasibleCount++
		} else {
			for cat, cnt := range t.BestResult.FailureCategoryCount {
				rep.FailureCounts[cat] += cnt
			}
		}

		ta, ok := tierStats[t.Tier]
		if !ok {
			ta = &TierAggregate{Tier: t.Tier, TierName: t.TierName}
			tierStats[t.Tier] = ta
		}
		ta.Count++
		if t.PassAt1 {
			ta.PassAt1Rate += 1.0
		}
		if t.Feasible {
			ta.FeasibleRate += 1.0
		}
		ta.MeanScore += t.BestScore
	}

	n := float64(len(tasks))
	if n > 0 {
		rep.PassAt1Rate = float64(rep.PassAt1Count) / n
		rep.FeasibleRate = float64(rep.FeasibleCount) / n
		rep.MeanBestScore = sumScore / n
		rep.MeanTurns = float64(sumTurns) / n
	}

	for tier := schema.TierSingleStage; tier <= schema.TierFrontierIndustrial; tier++ {
		ta, ok := tierStats[tier]
		if !ok || ta.Count <= 0 {
			continue
		}
		c := float64(ta.Count)
		if c > 0 {
			ta.PassAt1Rate /= c
			ta.FeasibleRate /= c
			ta.MeanScore /= c
		}
		rep.PerTier = append(rep.PerTier, *ta)
	}

	return rep
}
