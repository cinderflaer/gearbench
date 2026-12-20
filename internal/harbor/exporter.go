package harbor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cinderflaer/gearbench/internal/eval"
	"github.com/cinderflaer/gearbench/internal/generator"
	"github.com/cinderflaer/gearbench/internal/schema"
)

const (
	// ModeSingleShot exports a minimal container with only /workspace/spec.json.
	ModeSingleShot = "single-shot"
	// ModeAgent exports a container documented for iterative verification with gearbench.
	ModeAgent = "agent"

	defaultDockerImage = "debian:bookworm-slim"
	harborFormatVer    = "harbor-1.0"
)

// Options configures Harbor benchmark export for GearBench.
type Options struct {
	BaseSeed      int64
	PerTier       int
	OutDir        string
	Mode          string
	DockerImage   string
	IncludeOracle bool
	Hard          bool
}

// TaskEntry describes a single exported Harbor task in dataset.json.
type TaskEntry struct {
	ID         string      `json:"id"`
	Tier       schema.Tier `json:"tier"`
	TierName   string      `json:"tier_name"`
	Difficulty string      `json:"difficulty"`
	Seed       int64       `json:"seed"`
	Path       string      `json:"path"`
	HasOracle  bool        `json:"has_oracle"`
}

// Summary reports the exported Harbor benchmark dataset.
type Summary struct {
	Benchmark     string      `json:"benchmark"`
	Version       string      `json:"version"`
	Format        string      `json:"format"`
	BaseSeed      int64       `json:"base_seed"`
	PerTier       int         `json:"per_tier"`
	Mode          string      `json:"mode"`
	DockerImage   string      `json:"docker_image"`
	IncludeOracle bool        `json:"include_oracle"`
	TotalTasks    int         `json:"total_tasks"`
	OutDir        string      `json:"out_dir"`
	Tasks         []TaskEntry `json:"tasks"`
}

// ExportSuite generates 5*PerTier GearBench tasks and writes Harbor-compliant
// task directories, dataset.json, and Dockerfile.base into opts.OutDir.
func ExportSuite(opts Options) (Summary, error) {
	norm, err := normalizeOptions(opts)
	if err != nil {
		return Summary{}, err
	}

	var bundles []schema.TaskBundle
	if norm.Hard {
		bundles, err = generator.GenerateHardSuite(norm.BaseSeed, norm.PerTier)
	} else {
		bundles, err = generator.GenerateSuite(norm.BaseSeed, norm.PerTier)
	}
	if err != nil {
		return Summary{}, fmt.Errorf("generate suite: %w", err)
	}

	if mkErr := os.MkdirAll(norm.OutDir, 0o755); mkErr != nil {
		return Summary{}, fmt.Errorf("create output dir %s: %w", norm.OutDir, mkErr)
	}

	summary := Summary{
		Benchmark:     "GearBench",
		Version:       generator.BenchmarkVersion,
		Format:        harborFormatVer,
		BaseSeed:      norm.BaseSeed,
		PerTier:       norm.PerTier,
		Mode:          norm.Mode,
		DockerImage:   norm.DockerImage,
		IncludeOracle: norm.IncludeOracle,
		TotalTasks:    len(bundles),
		OutDir:        norm.OutDir,
		Tasks:         make([]TaskEntry, 0, len(bundles)),
	}

	for _, b := range bundles {
		entry, expErr := exportTask(norm, b)
		if expErr != nil {
			return Summary{}, fmt.Errorf("export task %s: %w", b.Spec.ID, expErr)
		}
		summary.Tasks = append(summary.Tasks, entry)
	}

	if werr := writeJSONFile(filepath.Join(norm.OutDir, "dataset.json"), summary, 0o644); werr != nil {
		return Summary{}, fmt.Errorf("write dataset.json: %w", werr)
	}
	if werr := writeFile(filepath.Join(norm.OutDir, "Dockerfile.base"), []byte(renderBaseDockerfile()), 0o644); werr != nil {
		return Summary{}, fmt.Errorf("write Dockerfile.base: %w", werr)
	}

	return summary, nil
}

