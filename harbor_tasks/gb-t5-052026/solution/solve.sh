#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 59.563,
      "y_mm": 152.899,
      "radius_mm": 5
    },
    {
      "id": "main_counter",
      "x_mm": 112.215,
      "y_mm": 146.833,
      "radius_mm": 6
    },
    {
      "id": "stage_a1",
      "x_mm": 150.035,
      "y_mm": 190.807,
      "radius_mm": 6
    },
    {
      "id": "output_a",
      "x_mm": 205.331,
      "y_mm": 210.655,
      "radius_mm": 6.5
    },
    {
      "id": "stage_b1",
      "x_mm": 163.856,
      "y_mm": 127.907,
      "radius_mm": 5.5
    },
    {
      "id": "output_b",
      "x_mm": 224.656,
      "y_mm": 113.43,
      "radius_mm": 6
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 2,
      "teeth": 17,
      "face_width_mm": 12
    },
    {
      "id": "g2",
      "shaft_id": "main_counter",
      "layer": 0,
      "module_mm": 2,
      "teeth": 36,
      "face_width_mm": 12
    },
    {
      "id": "g3",
      "shaft_id": "main_counter",
      "layer": 1,
      "module_mm": 2,
      "teeth": 16,
      "face_width_mm": 12
    },
    {
      "id": "g4",
      "shaft_id": "stage_a1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 42,
      "face_width_mm": 12
    },
    {
      "id": "g5",
      "shaft_id": "stage_a1",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 17,
      "face_width_mm": 14
    },
    {
      "id": "g6",
      "shaft_id": "output_a",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 30,
      "face_width_mm": 14
    },
    {
      "id": "g7",
      "shaft_id": "main_counter",
      "layer": 2,
      "module_mm": 2,
      "teeth": 22,
      "face_width_mm": 12
    },
    {
      "id": "g8",
      "shaft_id": "stage_b1",
      "layer": 2,
      "module_mm": 2,
      "teeth": 33,
      "face_width_mm": 12
    },
    {
      "id": "g9",
      "shaft_id": "stage_b1",
      "layer": 3,
      "module_mm": 2.5,
      "teeth": 16,
      "face_width_mm": 13
    },
    {
      "id": "g10",
      "shaft_id": "output_b",
      "layer": 3,
      "module_mm": 2.5,
      "teeth": 34,
      "face_width_mm": 13
    }
  ]
}
EOF
