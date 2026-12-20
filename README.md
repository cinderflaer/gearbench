# GearBench

**Deterministic 2.5D Mechanical Gearbox & Spatial-Kinematic Synthesis Benchmark for AI Evaluation**

GearBench evaluates frontier AI models and engineering agents on a task where language models systematically struggle yet physical reality provides an exact, un-gameable, microsecond-fast oracle: **synthesizing valid 2.5D involute spur gearboxes from continuous geometric, kinematic, and structural-stress specifications.**

Designed for the **Kaggle & Google DeepMind Benchmark Fund** under **Physical Engineering (*Physical & Industrial Simulation*)** and **Agent Behavior** (iterative diagnostic repair).

---

## Why GearBench?

Software engineering has dozens of executable benchmarks; continuous physical engineering and spatial-mechanical synthesis have almost none. Designing a manufacturable multi-layer gearbox forces a model to solve **five tightly coupled problems simultaneously**:

1. **Continuous Euclidean Geometry (±0.05 mm tolerance):** Meshing is inferred *purely from coordinates* — models cannot submit a fake adjacency graph. Two same-layer, same-module gears mesh if and only if their center distance hits $C = \frac{m(z_1 + z_2)}{2} \pm 0.05\text{ mm}$. Any closer or off-tolerance placement causes a geometric collision.
2. **2.5D Spatial Clearance & Obstacle Routing:** Gear tip circles ($r_a = \frac{m(z+2)}{2}$), shaft bores ($r_f \ge r_{\text{shaft}} + w_{\text{hub}}$), chassis wall clearances, full-height and layer-specific keep-out obstacles, and **bare shafts passing through intermediate layers** must all clear without interference.
3. **Kinematics, Spin Parity & Jamming Prevention:** Every external spur mesh flips rotation sign ($\omega_2 = -\frac{z_1}{z_2}\omega_1$), coaxial compound gears share angular velocity, and closed gear loops with incompatible ratios trigger a physical `KINEMATIC_LOCK` (jammed drivetrain).
4. **Coupled Mechanical Stress (Shigley Lewis Bending + AGMA Velocity Factor):** High gear reductions amplify output torque, which amplifies tangential tooth force $F_t = \frac{1000\,T}{r_p}$. Thin low-module gears fracture under Lewis bending stress $\sigma_b = K_v \frac{F_t}{b \cdot m \cdot Y(z)}$, forcing larger modules or wider face widths on high-torque stages — which directly changes pitch radii and global spatial layout.
5. **Contamination-Proof Procedural Generation:** Every task is synthesized deterministically from `(tier, seed)` via forward spatial-kinematic synthesis, guaranteeing at least one feasible solution exists while **never grading against a single reference answer**. Public dev suites publish specs only; private held-out seeds eliminate benchmark memorization.

---

## Difficulty Taxonomy (Core Tiers 1–5 + Frontier Hard Tiers 6–8)

| Tier | Slug | Layers | Outputs | Obstacles | Core Challenge |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **1** | `single-stage` | 2 | 1 | 0 | Exact pitch center distance, tooth ratio, spin parity |
| **2** | `obstacle-routing` | 2 | 1 | 1–2 | Routing multi-gear trains around obstacles blocking line-of-sight |
| **3** | `compound-reduction` | 3 | 1 | 0–1 | 2.5D coaxial compound shafts, high reduction, Lewis tooth stress sizing |
| **4** | `branched-multi-output` | 3 | 2 | 1–2 | Power splitting across two distinct RPM/direction/torque outputs |
| **5** | `tight-industrial` | 4 | 2–3 | 2–3 (layer-specific) | 0.5% RPM precision, 2.5D layer-hopping obstacles, mass & gear budgets |
| **6** | `labyrinth-corridor` | 3 | 1 | 10–14 (dense) | 5-stage serpentine 2.5D maze, 0.02 mm mesh tol, 0.1% RPM tol, Hertzian pitting limit |
| **7** | `force-balanced-compound` | 4 | 3 | 8–12 (dense) | 3-output compound splitter, 0.05% RPM tol, Hertzian pitting + 2D radial bearing load cap |
| **8** | `frontier-industrial-4out` | 5 | 4 | 12–16 (dense) | 4-output 5-layer industrial gearbox, 0.05% RPM tol, pitting + bearing load + 1.08× mass cap |

---

## Evaluation Modes & Scoring

GearBench evaluates both **pure spatial reasoning** and **agentic engineering debugging**:

- **Single-Shot (`Pass@1`, `--max-turns 1`):** Model receives the `TaskSpec` JSON + physical laws and emits a candidate `Design` JSON.
- **Iterative Engineering Loop (`Repair@K`, `--max-turns 5`):** On failure, GearBench returns structured physical diagnostics (exact collision coordinates, mesh center-distance error in mm, locked kinematic cycle, per-gear Lewis safety factor, RPM error %) and measures whether the agent can converge to a feasible design.

### 0–100 Granular Score with Hard Feasibility Gate

- **Infeasible designs cap at `70.0` (never conflated with passing designs):**
  - Geometry & Clearance: `0–25`
  - Kinematics & Output Accuracy: `0–25`
  - Lewis Stress & Torque Margin: `0–20`
- **Feasible designs (`error_count == 0`) unlock `85.0–100.0`:**
  - Hard Feasibility Gate: `+15`
  - Steel Mass Efficiency Bonus (`refMass / actualMass`, capped at `1.25×`): `0–15` (beats reference mass → up to `100.0`).

---

## Calibration Baselines

Measured on the deterministic `seed=2026` 50-task suite (`5 tiers × 10 tasks`, `go run ./cmd/gearbench baseline --base-seed 2026 --per-tier 10`):

