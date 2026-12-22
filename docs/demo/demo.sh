#!/usr/bin/env bash
# Regenerates a demo GIF of the README with VHS (https://github.com/charmbracelet/vhs):
# demo.sh [demo|demo-jq], demo by default.
#
# Needs the dev cluster with generated data: make docker-up && make seed
# Uses vhs from the PATH, or from nixpkgs when nix is available.
set -euo pipefail

cd "$(dirname "$0")/../.."

name="${1:-demo}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# without the dev tag, so there is no simulated latency
CGO_ENABLED=0 go build -o "$work/ktea" ./cmd/ktea

# an isolated config, the user's ~/.config/ktea is not used
mkdir -p "$work/config/ktea"
install -m 644 docs/demo/config/config.yaml "$work/config/ktea/config.yaml"
export XDG_CONFIG_HOME="$work/config"
# and the transformations saved during a demo are thrown away with it
export XDG_DATA_HOME="$work/data"
export KTEA_BIN="$work/ktea"

if command -v vhs >/dev/null; then
	vhs=(vhs)
elif command -v nix >/dev/null; then
	vhs=(nix shell nixpkgs#vhs --command vhs)
else
	echo "vhs is required, see https://github.com/charmbracelet/vhs#installation" >&2
	exit 1
fi

echo "Rendering docs/demo/$name.gif"
"${vhs[@]}" "docs/demo/$name.tape"
