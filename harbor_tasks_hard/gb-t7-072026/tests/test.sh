#!/usr/bin/env bash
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
