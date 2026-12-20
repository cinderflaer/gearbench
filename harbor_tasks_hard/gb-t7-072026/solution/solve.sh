#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 60.659,
      "y_mm": 140.929,
      "radius_mm": 5
    },
    {
      "id": "splitter",
      "x_mm": 115.805,
      "y_mm": 131.189,
      "radius_mm": 6
    },
    {
      "id": "branch_a1",
      "x_mm": 143.681,
      "y_mm": 163.93,
      "radius_mm": 6
    },
    {
      "id": "output_a",
      "x_mm": 197.413,
      "y_mm": 182.954,
      "radius_mm": 6
    },
    {
      "id": "branch_b1",
      "x_mm": 146.646,
      "y_mm": 94.408,
      "radius_mm": 6
    },
    {
      "id": "output_b",
      "x_mm": 202.593,
      "y_mm": 109.703,
      "radius_mm": 6
    },
    {
      "id": "output_c",
      "x_mm": 155.019,
      "y_mm": 148.831,
      "radius_mm": 5.5
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 2,
      "teeth": 19,
      "face_width_mm": 13
    },
    {
      "id": "g2",
      "shaft_id": "splitter",
      "layer": 0,
      "module_mm": 2,
      "teeth": 37,
      "face_width_mm": 13
    },
    {
      "id": "g3",
      "shaft_id": "splitter",
      "layer": 1,
      "module_mm": 2,
      "teeth": 17,
      "face_width_mm": 13
    },
    {
      "id": "g4",
      "shaft_id": "branch_a1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 26,
      "face_width_mm": 13
    },
    {
      "id": "g5",
      "shaft_id": "output_a",
      "layer": 1,
      "module_mm": 2,
      "teeth": 31,
      "face_width_mm": 13
    },
    {
      "id": "g6",
      "shaft_id": "splitter",
      "layer": 2,
      "module_mm": 2,
      "teeth": 20,
      "face_width_mm": 14
    },
    {
      "id": "g7",
      "shaft_id": "branch_b1",
      "layer": 2,
      "module_mm": 2,
      "teeth": 28,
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
      "shaft_id": "splitter",
      "layer": 3,
      "module_mm": 2,
      "teeth": 23,
      "face_width_mm": 12
    },
    {
      "id": "g10",
      "shaft_id": "output_c",
      "layer": 3,
      "module_mm": 2,
      "teeth": 20,
      "face_width_mm": 12
    }
  ]
}
EOF
