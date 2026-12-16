#!/bin/sh
set -u
cd "$(dirname "$0")/.."

logs=$(mktemp -d "${TMPDIR:-/tmp}/scv-gate.XXXXXX")
e2e_parallel=${SCV_GATE_E2E_PARALLEL:-4}
unit_packages=${SCV_GATE_UNIT_PACKAGES:-6}
names=""
pids=""

start() {
  name=$1
  shift
  names="$names $name"
  (
    began=$(date +%s)
    "$@" >"$logs/$name.log" 2>&1
    code=$?
    echo "$(($(date +%s) - began))" >"$logs/$name.seconds"
    exit "$code"
  ) &
  pids="$pids $!"
}

checks() {
  unformatted=$(gofmt -l .)
  if [ -n "$unformatted" ]; then
    echo "gofmt needs to run on:" >&2
    echo "$unformatted" >&2
    return 1
  fi
  go vet ./... || return 1
  node scripts/skills-catalogue.mjs --check || return 1
  node tools/scv-docs/build.mjs --check
}

units() {
  go test -count=1 -race -p "$unit_packages" -timeout 1200s $(go list ./... | grep -v '/internal/e2e$')
}

e2e() {
  go test -count=1 -race -parallel "$e2e_parallel" -timeout 1200s ./internal/e2e/
}

frontend() {
  if [ -d frontend/node_modules ]; then
    (cd frontend && npm run check --silent)
  elif [ "${SCV_GATE_SKIP_FRONTEND:-}" = "1" ]; then
    echo "SKIPPING the frontend check (SCV_GATE_SKIP_FRONTEND=1)" >&2
  else
    echo "frontend/node_modules is missing, so the frontend check cannot run." >&2
    echo "Run: cd frontend && npm ci   (or link an existing frontend/node_modules)" >&2
    echo "To skip it on purpose: SCV_GATE_SKIP_FRONTEND=1 ./scripts/gate.sh" >&2
    return 1
  fi
}

failed=""

settle() {
  set -- $pids
  for name in $names; do
    pid=$1
    shift
    if wait "$pid"; then
      status=ok
    else
      status=FAILED
      failed="$failed $name"
    fi
    echo "gate: $name $status in $(cat "$logs/$name.seconds" 2>/dev/null || echo '?') s (log $logs/$name.log)"
  done
  names=""
  pids=""
}

started=$(date +%s)
start checks checks
start units units
start frontend frontend
settle
if [ "${SCV_SKIP_JDK_TESTS:-}" = "1" ]; then
  echo "SKIPPING the WailsRoutes check of the phone app (SCV_SKIP_JDK_TESTS=1)" >&2
fi
if [ "${SCV_GATE_FAST:-}" = "1" ]; then
  echo "SCV_GATE_FAST=1: the end-to-end tests (internal/e2e) are SKIPPED. This is not the full gate." >&2
else
  start e2e e2e
  settle
fi

for name in $failed; do
  echo "----- $name (last 60 lines) -----" >&2
  tail -n 60 "$logs/$name.log" >&2
done

echo "gate: finished in $(($(date +%s) - started)) s"
if [ -n "$failed" ]; then
  echo "gate: FAILED:$failed" >&2
  exit 1
fi
if [ "${SCV_GATE_FAST:-}" = "1" ]; then
  echo "gate: FAST mode passed. The end-to-end tests did NOT run." >&2
  exit 0
fi
echo "gate: passed"