| Solver | Overall `Pass@1` | Mean Score | T1 | T2 | T3 | T4 | T5 |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `naive-inline` | **0.0%** | 18.50 | 0% | 0% | 0% | 0% | 0% |
| `direct-pair-search` (analytical 2/3-gear) | **20.0%** | 34.08 | 100% | 0% | 0% | 0% | 0% |
| `reference-oracle` (synthesized upper bound) | **100.0%** | 97.00 | 100% | 100% | 100% | 100% | 100% |

Measured on the deterministic `seed=2026` **Frontier Hard** 15-task suite (`Tiers 6–8 × 5 tasks`, `go run ./cmd/gearbench baseline --base-seed 2026 --per-tier 5 --hard`):

| Solver | Overall `Pass@1` | Mean Score | T6 | T7 | T8 |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `naive-inline` | **0.0%** | 14.78 | 0% | 0% | 0% |
| `direct-pair-search` (analytical 2/3-gear) | **0.0%** | 14.78 | 0% | 0% | 0% |
| `reference-oracle` (synthesized upper bound) | **100.0%** | 97.00 | 100% | 100% | 100% |

---

## Quick Start

GearBench is pure Go (zero external dependencies) with a reproducible Nix devShell:

```bash
# Enter reproducible dev environment
nix develop

# Run full test suite with race detector
go test -race ./...

# Run calibration baselines across 50 procedural tasks
go run ./cmd/gearbench baseline --base-seed 2026 --per-tier 10

# Generate a single Tier 5 task + diagnostic CAD SVG blueprint
go run ./cmd/gearbench generate --tier 5 --seed 42 \
  --out-spec task.json --out-ref ref.json --svg preview.svg

# Verify any candidate design JSON and render collision/stress highlights to SVG
go run ./cmd/gearbench verify --spec task.json --design candidate.json --svg audit.svg

# Generate a clean public evaluation suite (specs only, no leaked reference solutions)
go run ./cmd/gearbench suite --base-seed 2026 --per-tier 10 --out-dir datasets/v1

# Evaluate an OpenAI-compatible LLM endpoint (single-shot or 5-turn agentic repair)
OPENAI_API_KEY=... go run ./cmd/gearbench eval \
  --suite-dir datasets/v1 \
  --base-url https://api.openai.com/v1 \
  --model gpt-4.1 \
  --max-turns 5 \
  --out report.json \
  --svg-dir rendered_svgs/

# Export a Harbor-compatible benchmark bundle (with oracle solve.sh scripts)
go run ./cmd/gearbench harbor --base-seed 2026 --per-tier 1 --out-dir harbor_tasks --include-oracle

# Generate Frontier Hard Tiers 6–8 dataset, Harbor bundle, and baselines
go run ./cmd/gearbench suite --base-seed 2026 --per-tier 5 --out-dir datasets/v1_hard --hard
go run ./cmd/gearbench harbor --base-seed 2026 --per-tier 1 --out-dir harbor_tasks_hard --include-oracle --hard
go run ./cmd/gearbench baseline --base-seed 2026 --per-tier 5 --hard
```

---

## Harbor Format & Kaggle Benchmarks

GearBench ships a first-class [Harbor](https://harborframework.com/) benchmark exporter (`internal/harbor` / `gearbench harbor`) so every procedural task runs directly in Harbor and Kaggle Benchmarks evaluation harnesses.

A pre-generated 5-task sample bundle (1 task per tier, `seed=2026`) is committed under [`harbor_tasks/`](harbor_tasks/) with `dataset.json`, `Dockerfile.base`, per-task `task.toml`, `instruction.md`, `environment/`, immutable `tests/spec.json` + `tests/test.sh` (emitting `reward.txt` and granular `reward.json`), and verified `solution/solve.sh` oracles:

```bash
# Validate the committed 5-task Harbor bundle with the reference oracle
harbor run -p harbor_tasks -a oracle

# Export a custom Harbor suite (single-shot or agentic mode)
go run ./cmd/gearbench harbor \
  --base-seed 2026 \
  --per-tier 10 \
  --mode agent \
  --out-dir harbor_suite \
  --include-oracle
```

---

## Architecture

- `internal/schema`: Canonical `TaskSpec`, `Design`, `EvalResult`, and `Diagnostic` types.
- `internal/physics`: Deterministic 2.5D geometry/clearance checker, purely geometric mesh detector, BFS signed kinematics & lock detector, backward power-flow + Shigley Lewis bending stress + AGMA $K_v$ + steel mass calculator.
- `internal/generator`: Seeded forward spatial-kinematic task synthesizer across Tiers 1–5 with self-verification and adversarial line-of-sight obstacle placement.
- `internal/render`: Dark CAD SVG blueprint visualizer (color-coded layers, pitch/tip/root circles, tooth ticks, mesh contact dots, red collision/stress highlights, telemetry sidebar).
- `internal/solver`: Calibration baselines (`naive-inline`, `direct-pair-search`).
- `internal/eval`: Prompt builder, structured diagnostic feedback generator, JSON extractor, OpenAI-compatible HTTP client, multi-turn runner, and suite aggregator.
- `internal/harbor`: Harbor benchmark format exporter (`task.toml`, `instruction.md`, `environment/`, `tests/`, `solution/solve.sh`, `dataset.json`, `Dockerfile.base`).
- `cmd/gearbench`: Standalone CLI (`generate`, `suite`, `verify`, `baseline`, `eval`, `prompt`, `harbor`).

See [BENCHMARK_SPEC.md](BENCHMARK_SPEC.md) for the formal mathematical specification of every constraint, equation, and diagnostic code.
