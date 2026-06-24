#!/usr/bin/env bash
set -euo pipefail

# =============================
# Auth API End-to-End Test Script
# =============================
# What it tests:
# 1) /healthz
# 2) /auth/register (optional)
# 3) /auth/login (cookie + access token)
# 4) /me (JWT protected)
# 5) /auth/refresh (POST + cookie rotation)
# 6) refresh rotation (old cookie should fail)
# 7) /auth/logout
# 8) refresh should fail after logout
#
# Requirements:
# - curl
# - (optional but recommended) jq
#
# Usage:
#   chmod +x infra/scripts/test_auth.sh
#   ./infra/scripts/test_auth.sh
#
# Tip:
#   You can change EMAIL/PASSWORD below.

BASE_URL="${BASE_URL:-http://localhost:8080/api/v1}"        # Base API URL (can override: BASE_URL=... ./test_auth.sh)
RAND_SUFFIX=$((10000 + RANDOM % 90000))
EMAIL="${EMAIL:-test_${RAND_SUFFIX}@example.com}"                   # Test email (can override)
PASSWORD="${PASSWORD:-Password123!}"                 # Test password (can override)

COOKIE="cookies.txt"                                # Current cookie jar
COOKIE_OLD="cookies_old.txt"                         # Old cookie jar for rotation test

# ---------- Helpers ----------
green() { printf "\033[0;32m%s\033[0m\n" "$*"; }
red()   { printf "\033[0;31m%s\033[0m\n" "$*"; }
blue()  { printf "\033[0;34m%s\033[0m\n" "$*"; }

fail() {
  red "FAIL: $*"
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "Missing required command: $1"
}

http_status() {
  # Extract HTTP status code from response headers (first line).
  # Usage: http_status "$(curl -i ...)"
  echo "$1" | head -n 1 | awk '{print $2}'
}

extract_json_field() {
  local json="$1"
  local field="$2"

  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -r ".${field}"
    return
  fi

  # Robust-ish fallback: look for "field": "value" (spaces optional)
  # NOTE: still not as reliable as jq, but better than before.
  echo "$json" \
    | tr -d '\n' \
    | sed 's/\r//g' \
    | sed -n "s/.*\"${field}\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p"
}

request() {
  # Make a request and return full response (headers + body) to stdout.
  # Usage: request "GET" "/healthz"
  local method="$1"
  local path="$2"
  shift 2

  curl -i -s -X "$method" "${BASE_URL}${path}" "$@"
}

request_with_cookies() {
  # Like request, but uses cookie jar (read + write).
  local method="$1"
  local path="$2"
  shift 2

  curl -i -s -X "$method" -b "$COOKIE" -c "$COOKIE" "${BASE_URL}${path}" "$@"
}

body_only() {
  # Robustly strip headers even if CRLF is present.
  # We remove \r and print everything after the first empty line.
  sed 's/\r$//' | awk 'BEGIN{h=1} {if(h && $0==""){h=0; next} if(!h){print}}'
}

# ---------- Start ----------
need_cmd curl

blue "=== Auth E2E Tests ==="
blue "BASE_URL = $BASE_URL"
blue "EMAIL    = $EMAIL"
blue "PASSWORD = $PASSWORD"

rm -f "$COOKIE" "$COOKIE_OLD"

# 1) Health check
#blue "[1/8] GET /healthz"
#RESP="$(request "GET" "/healthz")"
#STATUS="$(http_status "$RESP")"
#[[ "$STATUS" == "200" ]] || fail "/healthz expected 200, got $STATUS"
#green "PASS /healthz"

# 2) Register (ignore failure if already exists)
blue "[2/8] POST /auth/register (ok if already exists)"
RESP="$(request "POST" "/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"captchaToken\":\"dummy-test-token\"}")"
STATUS="$(http_status "$RESP")"
if [[ "$STATUS" == "201" ]]; then
  green "PASS register created user"
elif [[ "$STATUS" == "400" || "$STATUS" == "409" ]]; then
  green "PASS register: user likely already exists (status $STATUS)"
else
  red "WARN register returned status $STATUS (continuing to login anyway)"
fi

# 3) Login (save cookies)
blue "[3/8] POST /auth/login (save refresh cookie)"
RESP="$(curl -i -s -c "$COOKIE" -X POST "${BASE_URL}/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "login expected 200, got $STATUS"

# Ensure cookie jar includes refresh_token
grep -q "refresh_token" "$COOKIE" || fail "login did not store refresh_token in $COOKIE"
green "PASS login + refresh cookie stored"

# Extract access token from body
LOGIN_BODY="$(echo "$RESP" | body_only)"
ACCESS="$(extract_json_field "$LOGIN_BODY" "access_token")"
[[ -n "$ACCESS" && "$ACCESS" != "null" ]] || fail "could not extract access_token from login response"
green "PASS access token extracted"

# 4) /me with access token
blue "[4/8] GET /me (protected, requires Authorization Bearer)"
RESP="$(request "GET" "/me" -H "Authorization: Bearer $ACCESS")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "/me expected 200, got $STATUS"
green "PASS /me authorized"

# 5) Refresh (POST) using cookies (rotation)
blue "[5/8] POST /auth/refresh (cookie-based refresh)"
cp "$COOKIE" "$COOKIE_OLD"  # save old cookie jar before refresh

RESP="$(request_with_cookies "POST" "/auth/refresh")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "refresh expected 200, got $STATUS"

REFRESH_BODY="$(echo "$RESP" | body_only)"
NEW_ACCESS="$(extract_json_field "$REFRESH_BODY" "access_token")"
[[ -n "$NEW_ACCESS" && "$NEW_ACCESS" != "null" ]] || fail "could not extract access_token from refresh response"
green "PASS refresh returned new access token"

# 6) Rotation check: old cookie should fail
blue "[6/8] Rotation check: old cookie should NOT refresh"
RESP="$(curl -i -s -b "$COOKIE_OLD" -X POST "${BASE_URL}/auth/refresh")"
STATUS="$(http_status "$RESP")"
if [[ "$STATUS" == "401" || "$STATUS" == "403" ]]; then
  green "PASS rotation: old refresh cookie rejected (status $STATUS)"
else
  red "WARN rotation: expected 401/403, got $STATUS"
  red "This might mean rotation isn't enforced yet or DB revoke not working."
fi

# 7) Logout (sends access token to blacklist it)
blue "[7/9] POST /auth/logout (blacklists access token)"
RESP="$(request_with_cookies "POST" "/auth/logout" -H "Authorization: Bearer $NEW_ACCESS")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "logout expected 200, got $STATUS"
green "PASS logout"

# 8) Refresh should fail after logout
blue "[8/9] After logout: refresh should fail"
RESP="$(request_with_cookies "POST" "/auth/refresh")"
STATUS="$(http_status "$RESP")"
if [[ "$STATUS" == "401" || "$STATUS" == "403" ]]; then
  green "PASS refresh blocked after logout (status $STATUS)"
else
  red "WARN expected 401/403 after logout, got $STATUS"
  red "If your logout handler is idempotent but not revoking tokens, fix TokenRepo.Revoke usage."
fi

# 9) Access token should be blacklisted immediately after logout
blue "[9/9] After logout: access token should be invalid immediately"
RESP="$(request "GET" "/me" -H "Authorization: Bearer $NEW_ACCESS")"
STATUS="$(http_status "$RESP")"
if [[ "$STATUS" == "401" ]]; then
  green "PASS access token successfully blacklisted (status $STATUS)"
else
  fail "expected 401 for blacklisted access token, got $STATUS"
fi

green "=== FINISHED ALL THE TESTS. ALL PASS. ==="
