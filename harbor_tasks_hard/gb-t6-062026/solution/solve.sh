#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 58.313,
      "y_mm": 94.694,
      "radius_mm": 5
    },
    {
      "id": "s1",
      "x_mm": 85.188,
      "y_mm": 113.844,
      "radius_mm": 5
    },
    {
      "id": "s2",
      "x_mm": 117.746,
      "y_mm": 78.574,
      "radius_mm": 5.5
    },
    {
      "id": "s3",
      "x_mm": 159.552,
      "y_mm": 111.151,
      "radius_mm": 5.5
    },
    {
      "id": "s4",
      "x_mm": 211.539,
      "y_mm": 96.544,
      "radius_mm": 6
    },
    {
      "id": "output_a",
      "x_mm": 266.661,
      "y_mm": 122.671,
      "radius_mm": 6
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 16,
      "face_width_mm": 10
    },
    {
      "id": "g2",
      "shaft_id": "s1",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 28,
      "face_width_mm": 10
    },
    {
      "id": "g3",
      "shaft_id": "s1",
      "layer": 1,
      "module_mm": 2,
      "teeth": 20,
      "face_width_mm": 11
    },
    {
      "id": "g4",
      "shaft_id": "s2",
      "layer": 1,
      "module_mm": 2,
      "teeth": 28,
      "face_width_mm": 11
    },
    {
      "id": "g5",
      "shaft_id": "s3",
      "layer": 1,
      "module_mm": 2,
      "teeth": 25,
      "face_width_mm": 11
    },
    {
      "id": "g6",
      "shaft_id": "s3",
      "layer": 2,
      "module_mm": 2,
      "teeth": 21,
      "face_width_mm": 12
    },
    {
      "id": "g7",
      "shaft_id": "s4",
      "layer": 2,
      "module_mm": 2,
      "teeth": 33,
      "face_width_mm": 12
    },
    {
      "id": "g8",
      "shaft_id": "output_a",
      "layer": 2,
      "module_mm": 2,
      "teeth": 28,
      "face_width_mm": 12
    }
  ]
}
EOF
