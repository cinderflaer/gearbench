# GearBench — Kaggle Benchmarks Python SDK Wrapper

This directory wraps GearBench's deterministic Go physics verifier (`gearbench`) in official [`kaggle-benchmarks`](https://pypi.org/project/kaggle-benchmarks/) `@kbench.task` definitions for local calibration against the Kaggle Model Proxy and publishing to Kaggle Benchmarks.

## Prerequisites

- Reproducible Nix environment (`nix develop` from repository root provides `go`, `python3`, `uv`, and `LD_LIBRARY_PATH` for manylinux wheels).
- Kaggle API access token configured at `~/.kaggle/access_token` (`chmod 600`).
  **Never commit `.env`, `.env.*`, `access_token`, or `kaggle.json` to git.**

## Setup & Authentication

```bash
# 1. Enter reproducible devShell from repo root
nix develop

# 2. Install Python dependencies (kaggle + kaggle-benchmarks)
cd kaggle
uv sync

# 3. Initialize local Kaggle Benchmarks Model Proxy credentials (.env is gitignored)
uv run kaggle benchmarks init -y

# 4. Verify Model Proxy spend quota and available models
uv run kaggle benchmarks quota
uv run kaggle benchmarks tasks models
```

## Local Calibration (Using Kaggle Model Proxy)

Run a single Tier 6–8 Frontier Hard task locally through the Kaggle Model Proxy without using personal provider keys:

```bash
uv run python -c '
import kaggle_benchmarks as kbench
from gearbench_task import gearbench_single_task

run = gearbench_single_task.run(
    kbench.llm,
    spec_path="../datasets/v1_hard/specs/gb-t6-062026.json",
)
print("Result:", run.result, "Passed:", run.passed)
'
```

Or run the full 15-task Frontier Hard suite (`Tiers 6–8`):

```bash
uv run python -c '
import kaggle_benchmarks as kbench
from gearbench_task import gearbench_hard_suite

run = gearbench_hard_suite.run(kbench.llm)
print("Hard Suite Mean Score:", run.result)
'
```

## Pushing Tasks to Kaggle Benchmarks

```bash
uv run kaggle benchmarks tasks push gearbench_task.py
```
