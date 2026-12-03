#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
export FG_WEB_ROOT="${FG_WEB_ROOT:-$root/frontend/dist}"
export FG_MODEL_REPORT="${FG_MODEL_REPORT:-$root/datasets/model-evaluation.json}"
if [ ! -f "$FG_WEB_ROOT/index.html" ]; then
  printf '%s\n' 'Build the frontend with npm ci && npm run build in frontend/.' >&2
  exit 1
fi
if [ "${FG_DATASET_ROOT+x}" != x ]; then
  export FG_DATASET_ROOT="${XDG_DATA_HOME:-$HOME/.local/share}/fraudgraph/uploads"
fi
cd "$root/backend"
exec go run ./cmd/fraudgraph
