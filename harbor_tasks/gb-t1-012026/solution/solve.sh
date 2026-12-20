#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 55.653,
      "y_mm": 55.773,
      "radius_mm": 5
    },
    {
      "id": "output_a",
      "x_mm": 112.82,
      "y_mm": 84.547,
      "radius_mm": 5
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 2,
      "teeth": 17,
      "face_width_mm": 8
    },
    {
      "id": "g2",
      "shaft_id": "output_a",
      "layer": 0,
      "module_mm": 2,
      "teeth": 47,
      "face_width_mm": 8
    }
  ]
}
EOF
