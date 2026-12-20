#!/usr/bin/env bash
set -euo pipefail

DESIGN_PATH="${DESIGN_PATH:-/workspace/design.json}"
mkdir -p "$(dirname "$DESIGN_PATH")"

cat <<'EOF' > "$DESIGN_PATH"
{
  "shafts": [
    {
      "id": "input",
      "x_mm": 56.802,
      "y_mm": 95.857,
      "radius_mm": 5
    },
    {
      "id": "idler_1",
      "x_mm": 78.614,
      "y_mm": 133.493,
      "radius_mm": 5
    },
    {
      "id": "idler_2",
      "x_mm": 126.612,
      "y_mm": 133.096,
      "radius_mm": 5
    },
    {
      "id": "output_a",
      "x_mm": 151.435,
      "y_mm": 100.151,
      "radius_mm": 5
    }
  ],
  "gears": [
    {
      "id": "g1",
      "shaft_id": "input",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 23,
      "face_width_mm": 9
    },
    {
      "id": "g2",
      "shaft_id": "idler_1",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 35,
      "face_width_mm": 9
    },
    {
      "id": "g3",
      "shaft_id": "idler_2",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 29,
      "face_width_mm": 9
    },
    {
      "id": "g4",
      "shaft_id": "output_a",
      "layer": 0,
      "module_mm": 1.5,
      "teeth": 26,
      "face_width_mm": 9
    }
  ]
}
EOF