func normalizeOptions(opts Options) (Options, error) {
	outDir := strings.TrimSpace(opts.OutDir)
	if outDir == "" {
		return Options{}, errors.New("out-dir is required")
	}
	mode := strings.TrimSpace(opts.Mode)
	if mode == "" {
		mode = ModeSingleShot
	}
	if mode != ModeSingleShot && mode != ModeAgent {
		return Options{}, fmt.Errorf("invalid mode %q (expected %q or %q)", mode, ModeSingleShot, ModeAgent)
	}
	image := strings.TrimSpace(opts.DockerImage)
	if image == "" {
		image = defaultDockerImage
	}
	return Options{
		BaseSeed:      opts.BaseSeed,
		PerTier:       opts.PerTier,
		OutDir:        filepath.Clean(outDir),
		Mode:          mode,
		DockerImage:   image,
		IncludeOracle: opts.IncludeOracle,
		Hard:          opts.Hard,
	}, nil
}

func exportTask(opts Options, bundle schema.TaskBundle) (TaskEntry, error) {
	spec := bundle.Spec
	taskDir := filepath.Join(opts.OutDir, spec.ID)
	diff := difficultyForTier(spec.Tier)

	specJSON, err := marshalPrettyJSON(spec)
	if err != nil {
		return TaskEntry{}, fmt.Errorf("marshal task spec: %w", err)
	}

	if werr := writeFile(filepath.Join(taskDir, "task.toml"), []byte(renderTaskTOML(spec, diff)), 0o644); werr != nil {
		return TaskEntry{}, fmt.Errorf("write task.toml: %w", werr)
	}
	if werr := writeFile(filepath.Join(taskDir, "instruction.md"), []byte(renderInstruction(spec, specJSON, opts.Mode)), 0o644); werr != nil {
		return TaskEntry{}, fmt.Errorf("write instruction.md: %w", werr)
	}
	if werr := writeFile(filepath.Join(taskDir, "environment", "spec.json"), specJSON, 0o644); werr != nil {
		return TaskEntry{}, fmt.Errorf("write environment/spec.json: %w", werr)
	}
	if werr := writeFile(filepath.Join(taskDir, "environment", "Dockerfile"), []byte(renderTaskDockerfile(opts.DockerImage, opts.Mode)), 0o644); werr != nil {
		return TaskEntry{}, fmt.Errorf("write environment/Dockerfile: %w", werr)
	}
	if werr := writeFile(filepath.Join(taskDir, "tests", "spec.json"), specJSON, 0o644); werr != nil {
		return TaskEntry{}, fmt.Errorf("write tests/spec.json: %w", werr)
	}
	if werr := writeFile(filepath.Join(taskDir, "tests", "test.sh"), []byte(renderTestScript()), 0o755); werr != nil {
		return TaskEntry{}, fmt.Errorf("write tests/test.sh: %w", werr)
	}

	if opts.IncludeOracle {
		refJSON, rerr := marshalPrettyJSON(bundle.ReferenceDesign)
		if rerr != nil {
			return TaskEntry{}, fmt.Errorf("marshal reference design: %w", rerr)
		}
		if werr := writeFile(filepath.Join(taskDir, "solution", "solve.sh"), []byte(renderSolveScript(refJSON)), 0o755); werr != nil {
			return TaskEntry{}, fmt.Errorf("write solution/solve.sh: %w", werr)
		}
	}

	return TaskEntry{
		ID:         spec.ID,
		Tier:       spec.Tier,
		TierName:   spec.TierName,
		Difficulty: diff,
		Seed:       spec.Seed,
		Path:       filepath.ToSlash(spec.ID),
		HasOracle:  opts.IncludeOracle,
	}, nil
}

func difficultyForTier(tier schema.Tier) string {
	switch tier {
	case schema.TierSingleStage:
		return "easy"
	case schema.TierObstacleRouting, schema.TierCompoundReduction:
		return "medium"
	default:
		return "hard"
	}
}

func renderTaskTOML(spec schema.TaskSpec, difficulty string) string {
	return fmt.Sprintf(`version = "1.0"

[metadata]
author_name = "GearBench"
difficulty = %q
category = "physical-engineering"
tags = ["gearbench", "physical-eng", "spatial-reasoning", "kinematics", "tier-%d", %q]

[verifier]
timeout_sec = 60.0

[agent]
timeout_sec = 300.0

[environment]
build_timeout_sec = 300.0
cpus = 1
memory_mb = 1024
storage_mb = 4096
`, difficulty, spec.Tier, spec.TierName)
}

