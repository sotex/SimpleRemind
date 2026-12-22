#!/usr/bin/env bash
# Build and package SimpleRemind for its desktop targets.
#
# Usage:
#   scripts/build.sh                  # all configured targets (Windows, macOS, Linux)
#   scripts/build.sh windows_x64      # one target
#   scripts/build.sh win mac          # shorthand names
#   scripts/build.sh --fast           # skip tests and checks
#   scripts/build.sh --no-installers  # bare packages, no installer packaging
#   scripts/build.sh --clean          # remove dist/ first
#
# Targets understood by `go tool nsgo build`: windows_x64, windows_arm64,
# macos_arm64, macos_x64, macos_universal, linux_x64, linux_arm64.
# Windows and Linux packages build on any host; macOS needs a Mac
# (codesign comes from Xcode).

set -euo pipefail

cd "$(dirname "$0")/.."

TARGETS=()
FAST=0
INSTALLERS=()
CLEAN=0

shorthand() {
	case "$1" in
	win|windows) echo "windows_x64" ;;
	mac|darwin|macos) echo "macos_arm64" ;;
	mac-intel) echo "macos_x64" ;;
	universal) echo "macos_universal" ;;
	linux|lin) echo "linux_x64" ;;
	linux-arm) echo "linux_arm64" ;;
	all) echo "all" ;;
	*) echo "$1" ;;
	esac
}

while [ $# -gt 0 ]; do
	case "$1" in
	--fast|-f) FAST=1 ;;
	--no-installers) INSTALLERS=(-installers=false) ;;
	--clean) CLEAN=1 ;;
	-h|--help) sed -n '2,16p' "$0"; exit 0 ;;
	*) TARGETS+=("$(shorthand "$1")") ;;
	esac
	shift
done

if [ "$CLEAN" = 1 ]; then
	echo "==> Removing dist/"
	rm -rf dist
fi

if [ "$FAST" != 1 ]; then
	echo "==> go test ./..."
	go test ./...

	echo "==> go vet ./..."
	go vet ./...

	echo "==> go tool nsgo check"
	go tool nsgo check
fi

echo "==> Building ${TARGETS[*]:-all configured targets}"
if [ ${#TARGETS[@]} -eq 0 ]; then
	go tool nsgo build "${INSTALLERS[@]}"
else
	go tool nsgo build "${INSTALLERS[@]}" -target "$(IFS=,; echo "${TARGETS[*]}")"
fi

echo
echo "==> Artifacts:"
ls -la dist/releases/ 2>/dev/null || echo "    (none — see dist/)"
echo
echo "Done. Installers are in dist/releases/, unpacked apps in dist/."
