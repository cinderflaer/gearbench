#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 67.672,
      "y_mm": 142.356,
      "radius_mm": 5
    },
    {
      "id": "splitter",
      "x_mm": 117.057,
      "y_mm": 134.535,
      "radius_mm": 6
    },
    {
      "id": "branch_a1",
      "x_mm": 164.089,
      "y_mm": 158.969,
      "radius_mm": 5.5
    },
    {
      "id": "output_a",
      "x_mm": 224.951,
      "y_mm": 130.954,
      "radius_mm": 5.5
    },
    {
      "id": "output_b",
      "x_mm": 161.008,
      "y_mm": 81.669,
      "radius_mm": 6
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 2,
      "teeth": 19,
      "face_width_mm": 11
    },
    {
      "id": "g2",
      "shaft_id": "splitter",
      "layer": 0,
      "module_mm": 2,
      "teeth": 31,
      "face_width_mm": 11
    },
    {
      "id": "g3",
      "shaft_id": "splitter",
      "layer": 1,
      "module_mm": 2,
      "teeth": 17,
      "face_width_mm": 11
    },
    {
      "id": "g4",
      "shaft_id": "branch_a1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 36,
      "face_width_mm": 11
    },
    {
      "id": "g5",
      "shaft_id": "output_a",
      "layer": 1,
      "module_mm": 2,
      "teeth": 31,
      "face_width_mm": 11
    },
    {
      "id": "g6",
      "shaft_id": "splitter",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 20,
      "face_width_mm": 13
    },
    {
      "id": "g7",
      "shaft_id": "output_b",
      "layer": 2,
      "module_mm": 2.5,
      "teeth": 35,
      "face_width_mm": 13
    }
  ]
}
EOF
