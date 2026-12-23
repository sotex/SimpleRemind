#!/usr/bin/env bash
# Build, sign and package SimpleRemind for its desktop targets.
#
# Usage:
#   scripts/build.sh                  # all configured targets, auto-signed
#   scripts/build.sh windows_x64      # one target
#   scripts/build.sh win mac          # shorthand names
#   scripts/build.sh --fast           # skip tests and checks
#   scripts/build.sh --no-installers  # bare packages, no installer packaging
#   scripts/build.sh --clean          # remove dist/ first
#   scripts/build.sh --output dist/diag-win  # custom output directory
#
# Signing (Windows) happens automatically after the build:
#   1. --certificate <file>, $SIGN_CERTIFICATE, or certs/signing.pfx
#      -> Authenticode signing with NSGo's built-in signer (pure Go, RFC 3161
#         timestamped by default). Password: $SIGN_CERTIFICATE_PASSWORD
#         (or $NSGO_CERTIFICATE_PASSWORD).
#   2. --sign-command or $SIGN_COMMAND
#      -> external signer, %1 standing for the file path (Azure Trusted
#         Signing, signtool with a hardware token, etc.).
#   3. No certificate configured
#      -> local self-signed dev certificate via tools/devsign (certs/dev-selfsigned.pfx),
#         so every build is genuinely signed; it is NOT trusted by SmartScreen.
#   --no-sign skips signing; --require-sign fails without a real certificate.
#
# Targets understood by `go tool nsgo build`: windows_x64, windows_arm64,
# macos_arm64, macos_x64, macos_universal, linux_x64, linux_arm64.
# macOS packages are signed by Xcode's codesign on a Mac; Linux is unsigned.

set -euo pipefail

cd "$(dirname "$0")/.."

TARGETS=()
FAST=0
INSTALLERS=()
CLEAN=0
OUTPUT=""
CERT="${SIGN_CERTIFICATE:-}"
COMMAND="${SIGN_COMMAND:-}"
STAMP="${SIGN_TIMESTAMP_URL:-}"
NO_SIGN=0
REQUIRE_SIGN=0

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
	--no-sign) NO_SIGN=1 ;;
	--require-sign) REQUIRE_SIGN=1 ;;
	--output) shift; OUTPUT="${1:?--output needs a path}" ;;
	--certificate) shift; CERT="${1:?--certificate needs a path}" ;;
	--sign-command) shift; COMMAND="${1:?--sign-command needs a command}" ;;
	--timestamp-url) shift; STAMP="${1:?--timestamp-url needs a URL}" ;;
	-h|--help) sed -n '2,33p' "$0"; exit 0 ;;
	*) TARGETS+=("$(shorthand "$1")") ;;
	esac
	shift
done

if [ -z "$CERT" ] && [ -f certs/signing.pfx ]; then
	CERT="certs/signing.pfx"
fi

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

# NSGo rejects signing options unless a Windows target is being built.
if [ ${#TARGETS[@]} -eq 0 ]; then
	EFFECTIVE="$(sed -n 's/^[[:space:]]*targets:[[:space:]]*\[\(.*\)\].*/\1/p' nsgo.yaml | tr ',' '\n' | tr -d '[] ')"
else
	EFFECTIVE="$(printf '%s\n' "${TARGETS[@]}")"
fi
HAS_WINDOWS=0
while IFS= read -r t; do
	case "$t" in
	all|windows_*) HAS_WINDOWS=1 ;;
	esac
done <<< "$EFFECTIVE"

BUILD_ARGS=("${INSTALLERS[@]}")
if [ ${#TARGETS[@]} -gt 0 ]; then
	BUILD_ARGS+=(-target "$(IFS=,; echo "${TARGETS[*]}")")
fi
if [ -n "$OUTPUT" ]; then
	BUILD_ARGS+=(-output "$OUTPUT")
fi

SIGN_MODE="none"
if [ "$HAS_WINDOWS" = 1 ] && [ "$NO_SIGN" != 1 ]; then
	if [ -n "$COMMAND" ] && [ -n "$CERT" ]; then
		echo "Set either a certificate or SIGN_COMMAND, not both." >&2
		exit 1
	elif [ -n "$COMMAND" ]; then
		BUILD_ARGS+=(-sign-command "$COMMAND")
		SIGN_MODE="custom command"
	elif [ -n "$CERT" ]; then
		if [ ! -f "$CERT" ]; then
			echo "Certificate not found: $CERT" >&2
			exit 1
		fi
		if [ -n "${SIGN_CERTIFICATE_PASSWORD:-}" ] && [ -z "${NSGO_CERTIFICATE_PASSWORD:-}" ]; then
			export NSGO_CERTIFICATE_PASSWORD="$SIGN_CERTIFICATE_PASSWORD"
		fi
		if command -v cygpath >/dev/null 2>&1; then
			CERT="$(cygpath -w "$CERT")"
		fi
		BUILD_ARGS+=(-certificate "$CERT")
		if [ -n "$STAMP" ]; then
			BUILD_ARGS+=(-timestamp-url "$STAMP")
		fi
		SIGN_MODE="certificate $CERT"
	elif [ "$REQUIRE_SIGN" = 1 ]; then
		echo "No signing certificate: set SIGN_CERTIFICATE (or place certs/signing.pfx), or set SIGN_COMMAND." >&2
		exit 1
	else
		DEV_CERT="certs/dev-selfsigned.pfx"
		go run ./tools/devsign -init "$DEV_CERT"
		export NSGO_CERTIFICATE_PASSWORD="simpleremind-dev"
		if command -v cygpath >/dev/null 2>&1; then
			DEV_CERT="$(cygpath -w "$DEV_CERT")"
		fi
		BUILD_ARGS+=(-certificate "$DEV_CERT" -timestamp-url none)
		SIGN_MODE="local self-signed dev certificate ($DEV_CERT; NOT trusted by SmartScreen)"
	fi
fi

echo "==> Building ${TARGETS[*]:-all configured targets}"
echo "==> Windows signing: $SIGN_MODE"
go tool nsgo build "${BUILD_ARGS[@]}"

if [ "$SIGN_MODE" != "none" ]; then
	VERSION="$(sed -n 's/^version:[[:space:]]*//p' nsgo.yaml | head -n 1)"
	EXE="${OUTPUT:-dist}/SimpleRemind-${VERSION}-windows_x64/SimpleRemind.exe"
	if [ -f "$EXE" ]; then
		go run ./tools/devsign -verify "$EXE"
	fi
fi

echo
echo "==> Artifacts:"
ls -la dist/releases/ 2>/dev/null || echo "    (none — see dist/)"
echo
echo "Done. Installers are in dist/releases/, unpacked apps in dist/."