func renderInstruction(spec schema.TaskSpec, specJSON []byte, mode string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# GearBench Task `%s` (Tier %d: %s)\n\n", spec.ID, spec.Tier, spec.TierName))
	b.WriteString("## Objective\n\n")
	b.WriteString("Synthesize a physically valid 2.5D involute spur gearbox satisfying every geometric, kinematic, stress, and budget constraint in `/workspace/spec.json`.\n\n")
	b.WriteString("- Input specification file: `/workspace/spec.json`\n")
	b.WriteString("- Required output file: `/workspace/design.json` (valid JSON `Design` object)\n")
	if mode == ModeAgent {
		b.WriteString("- Evaluation mode: `agent` — if the `gearbench` CLI is available in the container, you may run `gearbench verify --spec /workspace/spec.json --design /workspace/design.json` to inspect deterministic diagnostics and iterate.\n\n")
	} else {
		b.WriteString("- Evaluation mode: `single-shot` — `/workspace` contains only `/workspace/spec.json`; write the complete JSON `Design` object directly to `/workspace/design.json`.\n\n")
	}

	b.WriteString("## Physical & Manufacturing Rules\n\n")
	b.WriteString(eval.SystemPrompt())
	b.WriteString("\n\n## Task Specification (`/workspace/spec.json`)\n\n")
	b.WriteString("```json\n")
	b.Write(specJSON)
	b.WriteString("```\n")
	return b.String()
}

func renderTaskDockerfile(dockerImage string, mode string) string {
	var comment string
	if mode == ModeAgent {
		comment = "# Agent mode: build against Dockerfile.base (or set --docker-image) to provide /usr/local/bin/gearbench for iterative verification.\n"
	} else {
		comment = "# Single-shot mode: minimal workspace containing only /workspace/spec.json.\n"
	}
	return fmt.Sprintf(`%sFROM %s

WORKDIR /workspace
COPY spec.json /workspace/spec.json
`, comment, dockerImage)
}

func renderBaseDockerfile() string {
	return `# Multi-stage base image providing the static GearBench verifier binary.
# Build from the GearBench repository root:
#   docker build -f harbor_tasks/Dockerfile.base -t gearbench-base:latest .
FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gearbench ./cmd/gearbench

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates jq \
    && rm -rf /var/lib/apt/lists/*
COPY --from=builder /out/gearbench /usr/local/bin/gearbench
WORKDIR /workspace
`
}

