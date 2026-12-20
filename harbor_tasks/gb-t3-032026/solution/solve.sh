#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 71.717,
      "y_mm": 80.123,
      "radius_mm": 5
    },
    {
      "id": "compound_1",
      "x_mm": 122.54,
      "y_mm": 84.373,
      "radius_mm": 5
    },
    {
      "id": "compound_2",
      "x_mm": 187.87,
      "y_mm": 103.241,
      "radius_mm": 6
    },
    {
      "id": "output_a",
      "x_mm": 229.147,
      "y_mm": 57.989,
      "radius_mm": 7
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 14,
      "face_width_mm": 8
    },
    {
      "id": "g2",
      "shaft_id": "compound_1",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 54,
      "face_width_mm": 8
    },
    {
      "id": "g3",
      "shaft_id": "compound_1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 16,
      "face_width_mm": 13
    },
    {
      "id": "g4",
      "shaft_id": "compound_2",
      "layer": 1,
      "module_mm": 2,
      "teeth": 52,
      "face_width_mm": 13
    },
    {
      "id": "g5",
      "shaft_id": "compound_2",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 19,
      "face_width_mm": 14
    },
    {
      "id": "g6",
      "shaft_id": "output_a",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 30,
      "face_width_mm": 14
    }
  ]
}
EOF
