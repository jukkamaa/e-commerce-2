#!/bin/bash

# This test that if there is only 1 product in stock, we should not be able to create more than 1 order.
# Test is performed by creating 2 carts with 1 product each and then firing concurrent checkouts.
# We expect that only one order is created and the other one is rejected.
# Test will create 2 results files with transaction id, order id and price info. And then print them out.

# To run this test:
# cd additional_tests/
# ./run_oversell_test.sh
# or
# bash ./run_oversell_test.sh


# For testing purpose we use Drone 2 product.
# Configuration
PRODUCT_ID="91f9c0e1-bbb8-452e-aa4d-3fe87c1c4007" # Drone V2 id from db
SHIPPING_METHOD_ID="e5f52c07-fbc7-48a5-be61-74a6752bcf3e" # Standard Shipping id from db

echo "1. Resetting product QTY to 1"
docker exec ecommerce-postgres psql -U app -d app -c "UPDATE products SET stock_qty = 1 WHERE id = '$PRODUCT_ID';"

echo "2. Creating cart A and placing product in there."
RESPONSE_A=$(curl -s -X POST http://localhost:8080/api/v1/cart/items \
  -H "Content-Type: application/json" \
  -d "{\"product_id\":\"$PRODUCT_ID\", \"qty\":1}")
TOKEN_A=$(echo "$RESPONSE_A" | grep -o '"cart_token":"[^"]*' | grep -o '[^"]*$')
echo "   Cart A Token: $TOKEN_A"

echo "3. Creating cart A and placing the same product in there."
RESPONSE_B=$(curl -s -X POST http://localhost:8080/api/v1/cart/items \
  -H "Content-Type: application/json" \
  -d "{\"product_id\":\"$PRODUCT_ID\", \"qty\":1}")
TOKEN_B=$(echo "$RESPONSE_B" | grep -o '"cart_token":"[^"]*' | grep -o '[^"]*$')
echo "   Cart B Token: $TOKEN_B"

payload="{
  \"email\": \"test@example.com\",
  \"shipping_address\": {\"full_name\": \"User\", \"line1\": \"1st Ave\", \"city\": \"Helsinki\", \"postal_code\": \"00100\", \"country\": \"FI\"},
  \"billing_address\":  {\"full_name\": \"User\", \"line1\": \"1st Ave\", \"city\": \"Helsinki\", \"postal_code\": \"00100\", \"country\": \"FI\"},
  \"shipping_method_id\": \"$SHIPPING_METHOD_ID\"
}"

echo "4. Firing concurrent checkouts..."
curl -s -w "\nHTTP Status: %{http_code}\n" -X POST http://localhost:8080/api/v1/orders \
  -H "Content-Type: application/json" \
  -b "cart_token=$TOKEN_A" \
  -d "$payload" > result_a.txt &

curl -s -w "\nHTTP Status: %{http_code}\n" -X POST http://localhost:8080/api/v1/orders \
  -H "Content-Type: application/json" \
  -b "cart_token=$TOKEN_B" \
  -d "$payload" > result_b.txt &

wait

echo ""
echo "=== Result for Cart A (result_a.txt) ==="
cat result_a.txt
echo ""
echo "=== Result for Cart B (result_b.txt) ==="
cat result_b.txt
