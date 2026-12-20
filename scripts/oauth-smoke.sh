#!/usr/bin/env bash
# Smoke-test Goth OAuth cookie attributes + provider routes.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

PORT="${PORT:-15002}"
BIN="${BIN:-./bin/magic-oauth-test}"

if [[ ! -x "$BIN" ]]; then
  echo "Building $BIN..."
  go build -o "$BIN" ./cmd/magic
fi

# Kill anything already on PORT
if lsof -tiTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  kill "$(lsof -tiTCP:"$PORT" -sTCP:LISTEN)" || true
  sleep 1
fi

TMP="$(mktemp -d)"
trap 'kill "$API_PID" 2>/dev/null || true; rm -rf "$TMP"' EXIT

# Simulate production HTTPS cookie flags without needing real TLS.
export PORT="$PORT"
export ENVIRONMENT=production
export GOTH_SESSION_KEY="${GOTH_SESSION_KEY:-TZLqaUvEiWXPCar94XZ/ZSAP3uR5SFrEPJKR+ndOWmY=}"
export GOOGLE_CLIENT_ID="${GOOGLE_CLIENT_ID:-test-google-client}"
export GOOGLE_CLIENT_SECRET="${GOOGLE_CLIENT_SECRET:-test-google-secret}"
export GOOGLE_CALLBACK_URL="http://127.0.0.1:${PORT}/api/auth/google/callback"
export FACEBOOK_CLIENT_ID="${FACEBOOK_CLIENT_ID:-test-facebook-client}"
export FACEBOOK_CLIENT_SECRET="${FACEBOOK_CLIENT_SECRET:-test-facebook-secret}"
export FACEBOOK_CALLBACK_URL="http://127.0.0.1:${PORT}/api/auth/facebook/callback"
export FRONTEND_URL="http://127.0.0.1:3000"
export MAGIC_CUSTOMER_SECRET="${MAGIC_CUSTOMER_SECRET:-LFY8cKN57RWFsxfyGQQkX0qebs3vF68aX2lMrDnliVvVpa+qsPBd1QYvP9tavTwX}"

# Prefer real .env DB settings if present so the app can boot.
if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
  export PORT ENVIRONMENT GOTH_SESSION_KEY
  export GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET GOOGLE_CALLBACK_URL
  export FACEBOOK_CLIENT_ID FACEBOOK_CLIENT_SECRET FACEBOOK_CALLBACK_URL
  export FRONTEND_URL
fi

# Force the values we care about for this smoke test (after sourcing .env).
export PORT="$PORT"
export ENVIRONMENT=production
export GOOGLE_CALLBACK_URL="http://127.0.0.1:${PORT}/api/auth/google/callback"
export FACEBOOK_CLIENT_ID="${FACEBOOK_CLIENT_ID:-test-facebook-client}"
export FACEBOOK_CLIENT_SECRET="${FACEBOOK_CLIENT_SECRET:-test-facebook-secret}"
export FACEBOOK_CALLBACK_URL="http://127.0.0.1:${PORT}/api/auth/facebook/callback"

echo "Starting API on :$PORT (ENVIRONMENT=$ENVIRONMENT)..."
"$BIN" >"$TMP/api.log" 2>&1 &
API_PID=$!

for i in $(seq 1 60); do
  if curl -sf "http://127.0.0.1:${PORT}/health" >/dev/null 2>&1 \
    || curl -sf "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1 \
    || curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:${PORT}/api/auth/google" | grep -Eq '30[127]'; then
    break
  fi
  if ! kill -0 "$API_PID" 2>/dev/null; then
    echo "API exited early. Log:"
    cat "$TMP/api.log"
    exit 1
  fi
  sleep 0.5
done

fail=0

check_start() {
  local provider="$1"
  local jar="$TMP/${provider}.jar"
  local hdrs="$TMP/${provider}.headers"

  echo ""
  echo "=== GET /api/auth/${provider} ==="
  code=$(curl -sS -D "$hdrs" -o /dev/null -c "$jar" -w "%{http_code}" \
    "http://127.0.0.1:${PORT}/api/auth/${provider}" || true)
  echo "status=$code"
  grep -i '^set-cookie:' "$hdrs" || true
  grep -i '^location:' "$hdrs" || true

  if [[ "$code" != "307" && "$code" != "302" && "$code" != "301" ]]; then
    echo "FAIL: expected redirect for $provider, got $code"
    fail=1
    return
  fi

  cookie_line=$(grep -i '^set-cookie:' "$hdrs" | head -1 || true)
  if [[ -z "$cookie_line" ]]; then
    echo "FAIL: no Set-Cookie on $provider start"
    fail=1
    return
  fi
  echo "$cookie_line" | grep -qi 'HttpOnly' || { echo "FAIL: missing HttpOnly"; fail=1; }
  echo "$cookie_line" | grep -Eqi 'SameSite=Lax' || { echo "FAIL: missing SameSite=Lax"; fail=1; }
  echo "$cookie_line" | grep -Eqi '(^|;)[[:space:]]*Secure' || { echo "FAIL: missing Secure (prod)"; fail=1; }
  echo "$cookie_line" | grep -Eqi 'Path=/' || { echo "FAIL: missing Path=/"; fail=1; }

  # Round-trip: callback with cookie present should NOT say "could not find a matching session".
  # (It may fail on invalid state/code — that's expected without Google/Facebook.)
  loc=$(curl -sS -b "$jar" -o "$TMP/${provider}.body" -w "%{redirect_url}" \
    "http://127.0.0.1:${PORT}/api/auth/${provider}/callback?code=fake&state=fake" || true)
  body=$(cat "$TMP/${provider}.body" 2>/dev/null || true)
  echo "callback redirect/body snippet: ${loc:-$body}" | head -c 400; echo

  if echo "${loc}${body}" | grep -qi 'could not find a matching session'; then
    echo "FAIL: session cookie not recognized on callback for $provider"
    fail=1
  else
    echo "OK: session cookie accepted on callback for $provider (provider may still reject fake code/state)"
  fi
}

check_start google
check_start facebook

echo ""
echo "=== GET /api/auth/github (unsupported) ==="
bad=$(curl -sS -o "$TMP/bad.json" -w "%{http_code}" "http://127.0.0.1:${PORT}/api/auth/github" || true)
echo "status=$bad body=$(cat "$TMP/bad.json")"
if [[ "$bad" != "400" ]]; then
  echo "FAIL: unsupported provider should be 400"
  fail=1
else
  echo "OK: unsupported provider rejected"
fi

if [[ "$fail" -ne 0 ]]; then
  echo ""
  echo "API log (tail):"
  tail -80 "$TMP/api.log" || true
  echo "SMOKE TEST FAILED"
  exit 1
fi

echo ""
echo "SMOKE TEST PASSED"
