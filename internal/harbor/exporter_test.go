package harbor

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type rewardPayload struct {
	Reward          float64 `json:"reward"`
	Feasible        int     `json:"feasible"`
	TotalScore      float64 `json:"total_score"`
	GeometryScore   float64 `json:"geometry_score"`
	KinematicsScore float64 `json:"kinematics_score"`
	StressScore     float64 `json:"stress_score"`
	EfficiencyScore float64 `json:"efficiency_score"`
	Error           string  `json:"error,omitempty"`
}

func TestExportSuiteOracleAndFailureEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "harbor_out")

	summary, err := ExportSuite(Options{
		BaseSeed:      2026,
		PerTier:       1,
		OutDir:        outDir,
		Mode:          ModeSingleShot,
		IncludeOracle: true,
	})
	if err != nil {
		t.Fatalf("ExportSuite failed: %v", err)
	}
	if summary.TotalTasks != 5 || len(summary.Tasks) != 5 {
		t.Fatalf("expected 5 exported tasks, got total=%d len=%d", summary.TotalTasks, len(summary.Tasks))
	}

	// Verify dataset.json and Dockerfile.base exist.
	if _, statErr := os.Stat(filepath.Join(outDir, "dataset.json")); statErr != nil {
		t.Fatalf("missing dataset.json: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(outDir, "Dockerfile.base")); statErr != nil {
		t.Fatalf("missing Dockerfile.base: %v", statErr)
	}

	// Build gearbench binary for E2E verifier execution.
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	binPath := filepath.Join(tmp, "gearbench")
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/gearbench")
	buildCmd.Dir = repoRoot
	if out, berr := buildCmd.CombinedOutput(); berr != nil {
		t.Fatalf("go build gearbench failed: %v\n%s", berr, string(out))
	}

	expectedDiff := map[int]string{
		1: "easy",
		2: "medium",
		3: "medium",
		4: "hard",
		5: "hard",
	}

	for _, task := range summary.Tasks {
		taskDir := filepath.Join(outDir, task.ID)

		if want := expectedDiff[int(task.Tier)]; task.Difficulty != want {
			t.Errorf("task %s tier %d difficulty=%q want %q", task.ID, task.Tier, task.Difficulty, want)
		}

		// Verify required Harbor files and executable bits.
		for _, rel := range []string{
			"task.toml",
			"instruction.md",
			"environment/spec.json",
			"environment/Dockerfile",
			"tests/spec.json",
			"tests/test.sh",
			"solution/solve.sh",
		} {
			info, serr := os.Stat(filepath.Join(taskDir, rel))
			if serr != nil {
				t.Fatalf("task %s missing %s: %v", task.ID, rel, serr)
			}
			if strings.HasSuffix(rel, ".sh") && info.Mode().Perm()&0o111 == 0 {
				t.Errorf("task %s script %s is not executable: %v", task.ID, rel, info.Mode().Perm())
			}
		}

		// Run oracle solve.sh -> tests/test.sh in isolated temp directories.
		workspaceDir := filepath.Join(tmp, "ws", task.ID)
		logDir := filepath.Join(tmp, "logs", task.ID)
		designPath := filepath.Join(workspaceDir, "design.json")
		specPath := filepath.Join(taskDir, "tests", "spec.json")

		solveCmd := exec.Command(filepath.Join(taskDir, "solution", "solve.sh"))
		solveCmd.Env = append(os.Environ(), "DESIGN_PATH="+designPath)
		if out, serr := solveCmd.CombinedOutput(); serr != nil {
			t.Fatalf("solve.sh for %s failed: %v\n%s", task.ID, serr, string(out))
		}

		testCmd := exec.Command(filepath.Join(taskDir, "tests", "test.sh"))
		testCmd.Env = append(os.Environ(),
			"GEARBENCH_BIN="+binPath,
			"DESIGN_PATH="+designPath,
			"SPEC_PATH="+specPath,
			"VERIFIER_LOG_DIR="+logDir,
		)
		if out, terr := testCmd.CombinedOutput(); terr != nil {
			t.Fatalf("test.sh for %s failed: %v\n%s", task.ID, terr, string(out))
		}

		rewardTxtBytes, rerr := os.ReadFile(filepath.Join(logDir, "reward.txt"))
		if rerr != nil {
			t.Fatalf("read reward.txt for %s: %v", task.ID, rerr)
		}
		if got := strings.TrimSpace(string(rewardTxtBytes)); got != "1.0" {
			t.Fatalf("task %s reward.txt = %q, want 1.0", task.ID, got)
		}

		rewardJSONBytes, jerr := os.ReadFile(filepath.Join(logDir, "reward.json"))
		if jerr != nil {
			t.Fatalf("read reward.json for %s: %v", task.ID, jerr)
		}
		var payload rewardPayload
		if uerr := json.Unmarshal(rewardJSONBytes, &payload); uerr != nil {
			t.Fatalf("decode reward.json for %s: %v\nraw: %s", task.ID, uerr, string(rewardJSONBytes))
		}
		if payload.Feasible != 1 {
			t.Errorf("task %s feasible = %d, want 1", task.ID, payload.Feasible)
		}
		if payload.Reward != 1.0 {
			t.Errorf("task %s reward = %v, want 1.0", task.ID, payload.Reward)
		}
		if payload.TotalScore < 95.0 {
			t.Errorf("task %s total_score = %.2f, want >= 95.0", task.ID, payload.TotalScore)
		}
		if payload.GeometryScore <= 0 || payload.KinematicsScore <= 0 || payload.StressScore <= 0 {
			t.Errorf("task %s unexpected zero subscore: %+v", task.ID, payload)
		}
	}

	// Missing design test -> reward.txt == "0.0" and error == "missing_design".
	firstTaskDir := filepath.Join(outDir, summary.Tasks[0].ID)
	missingLogDir := filepath.Join(tmp, "logs-missing")
	missingCmd := exec.Command(filepath.Join(firstTaskDir, "tests", "test.sh"))
	missingCmd.Env = append(os.Environ(),
		"GEARBENCH_BIN="+binPath,
		"DESIGN_PATH="+filepath.Join(tmp, "does-not-exist.json"),
		"SPEC_PATH="+filepath.Join(firstTaskDir, "tests", "spec.json"),
		"VERIFIER_LOG_DIR="+missingLogDir,
	)
	if out, merr := missingCmd.CombinedOutput(); merr != nil {
		t.Fatalf("test.sh (missing design) failed: %v\n%s", merr, string(out))
	}
	missingTxt, rerr := os.ReadFile(filepath.Join(missingLogDir, "reward.txt"))
	if rerr != nil {
		t.Fatalf("read missing reward.txt: %v", rerr)
	}
	if got := strings.TrimSpace(string(missingTxt)); got != "0.0" {
		t.Fatalf("missing design reward.txt = %q, want 0.0", got)
	}
	missingJSON, jerr := os.ReadFile(filepath.Join(missingLogDir, "reward.json"))
	if jerr != nil {
		t.Fatalf("read missing reward.json: %v", jerr)
	}
	var missingPayload rewardPayload
	if uerr := json.Unmarshal(missingJSON, &missingPayload); uerr != nil {
		t.Fatalf("decode missing reward.json: %v", uerr)
	}
	if missingPayload.Feasible != 0 || missingPayload.TotalScore != 0.0 || missingPayload.Error != "missing_design" {
		t.Fatalf("unexpected missing design reward.json: %+v", missingPayload)
	}

	// Invalid JSON design test -> reward.txt == "0.0".
	badDesignPath := filepath.Join(tmp, "bad_design.json")
	if werr := os.WriteFile(badDesignPath, []byte("{not valid json"), 0o644); werr != nil {
		t.Fatalf("write bad design: %v", werr)
	}
	badLogDir := filepath.Join(tmp, "logs-bad")
	badCmd := exec.Command(filepath.Join(firstTaskDir, "tests", "test.sh"))
	badCmd.Env = append(os.Environ(),
		"GEARBENCH_BIN="+binPath,
		"DESIGN_PATH="+badDesignPath,
		"SPEC_PATH="+filepath.Join(firstTaskDir, "tests", "spec.json"),
		"VERIFIER_LOG_DIR="+badLogDir,
	)
	if out, berr := badCmd.CombinedOutput(); berr != nil {
		t.Fatalf("test.sh (invalid json) failed: %v\n%s", berr, string(out))
	}
	badTxt, rerr := os.ReadFile(filepath.Join(badLogDir, "reward.txt"))
	if rerr != nil {
		t.Fatalf("read bad reward.txt: %v", rerr)
	}
	if got := strings.TrimSpace(string(badTxt)); got != "0.0" {
		t.Fatalf("invalid json reward.txt = %q, want 0.0", got)
	}
}

