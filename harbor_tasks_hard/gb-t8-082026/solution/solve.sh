#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 59.947,
      "y_mm": 167.946,
      "radius_mm": 5.5
    },
    {
      "id": "main_counter",
      "x_mm": 115.409,
      "y_mm": 160.203,
      "radius_mm": 6.5
    },
    {
      "id": "stage_a1",
      "x_mm": 147.544,
      "y_mm": 194.5,
      "radius_mm": 6
    },
    {
      "id": "output_a",
      "x_mm": 209.535,
      "y_mm": 210.409,
      "radius_mm": 6.5
    },
    {
      "id": "stage_b1",
      "x_mm": 141.662,
      "y_mm": 111.873,
      "radius_mm": 6
    },
    {
      "id": "output_b",
      "x_mm": 203.969,
      "y_mm": 97.251,
      "radius_mm": 6.5
    },
    {
      "id": "output_c",
      "x_mm": 152.907,
      "y_mm": 160.568,
      "radius_mm": 5.5
    },
    {
      "id": "output_d",
      "x_mm": 202.704,
      "y_mm": 116.912,
      "radius_mm": 6.5
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 2,
      "teeth": 20,
      "face_width_mm": 14
    },
    {
      "id": "g2",
      "shaft_id": "main_counter",
      "layer": 0,
      "module_mm": 2,
      "teeth": 36,
      "face_width_mm": 14
    },
    {
      "id": "g3",
      "shaft_id": "main_counter",
      "layer": 1,
      "module_mm": 2,
      "teeth": 16,
      "face_width_mm": 14
    },
    {
      "id": "g4",
      "shaft_id": "stage_a1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 31,
      "face_width_mm": 14
    },
    {
      "id": "g5",
      "shaft_id": "output_a",
      "layer": 1,
      "module_mm": 2,
      "teeth": 33,
      "face_width_mm": 14
    },
    {
      "id": "g6",
      "shaft_id": "main_counter",
      "layer": 2,
      "module_mm": 2,
      "teeth": 21,
      "face_width_mm": 14
    },
    {
      "id": "g7",
      "shaft_id": "stage_b1",
      "layer": 2,
      "module_mm": 2,
      "teeth": 34,
      "face_width_mm": 14
    },
    {
      "id": "g8",
      "shaft_id": "output_b",
      "layer": 2,
      "module_mm": 2,
      "teeth": 30,
      "face_width_mm": 14
    },
    {
      "id": "g9",
      "shaft_id": "main_counter",
      "layer": 3,
      "module_mm": 1.5,
      "teeth": 30,
      "face_width_mm": 12
    },
    {
      "id": "g10",
      "shaft_id": "output_c",
      "layer": 3,
      "module_mm": 1.5,
      "teeth": 20,
      "face_width_mm": 12
    },
    {
      "id": "g11",
      "shaft_id": "stage_b1",
      "layer": 4,
      "module_mm": 2.5,
      "teeth": 20,
      "face_width_mm": 14
    },
    {
      "id": "g12",
      "shaft_id": "output_d",
      "layer": 4,
      "module_mm": 2.5,
      "teeth": 29,
      "face_width_mm": 14
    }
  ]
}
EOF
