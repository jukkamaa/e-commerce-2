#!/bin/bash

# Configuration
API_URL="http://localhost:8080"
EMAIL="reuse_tester_$(date +%s)@example.com" # Unique email
PASSWORD="SecurePassword123!"

echo "--- 1. Register/Login to get Token A ---"
# Check if user exists, if not register, if yes login.
# For simplicity, just register a unique user each time.
echo "Registering user $EMAIL..."
curl -s -X POST "$API_URL/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\": \"$EMAIL\", \"password\": \"$PASSWORD\"}" \
  -c cookies_A.txt

echo -e "\n\n--- 2. Save Token A and Prepare Token B ---"
cp cookies_A.txt cookies_B.txt
echo "Token A saved in cookies_A.txt"

echo -e "\n\n--- 3. Refresh (Legit) using Token A -> Get Token B ---"
# Usage: Use cookies_B.txt (which currently has Token A) to ge a new token.
# The response will update cookies_B.txt with Token B.
curl -s -X POST "$API_URL/auth/refresh" \
  -b cookies_B.txt \
  -c cookies_B.txt

echo -e "\n\n--- 4. ATTACK SIMULATION: Try to reuse Token A ---"
# We use cookies_A.txt which STILL has the OLD token.
STATUS_CODE=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$API_URL/auth/refresh" -b cookies_A.txt)
echo "Attack Status Code: $STATUS_CODE"
if [ "$STATUS_CODE" -eq 401 ]; then
  echo "✅ SUCCESS: Attack blocked (401 Unauthorized)."
else
  echo "❌ FAILURE: Attack succeeded or unexpected error ($STATUS_CODE)."
fi

echo -e "\n\n--- 5. VERIFY REVOCATION: Try to use Token B ---"
# Token B should now be invalid because of the attack in Step 4.
STATUS_CODE=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$API_URL/auth/refresh" -b cookies_B.txt)
echo "Token B Status Code: $STATUS_CODE"
if [ "$STATUS_CODE" -eq 401 ]; then
  echo "✅ SUCCESS: Token B revoked (401 Unauthorized) - Reuse Detection working!"
else
  echo "❌ FAILURE: Token B is still valid ($STATUS_CODE) - Reuse Detection FAILED."
fi

# Cleanup
rm cookies_A.txt cookies_B.txt cookies_A_attack_result.txt 2>/dev/null
