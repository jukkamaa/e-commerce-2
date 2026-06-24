#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080/api/v1}"
RAND_SUFFIX=$((10000 + RANDOM % 90000))
EMAIL="mfa_test_${RAND_SUFFIX}@example.com"
PASSWORD="SecurePassword123!"

green() { printf "\033[0;32m%s\033[0m\n" "$*"; }
red()   { printf "\033[0;31m%s\033[0m\n" "$*"; }
blue()  { printf "\033[0;34m%s\033[0m\n" "$*"; }

fail() {
  red "FAIL: $*"
  exit 1
}

extract_json_field() {
  local json="$1"
  local field="$2"
  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -r ".${field}"
  else
    echo "$json" | tr -d '\n' | sed 's/\r//g' | sed -n "s/.*\"${field}\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p"
  fi
}

extract_json_bool_field() {
  local json="$1"
  local field="$2"
  if command -v jq >/dev/null 2>&1; then
    echo "$json" | jq -r ".${field}"
  else
    echo "$json" | tr -d '\n' | sed 's/\r//g' | sed -n "s/.*\"${field}\"[[:space:]]*:[[:space:]]*\([truefals]*\).*/\1/p"
  fi
}

body_only() {
  sed 's/\r$//' | awk 'BEGIN{h=1} {if(h && $0==""){h=0; next} if(!h){print}}'
}

http_status() {
  echo "$1" | head -n 1 | awk '{print $2}'
}

# Navigate to backend directory for go run commands
cd "$(dirname "$0")/../../backend"

blue "=== Two-Factor Authentication (2FA) Integration Tests ==="
blue "EMAIL    = $EMAIL"
blue "PASSWORD = $PASSWORD"

# 1. Register test user
blue "[1/6] POST /auth/register"
RESP="$(curl -i -s -X POST "${BASE_URL}/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"captchaToken\":\"dummy-test-token\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "201" ]] || fail "Registration failed with status $STATUS"
green "✓ Registration successful"

BODY="$(echo "$RESP" | body_only)"
ACCESS_TOKEN="$(extract_json_field "$BODY" "access_token")"
[[ -n "$ACCESS_TOKEN" ]] || fail "Access token not found in register response"

# 2. Setup 2FA
blue "[2/6] POST /users/2fa/setup"
RESP="$(curl -i -s -X POST "${BASE_URL}/users/2fa/setup" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "2FA setup failed with status $STATUS"

BODY="$(echo "$RESP" | body_only)"
SECRET="$(extract_json_field "$BODY" "secret")"
[[ -n "$SECRET" ]] || fail "Secret not found in setup response"
green "✓ 2FA secret received: $SECRET"

# 3. Verify and Enable 2FA
blue "[3/6] POST /users/2fa/verify"
CODE="$(go run ./cmd/totp-gen/main.go "$SECRET")"
blue "Generated TOTP Code: $CODE"

RESP="$(curl -i -s -X POST "${BASE_URL}/users/2fa/verify" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"code\":\"$CODE\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "2FA verification/activation failed with status $STATUS"
green "✓ 2FA successfully activated"

# 4. Login (MFA required challenge)
blue "[4/6] POST /auth/login -> Expect MFA challenge"
RESP="$(curl -i -s -X POST "${BASE_URL}/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "Login request failed with status $STATUS"

BODY="$(echo "$RESP" | body_only)"
MFA_PENDING="$(extract_json_bool_field "$BODY" "mfa_pending")"
MFA_TOKEN="$(extract_json_field "$BODY" "mfa_token")"

[[ "$MFA_PENDING" == "true" ]] || fail "Expected mfa_pending to be true, got: $MFA_PENDING"
[[ -n "$MFA_TOKEN" ]] || fail "Expected mfa_token to be present"
green "✓ Login returned MFA challenge as expected (mfa_token received)"

# 5. Verify MFA token (complete login)
blue "[5/6] POST /auth/mfa/verify -> Complete login"
CODE="$(go run ./cmd/totp-gen/main.go "$SECRET")"
blue "Generated TOTP Code: $CODE"

RESP="$(curl -i -s -X POST "${BASE_URL}/auth/mfa/verify" \
  -H "Content-Type: application/json" \
  -d "{\"mfa_token\":\"$MFA_TOKEN\",\"code\":\"$CODE\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "MFA verification failed with status $STATUS"

BODY="$(echo "$RESP" | body_only)"
FINAL_ACCESS_TOKEN="$(extract_json_field "$BODY" "access_token")"
[[ -n "$FINAL_ACCESS_TOKEN" ]] || fail "Final access token missing from response"
green "✓ MFA Verification succeeded, final session tokens received"

# 6. Disable 2FA
blue "[6/6] POST /users/2fa/disable"
RESP="$(curl -i -s -X POST "${BASE_URL}/users/2fa/disable" \
  -H "Authorization: Bearer $FINAL_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"password\":\"$PASSWORD\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "Failed to disable 2FA, status $STATUS"
green "✓ 2FA successfully disabled"

# 7. Verify login works directly without challenge after disable
blue "[Extra] POST /auth/login -> Expect direct token output"
RESP="$(curl -i -s -X POST "${BASE_URL}/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")"
STATUS="$(http_status "$RESP")"
[[ "$STATUS" == "200" ]] || fail "Login failed with status $STATUS"

BODY="$(echo "$RESP" | body_only)"
MFA_PENDING="$(extract_json_bool_field "$BODY" "mfa_pending")"
[[ "$MFA_PENDING" != "true" ]] || fail "Expected mfa_pending to be false or empty after 2FA is disabled"
green "✓ Login succeeded directly after 2FA deactivation"

green "=== ALL 2FA INTEGRATION TESTS PASSED SUCCESSFULLY! ==="