func renderTestScript() string {
	return `#!/usr/bin/env bash
set -euo pipefail

VERIFIER_BIN="${GEARBENCH_BIN:-$(command -v gearbench || echo /tests/gearbench)}"
DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
SPEC_PATH="${SPEC_PATH:-/tests/spec.json}"
LOG_DIR="${VERIFIER_LOG_DIR:-/logs/verifier}"

mkdir -p "$LOG_DIR"

write_failure() {
  local err_code="$1"
  printf '0.0\n' > "$LOG_DIR/reward.txt"
  printf '{"reward": 0.0, "feasible": 0, "total_score": 0.0, "geometry_score": 0.0, "kinematics_score": 0.0, "stress_score": 0.0, "efficiency_score": 0.0, "error": "%s"}\n' "$err_code" > "$LOG_DIR/reward.json"
  exit 0
}

if [ ! -f "$DESIGN_PATH" ] || [ ! -s "$DESIGN_PATH" ]; then
  write_failure "missing_design"
fi

if ! "$VERIFIER_BIN" verify --spec "$SPEC_PATH" --design "$DESIGN_PATH" --json > "$LOG_DIR/eval_result.json" 2> "$LOG_DIR/verify_stderr.log"; then
  write_failure "missing_design"
fi

if command -v jq >/dev/null 2>&1; then
  FEASIBLE_BOOL="$(jq -r '.feasible // false' "$LOG_DIR/eval_result.json")"
  TOTAL_SCORE="$(jq -r '.score.total_score // 0.0' "$LOG_DIR/eval_result.json")"
  GEO_SCORE="$(jq -r '.score.geometry_score // 0.0' "$LOG_DIR/eval_result.json")"
  KIN_SCORE="$(jq -r '.score.kinematics_score // 0.0' "$LOG_DIR/eval_result.json")"
  STRESS_SCORE="$(jq -r '.score.stress_score // 0.0' "$LOG_DIR/eval_result.json")"
  EFF_SCORE="$(jq -r '.score.efficiency_score // 0.0' "$LOG_DIR/eval_result.json")"
elif command -v python3 >/dev/null 2>&1; then
  read -r FEASIBLE_BOOL TOTAL_SCORE GEO_SCORE KIN_SCORE STRESS_SCORE EFF_SCORE <<EOF
$(python3 - "$LOG_DIR/eval_result.json" <<'PY'
import json, sys
with open(sys.argv[1], "r", encoding="utf-8") as f:
    data = json.load(f)
score = data.get("score") or {}
print(
    "true" if data.get("feasible") else "false",
    score.get("total_score", 0.0),
    score.get("geometry_score", 0.0),
    score.get("kinematics_score", 0.0),
    score.get("stress_score", 0.0),
    score.get("efficiency_score", 0.0),
)
PY
)
EOF
else
  extract_field() {
    awk -v key="$1" '
      index($0, "\"" key "\"") > 0 {
        sub(/^[^:]*:[[:space:]]*/, "")
        sub(/,[[:space:]]*$/, "")
        gsub(/[[:space:]]/, "")
        print
        exit
      }
    ' "$LOG_DIR/eval_result.json"
  }
  FEASIBLE_BOOL="$(extract_field feasible)"
  TOTAL_SCORE="$(extract_field total_score)"
  GEO_SCORE="$(extract_field geometry_score)"
  KIN_SCORE="$(extract_field kinematics_score)"
  STRESS_SCORE="$(extract_field stress_score)"
  EFF_SCORE="$(extract_field efficiency_score)"
  FEASIBLE_BOOL="${FEASIBLE_BOOL:-false}"
  TOTAL_SCORE="${TOTAL_SCORE:-0.0}"
  GEO_SCORE="${GEO_SCORE:-0.0}"
  KIN_SCORE="${KIN_SCORE:-0.0}"
  STRESS_SCORE="${STRESS_SCORE:-0.0}"
  EFF_SCORE="${EFF_SCORE:-0.0}"
fi

if [ "$FEASIBLE_BOOL" = "true" ]; then
  REWARD="1.0"
  FEASIBLE_INT="1"
else
  REWARD="0.0"
  FEASIBLE_INT="0"
fi

printf '%s\n' "$REWARD" > "$LOG_DIR/reward.txt"
printf '{"reward": %s, "feasible": %s, "total_score": %s, "geometry_score": %s, "kinematics_score": %s, "stress_score": %s, "efficiency_score": %s}\n' \
  "$REWARD" "$FEASIBLE_INT" "$TOTAL_SCORE" "$GEO_SCORE" "$KIN_SCORE" "$STRESS_SCORE" "$EFF_SCORE" > "$LOG_DIR/reward.json"
`
}

func renderSolveScript(refJSON []byte) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	b.WriteString("set -euo pipefail\n\n")
	b.WriteString("DESIGN_PATH=\"${DESIGN_PATH:-/workspace/design.json}\"\n")
	b.WriteString("mkdir -p \"$(dirname \"$DESIGN_PATH\")\"\n\n")
	b.WriteString("cat <<'EOF' > \"$DESIGN_PATH\"\n")
	b.Write(refJSON)
	b.WriteString("EOF\n")
	return b.String()
}

func marshalPrettyJSON(v any) ([]byte, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func writeJSONFile(path string, v any, perm os.FileMode) error {
	raw, err := marshalPrettyJSON(v)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	return writeFile(path, raw, perm)
}

func writeFile(path string, data []byte, perm os.FileMode) error {
	clean := filepath.Clean(path)
	if dir := filepath.Dir(clean); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(clean, data, perm); err != nil {
		return fmt.Errorf("write %s: %w", clean, err)
	}
	return nil
}
