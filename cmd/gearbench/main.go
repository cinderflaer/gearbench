package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cinderflaer/gearbench/internal/eval"
	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/harbor"
	"github.com/cinderflaer/gearbench/internal/physics"
	"github.com/cinderflaer/gearbench/internal/render"
	"github.com/cinderflaer/gearbench/internal/schema"
	"github.com/cinderflaer/gearbench/internal/solver"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if _, werr := fmt.Fprintf(os.Stderr, "gearbench: %v\n", err); werr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
}

func outln(w io.Writer, s string) error {
	if _, err := fmt.Fprintln(w, s); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func outf(w io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		if err := printUsage(stderr); err != nil {
			return err
		}
		return errors.New("missing subcommand")
	}

	switch args[0] {
	case "generate":
		return cmdGenerate(args[1:], stdout)
	case "suite":
		return cmdSuite(args[1:], stdout)
	case "verify":
		return cmdVerify(args[1:], stdout)
	case "baseline":
		return cmdBaseline(args[1:], stdout)
	case "eval":
		return cmdEval(args[1:], stdout)
	case "prompt":
		return cmdPrompt(args[1:], stdout)
	case "harbor":
		return cmdHarbor(args[1:], stdout)
	case "-h", "--help", "help":
		return printUsage(stdout)
	default:
		if err := printUsage(stderr); err != nil {
			return err
		}
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage(w io.Writer) error {
	return outln(w, `GearBench — Deterministic 2.5D Mechanical Gearbox & Spatial-Kinematic Synthesis Benchmark

Usage:
  gearbench generate  --tier <1..8> --seed <int> [--out-spec file] [--out-ref file] [--svg file]
  gearbench suite     --base-seed <int> --per-tier <N> --out-dir <dir> [--include-ref] [--hard]
  gearbench verify    --spec <spec.json> --design <design.json> [--svg <out.svg>] [--json]
  gearbench baseline  --base-seed <int> --per-tier <N> [--hard]
  gearbench eval      --suite-dir <dir> --base-url <url> --model <name> [--max-turns 1] [--out report.json] [--svg-dir dir]
  gearbench prompt    --spec <spec.json>
  gearbench harbor    --base-seed <int> --per-tier <N> --out-dir <dir> [--mode single-shot|agent] [--include-oracle] [--hard]`)
}

func cmdGenerate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	tier := fs.Int("tier", 1, "difficulty tier (1..8)")
	seed := fs.Int64("seed", 1, "deterministic generator seed")
	outSpec := fs.String("out-spec", "", "write TaskSpec JSON to path")
	outRef := fs.String("out-ref", "", "write reference Design JSON to path")
	outSVG := fs.String("svg", "", "render verified reference blueprint SVG to path")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	bundle, err := generator.Generate(schema.Tier(*tier), *seed)
	if err != nil {
		return fmt.Errorf("generate task: %w", err)
	}

	if *outSpec != "" {
		if werr := writeJSON(*outSpec, bundle.Spec); werr != nil {
			return werr
		}
	}
	if *outRef != "" {
		if werr := writeJSON(*outRef, bundle.ReferenceDesign); werr != nil {
			return werr
		}
	}
	if *outSVG != "" {
		res := physics.Evaluate(bundle.Spec, bundle.ReferenceDesign)
		svg := render.RenderSVG(bundle.Spec, bundle.ReferenceDesign, res)
		if werr := writeText(*outSVG, svg); werr != nil {
			return werr
		}
	}

	if *outSpec == "" {
		raw, merr := json.MarshalIndent(bundle.Spec, "", "  ")
		if merr != nil {
			return fmt.Errorf("marshal spec: %w", merr)
		}
		return outln(stdout, string(raw))
	}
	return outf(stdout, "Generated %s (Tier %d: %s, outputs=%d, obstacles=%d, ref_mass=%.1fg, ref_gears=%d)\n",
		bundle.Spec.ID, bundle.Spec.Tier, bundle.Spec.TierName,
		len(bundle.Spec.Outputs), len(bundle.Spec.Obstacles),
		bundle.Spec.Baseline.TotalMassGrams, bundle.Spec.Baseline.GearCount)
}

func cmdSuite(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("suite", flag.ContinueOnError)
	baseSeed := fs.Int64("base-seed", 2026, "base deterministic seed")
	perTier := fs.Int("per-tier", 10, "tasks per difficulty tier")
	outDir := fs.String("out-dir", "datasets/v1", "output directory for benchmark suite")
	includeRef := fs.Bool("include-ref", false, "also write private reference designs under refs/")
	hard := fs.Bool("hard", false, "generate Frontier Hard Tiers 6..8 instead of Tiers 1..5")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	var (
		bundles []schema.TaskBundle
		err     error
	)
	if *hard {
		bundles, err = generator.GenerateHardSuite(*baseSeed, *perTier)
	} else {
		bundles, err = generator.GenerateSuite(*baseSeed, *perTier)
	}
	if err != nil {
		return fmt.Errorf("generate suite: %w", err)
	}

	specDir := filepath.Join(*outDir, "specs")
	if mkErr := os.MkdirAll(specDir, 0o755); mkErr != nil {
		return fmt.Errorf("create specs dir: %w", mkErr)
	}
	var refDir string
	if *includeRef {
		refDir = filepath.Join(*outDir, "refs")
		if mkErr := os.MkdirAll(refDir, 0o755); mkErr != nil {
			return fmt.Errorf("create refs dir: %w", mkErr)
		}
	}

	type manifestEntry struct {
		ID           string      `json:"id"`
		Tier         schema.Tier `json:"tier"`
		TierName     string      `json:"tier_name"`
		Seed         int64       `json:"seed"`
		Outputs      int         `json:"outputs"`
		Obstacles    int         `json:"obstacles"`
		RefMassGrams float64     `json:"ref_mass_grams"`
		RefGearCount int         `json:"ref_gear_count"`
		SpecRelPath  string      `json:"spec_path"`
	}
	manifest := struct {
		Benchmark string          `json:"benchmark"`
		Version   string          `json:"version"`
		BaseSeed  int64           `json:"base_seed"`
		PerTier   int             `json:"per_tier"`
		Total     int             `json:"total_tasks"`
		Tasks     []manifestEntry `json:"tasks"`
	}{
		Benchmark: "GearBench",
		Version:   generator.BenchmarkVersion,
		BaseSeed:  *baseSeed,
		PerTier:   *perTier,
		Total:     len(bundles),
		Tasks:     make([]manifestEntry, 0, len(bundles)),
	}

	for _, b := range bundles {
		specPath := filepath.Join(specDir, b.Spec.ID+".json")
		if werr := writeJSON(specPath, b.Spec); werr != nil {
			return werr
		}
		if *includeRef {
			refPath := filepath.Join(refDir, b.Spec.ID+".json")
			if werr := writeJSON(refPath, b.ReferenceDesign); werr != nil {
				return werr
			}
		}
		manifest.Tasks = append(manifest.Tasks, manifestEntry{
			ID:           b.Spec.ID,
			Tier:         b.Spec.Tier,
			TierName:     b.Spec.TierName,
			Seed:         b.Spec.Seed,
			Outputs:      len(b.Spec.Outputs),
			Obstacles:    len(b.Spec.Obstacles),
			RefMassGrams: b.Spec.Baseline.TotalMassGrams,
			RefGearCount: b.Spec.Baseline.GearCount,
			SpecRelPath:  filepath.ToSlash(filepath.Join("specs", b.Spec.ID+".json")),
		})
	}

	if werr := writeJSON(filepath.Join(*outDir, "manifest.json"), manifest); werr != nil {
		return werr
	}
	tierCount := 5
	if *hard {
		tierCount = 3
	}
	return outf(stdout, "Wrote %d GearBench tasks (%d tiers x %d) to %s\n", len(bundles), tierCount, *perTier, *outDir)
}

func cmdVerify(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	specPath := fs.String("spec", "", "path to TaskSpec JSON")
	designPath := fs.String("design", "", "path to candidate Design JSON")
	svgPath := fs.String("svg", "", "optional path to render diagnostic SVG blueprint")
	asJSON := fs.Bool("json", false, "output full EvalResult JSON")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if *specPath == "" || *designPath == "" {
		return errors.New("both --spec and --design are required")
	}

	var spec schema.TaskSpec
	if err := readJSON(*specPath, &spec); err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	var design schema.Design
	if err := readJSON(*designPath, &design); err != nil {
		return fmt.Errorf("read design: %w", err)
	}

	res := physics.Evaluate(spec, design)

	if *svgPath != "" {
		svg := render.RenderSVG(spec, design, res)
		if err := writeText(*svgPath, svg); err != nil {
			return err
		}
	}

	if *asJSON {
		raw, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		return outln(stdout, string(raw))
	}

	status := "INFEASIBLE"
	if res.Feasible {
		status = "FEASIBLE"
	}
	if err := outf(stdout, "Task: %s | Status: %s | Score: %.2f/100 (Geo %.1f, Kin %.1f, Stress %.1f, Feas %.0f, Eff %.1f)\n",
		res.TaskID, status, res.Score.TotalScore,
		res.Score.GeometryScore, res.Score.KinematicsScore, res.Score.StressScore,
		res.Score.FeasibilityBonus, res.Score.EfficiencyScore); err != nil {
		return err
	}
	if err := outf(stdout, "Mass: %.2fg (ref %.2fg) | Min Lewis SF: %.2f | Input Torque: %.3f / %.3f Nm | Meshes: %d\n",
		res.TotalMassGrams, spec.Baseline.TotalMassGrams, res.MinSafetyFactor,
		res.RequiredInputTorque, spec.Input.MaxTorque, len(res.Meshes)); err != nil {
		return err
	}
	for _, d := range res.Diagnostics {
		if err := outf(stdout, "  [%s/%s] %s: %s\n", d.Severity, d.Category, d.Code, d.Message); err != nil {
			return err
		}
	}
	return nil
}

func cmdBaseline(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("baseline", flag.ContinueOnError)
	baseSeed := fs.Int64("base-seed", 2026, "base deterministic seed")
	perTier := fs.Int("per-tier", 10, "tasks per tier")
	hard := fs.Bool("hard", false, "evaluate Frontier Hard Tiers 6..8 instead of Tiers 1..5")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	var (
		bundles []schema.TaskBundle
		err     error
	)
	if *hard {
		bundles, err = generator.GenerateHardSuite(*baseSeed, *perTier)
	} else {
		bundles, err = generator.GenerateSuite(*baseSeed, *perTier)
	}
	if err != nil {
		return fmt.Errorf("generate suite: %w", err)
	}

	solvers := []solver.Solver{
		solver.NaiveInlineSolver{},
		solver.DirectPairSearchSolver{},
	}

	if *hard {
		if werr := outf(stdout, "GearBench Hard Calibration Baselines (seed=%d, %d tasks = 3 tiers x %d)\n", *baseSeed, len(bundles), *perTier); werr != nil {
			return werr
		}
		if werr := outf(stdout, "%-20s | %8s | %8s | %6s %6s %6s\n",
			"Solver", "Pass@1", "MeanScr", "T6", "T7", "T8"); werr != nil {
			return werr
		}
		if werr := outln(stdout, strings.Repeat("-", 64)); werr != nil {
			return werr
		}
	} else {
		if werr := outf(stdout, "GearBench Calibration Baselines (seed=%d, %d tasks = 5 tiers x %d)\n", *baseSeed, len(bundles), *perTier); werr != nil {
			return werr
		}
		if werr := outf(stdout, "%-20s | %8s | %8s | %6s %6s %6s %6s %6s\n",
			"Solver", "Pass@1", "MeanScr", "T1", "T2", "T3", "T4", "T5"); werr != nil {
			return werr
		}
		if werr := outln(stdout, strings.Repeat("-", 78)); werr != nil {
			return werr
		}
	}

	printSummary := func(name string, evalFn func(schema.TaskBundle) schema.EvalResult) error {
		summaries := make([]eval.TaskEvalSummary, 0, len(bundles))
		for _, b := range bundles {
			res := evalFn(b)
			summaries = append(summaries, eval.TaskEvalSummary{
				TaskID:     b.Spec.ID,
				Tier:       b.Spec.Tier,
				TierName:   b.Spec.TierName,
				PassAt1:    res.Feasible,
				Feasible:   res.Feasible,
				TurnsUsed:  1,
				BestScore:  res.Score.TotalScore,
				FinalScore: res.Score.TotalScore,
				BestResult: res,
			})
		}
		rep := eval.Aggregate(name, 1, summaries)
		if *hard {
			tierRates := [3]float64{}
			for _, ta := range rep.PerTier {
				if ta.Tier >= 6 && ta.Tier <= 8 {
					tierRates[ta.Tier-6] = ta.PassAt1Rate * 100.0
				}
			}
			return outf(stdout, "%-20s | %7.1f%% | %8.2f | %5.0f%% %5.0f%% %5.0f%%\n",
				name, rep.PassAt1Rate*100.0, rep.MeanBestScore,
				tierRates[0], tierRates[1], tierRates[2])
		}
		tierRates := [5]float64{}
		for _, ta := range rep.PerTier {
			if ta.Tier >= 1 && ta.Tier <= 5 {
				tierRates[ta.Tier-1] = ta.PassAt1Rate * 100.0
			}
		}
		return outf(stdout, "%-20s | %7.1f%% | %8.2f | %5.0f%% %5.0f%% %5.0f%% %5.0f%% %5.0f%%\n",
			name, rep.PassAt1Rate*100.0, rep.MeanBestScore,
			tierRates[0], tierRates[1], tierRates[2], tierRates[3], tierRates[4])
	}

	for _, s := range solvers {
		cur := s
		if werr := printSummary(cur.Name(), func(b schema.TaskBundle) schema.EvalResult {
			return physics.Evaluate(b.Spec, cur.Solve(b.Spec))
		}); werr != nil {
			return werr
		}
	}
	return printSummary("reference-oracle", func(b schema.TaskBundle) schema.EvalResult {
		return physics.Evaluate(b.Spec, b.ReferenceDesign)
	})
}

func cmdEval(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	suiteDir := fs.String("suite-dir", "", "directory containing specs/*.json")
	specPath := fs.String("spec", "", "single TaskSpec JSON path")
	baseURL := fs.String("base-url", "https://api.openai.com/v1", "OpenAI-compatible API base URL")
	model := fs.String("model", "", "model identifier")
	apiKeyEnv := fs.String("api-key-env", "OPENAI_API_KEY", "env var containing API key")
	maxTurns := fs.Int("max-turns", 1, "1 for single-shot, >1 for iterative diagnostic repair loop")
	outPath := fs.String("out", "", "optional path to write SuiteReport JSON")
	svgDir := fs.String("svg-dir", "", "optional directory to save rendered SVGs for each evaluated task")
	timeoutSec := fs.Int("timeout-sec", 120, "per-request HTTP timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if *model == "" {
		return errors.New("--model is required")
	}
	if *suiteDir == "" && *specPath == "" {
		return errors.New("either --suite-dir or --spec is required")
	}

	var specs []schema.TaskSpec
	if *specPath != "" {
		var sp schema.TaskSpec
		if err := readJSON(*specPath, &sp); err != nil {
			return fmt.Errorf("read spec: %w", err)
		}
		specs = append(specs, sp)
	} else {
		pattern := filepath.Join(*suiteDir, "specs", "*.json")
		files, err := filepath.Glob(pattern)
		if err != nil {
			return fmt.Errorf("glob specs: %w", err)
		}
		sort.Strings(files)
		if len(files) == 0 {
			return fmt.Errorf("no specs found matching %s", pattern)
		}
		specs = make([]schema.TaskSpec, 0, len(files))
		for _, f := range files {
			var sp schema.TaskSpec
			if rerr := readJSON(f, &sp); rerr != nil {
				return fmt.Errorf("read spec %s: %w", f, rerr)
			}
			specs = append(specs, sp)
		}
	}

	if *svgDir != "" {
		if err := os.MkdirAll(*svgDir, 0o755); err != nil {
			return fmt.Errorf("create svg dir: %w", err)
		}
	}

	reqTimeout := *timeoutSec
	if reqTimeout <= 0 {
		reqTimeout = 120
	}
	client := &eval.OpenAIClient{
		BaseURL:     *baseURL,
		APIKey:      os.Getenv(*apiKeyEnv),
		Model:       *model,
		Temperature: 0.0,
		HTTPClient:  &http.Client{Timeout: time.Duration(reqTimeout) * time.Second},
	}

	summaries := make([]eval.TaskEvalSummary, 0, len(specs))
	for _, sp := range specs {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(reqTimeout*(*maxTurns+1))*time.Second)
		sum, err := eval.RunTask(ctx, client, sp, *maxTurns)
		cancel()
		if err != nil {
			return fmt.Errorf("evaluate %s: %w", sp.ID, err)
		}
		summaries = append(summaries, sum)
		if werr := outf(stdout, "%s [T%d]: feasible=%v pass@1=%v turns=%d best=%.2f\n",
			sp.ID, sp.Tier, sum.Feasible, sum.PassAt1, sum.TurnsUsed, sum.BestScore); werr != nil {
			return werr
		}

		if *svgDir != "" {
			svg := render.RenderSVG(sp, sum.BestDesign, sum.BestResult)
			if werr := writeText(filepath.Join(*svgDir, sp.ID+".svg"), svg); werr != nil {
				return werr
			}
		}
	}

	report := eval.Aggregate(*model, *maxTurns, summaries)
	if *outPath != "" {
		if werr := writeJSON(*outPath, report); werr != nil {
			return werr
		}
	}
	return outf(stdout, "\nSummary (%s, max_turns=%d): Pass@1=%.1f%% | Feasible=%.1f%% | MeanScore=%.2f\n",
		report.Model, report.MaxTurns, report.PassAt1Rate*100.0, report.FeasibleRate*100.0, report.MeanBestScore)
}

