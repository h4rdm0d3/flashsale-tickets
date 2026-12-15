#!/usr/bin/env bash
# Install the service's chart (chart/) as the lab does: helm upgrade
# --install with the lab's platform values, and no hooks.
#
#   ./install.sh template [VALUES]   render it, without a cluster
#   ./install.sh [VALUES]            install it as release "solution" in
#                                    kubectl's current namespace, and wait
#
# VALUES: the platform values, by default $PLATFORM_VALUES (set in the
# lab's console), else platform.example.yaml (placeholders: what the
# flash-sale lab gives). In the lab's console, `deploy` runs the same
# install, with a rollback if it never becomes ready.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RELEASE=solution
# How long the new version gets to become ready.
TIMEOUT="${TIMEOUT:-120s}"

mode=install
if [ "${1:-}" = template ]; then
	mode=template
	shift
fi
values="${1:-${PLATFORM_VALUES:-$ROOT/platform.example.yaml}}"
[ -f "$values" ] || { echo "install.sh: no platform values at $values" >&2; exit 1; }

if [ "$mode" = template ]; then
	exec helm template "$RELEASE" "$ROOT/chart" -f "$values"
fi
exec helm upgrade --install "$RELEASE" "$ROOT/chart" -f "$values" --no-hooks --wait --timeout "$TIMEOUT"