func TestExportSuiteAgentModeNoOracleAndValidation(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "agent_out")

	summary, err := ExportSuite(Options{
		BaseSeed:      2026,
		PerTier:       1,
		OutDir:        outDir,
		Mode:          ModeAgent,
		DockerImage:   "gearbench-base:latest",
		IncludeOracle: false,
	})
	if err != nil {
		t.Fatalf("ExportSuite agent mode failed: %v", err)
	}
	if summary.Mode != ModeAgent || summary.IncludeOracle {
		t.Fatalf("unexpected summary metadata: %+v", summary)
	}

	firstDir := filepath.Join(outDir, summary.Tasks[0].ID)
	if _, statErr := os.Stat(filepath.Join(firstDir, "solution", "solve.sh")); !os.IsNotExist(statErr) {
		t.Fatalf("expected no solution/solve.sh when IncludeOracle=false, got err=%v", statErr)
	}
	dfBytes, rerr := os.ReadFile(filepath.Join(firstDir, "environment", "Dockerfile"))
	if rerr != nil {
		t.Fatalf("read Dockerfile: %v", rerr)
	}
	if !strings.Contains(string(dfBytes), "FROM gearbench-base:latest") {
		t.Errorf("Dockerfile did not use custom DockerImage:\n%s", string(dfBytes))
	}

	if _, verr := ExportSuite(Options{BaseSeed: 2026, PerTier: 1, OutDir: outDir, Mode: "invalid"}); verr == nil {
		t.Errorf("expected error for invalid mode")
	}
	if _, verr := ExportSuite(Options{BaseSeed: 2026, PerTier: 1, OutDir: ""}); verr == nil {
		t.Errorf("expected error for empty OutDir")
	}
}

func TestExportHardSuiteOracleEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "harbor_hard")

	summary, err := ExportSuite(Options{
		BaseSeed:      2026,
		PerTier:       1,
		OutDir:        outDir,
		Mode:          ModeSingleShot,
		IncludeOracle: true,
		Hard:          true,
	})
	if err != nil {
		t.Fatalf("ExportSuite hard failed: %v", err)
	}
	if summary.TotalTasks != 3 || len(summary.Tasks) != 3 {
		t.Fatalf("expected 3 hard tasks, got %d", summary.TotalTasks)
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	binPath := filepath.Join(tmp, "gearbench")
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/gearbench")
	buildCmd.Dir = repoRoot
	if out, berr := buildCmd.CombinedOutput(); berr != nil {
		t.Fatalf("go build gearbench failed: %v\n%s", berr, string(out))
	}

	for _, task := range summary.Tasks {
		if task.Tier < 6 || task.Tier > 8 || task.Difficulty != "hard" {
			t.Fatalf("unexpected hard task metadata: %+v", task)
		}
		taskDir := filepath.Join(outDir, task.ID)
		designPath := filepath.Join(tmp, "ws", task.ID, "design.json")
		logDir := filepath.Join(tmp, "logs", task.ID)

		solveCmd := exec.Command(filepath.Join(taskDir, "solution", "solve.sh"))
		solveCmd.Env = append(os.Environ(), "DESIGN_PATH="+designPath)
		if out, serr := solveCmd.CombinedOutput(); serr != nil {
			t.Fatalf("solve.sh for %s failed: %v\n%s", task.ID, serr, string(out))
		}

		testCmd := exec.Command(filepath.Join(taskDir, "tests", "test.sh"))
		testCmd.Env = append(os.Environ(),
			"GEARBENCH_BIN="+binPath,
			"DESIGN_PATH="+designPath,
			"SPEC_PATH="+filepath.Join(taskDir, "tests", "spec.json"),
			"VERIFIER_LOG_DIR="+logDir,
		)
		if out, terr := testCmd.CombinedOutput(); terr != nil {
			t.Fatalf("test.sh for %s failed: %v\n%s", task.ID, terr, string(out))
		}

		rewardTxt, rerr := os.ReadFile(filepath.Join(logDir, "reward.txt"))
		if rerr != nil {
			t.Fatalf("read reward.txt for %s: %v", task.ID, rerr)
		}
		if got := strings.TrimSpace(string(rewardTxt)); got != "1.0" {
			t.Fatalf("hard task %s reward.txt = %q, want 1.0", task.ID, got)
		}
		rewardJSON, jerr := os.ReadFile(filepath.Join(logDir, "reward.json"))
		if jerr != nil {
			t.Fatalf("read reward.json for %s: %v", task.ID, jerr)
		}
		var payload rewardPayload
		if uerr := json.Unmarshal(rewardJSON, &payload); uerr != nil {
			t.Fatalf("decode reward.json for %s: %v", task.ID, uerr)
		}
		if payload.Feasible != 1 || payload.TotalScore < 95.0 {
			t.Fatalf("hard task %s unexpected reward payload: %+v", task.ID, payload)
		}
	}
}