func cmdPrompt(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("prompt", flag.ContinueOnError)
	specPath := fs.String("spec", "", "path to TaskSpec JSON")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if *specPath == "" {
		return errors.New("--spec is required")
	}
	var spec schema.TaskSpec
	if err := readJSON(*specPath, &spec); err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	userPrompt, err := eval.BuildTaskPrompt(spec)
	if err != nil {
		return err
	}
	if werr := outln(stdout, "=== SYSTEM PROMPT ==="); werr != nil {
		return werr
	}
	if werr := outln(stdout, eval.SystemPrompt()); werr != nil {
		return werr
	}
	if werr := outln(stdout, "\n=== USER PROMPT ==="); werr != nil {
		return werr
	}
	return outln(stdout, userPrompt)
}

func cmdHarbor(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("harbor", flag.ContinueOnError)
	baseSeed := fs.Int64("base-seed", 2026, "base deterministic seed")
	perTier := fs.Int("per-tier", 1, "tasks per difficulty tier")
	outDir := fs.String("out-dir", "harbor_tasks", "output directory for Harbor task bundle")
	mode := fs.String("mode", harbor.ModeSingleShot, "Harbor container mode (single-shot|agent)")
	dockerImage := fs.String("docker-image", "", "override base Docker image for task Dockerfiles")
	includeOracle := fs.Bool("include-oracle", true, "write verified reference solution/solve.sh oracle scripts")
	hard := fs.Bool("hard", false, "export Frontier Hard Tiers 6..8 instead of Tiers 1..5")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	summary, err := harbor.ExportSuite(harbor.Options{
		BaseSeed:      *baseSeed,
		PerTier:       *perTier,
		OutDir:        *outDir,
		Mode:          *mode,
		DockerImage:   *dockerImage,
		IncludeOracle: *includeOracle,
		Hard:          *hard,
	})
	if err != nil {
		return fmt.Errorf("export harbor suite: %w", err)
	}

	tierCount := 5
	if *hard {
		tierCount = 3
	}
	return outf(stdout, "Exported %d Harbor tasks (%d tiers x %d, mode=%s, oracle=%v, hard=%v) to %s\n",
		summary.TotalTasks, tierCount, summary.PerTier, summary.Mode, summary.IncludeOracle, *hard, summary.OutDir)
}

func readJSON(path string, dst any) error {
	clean := filepath.Clean(path)
	raw, err := os.ReadFile(clean)
	if err != nil {
		return fmt.Errorf("read %s: %w", clean, err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode %s: %w", clean, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json for %s: %w", path, err)
	}
	raw = append(raw, '\n')
	return writeBytes(path, raw)
}

func writeText(path string, s string) error {
	return writeBytes(path, []byte(s))
}

func writeBytes(path string, data []byte) error {
	clean := filepath.Clean(path)
	if dir := filepath.Dir(clean); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(clean, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", clean, err)
	}
	return nil
}
