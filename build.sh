#!/usr/bin/env sh
# Builds the single stockdash binary with the frontend embedded.
#
#   ./build.sh          build bin/stockdash
#   ./build.sh --test   run backend and frontend tests first
#
# Set OUT to change the output path. Windows: use build.ps1.
set -eu

root=$(cd "$(dirname "$0")" && pwd)
ext=
case $(uname -s) in MINGW* | MSYS* | CYGWIN*) ext=.exe ;; esac # Git Bash on Windows
out=${OUT:-"$root/bin/stockdash$ext"}
case $out in /*) ;; *) out="$PWD/$out" ;; esac

run_tests=false
for arg in "$@"; do
  case $arg in
    --test) run_tests=true ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done

for tool in go npm; do
  command -v "$tool" >/dev/null 2>&1 || { echo "$tool not found on PATH" >&2; exit 1; }
done

step() { printf '==> %s\n' "$1"; }

if [ ! -d "$root/frontend/node_modules" ]; then
  step 'Install frontend dependencies'
  (cd "$root/frontend" && npm ci --no-audit --no-fund)
fi

if [ "$run_tests" = true ]; then
  step 'Backend tests'
  (cd "$root/backend" && go test ./...)
  step 'Frontend tests'
  (cd "$root/frontend" && npm test)
fi

step 'Build frontend'
(cd "$root/frontend" && npm run build)

step 'Build server'
(cd "$root/backend" && go build -trimpath -ldflags '-s -w' -o "$out" ./cmd/server)

step "Built $out"
echo '    Run it, then open http://127.0.0.1:8080'
