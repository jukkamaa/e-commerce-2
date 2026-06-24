#!/bin/bash

# Configuration: Adjust the base URL if your server runs on a different port
BASE_URL="http://localhost:8080/api/v1"

# Colors for better readability
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Starting E-Commerce Catalog Tests ===${NC}\n"

# 1. Test: List all Categories
# Purpose: Verify that the CategoryHandler returns items correctly.
echo -e "${GREEN}[1/5] Testing: List Categories${NC}"
curl -s "$BASE_URL/categories" | jq .
echo -e "\n"

# 2. Test: List all Products
# Purpose: Verify the basic product listing functionality.
echo -e "${GREEN}[2/5] Testing: List All Products${NC}"
curl -s "$BASE_URL/products" | jq .
echo -e "\n"

# 3. Test: Search Products by Query (q=mouse)
# Purpose: Verify that the ILIKE filtering works in the Repository.
echo -e "${GREEN}[3/5] Testing: Search Products (q=mouse)${NC}"
curl -s "$BASE_URL/products?q=mouse" | jq .
echo -e "\n"

# 4. Test: Filter Products by Price Range (max_price=100)
# Purpose: Verify the dynamic SQL construction for numeric filters.
echo -e "${GREEN}[4/5] Testing: Price Filtering (max_price=100)${NC}"
curl -s "$BASE_URL/products?max_price=100" | jq .
echo -e "\n"

# 5. Test: Get Single Product by ID
# Note: Replace the ID with a real UUID from your database for this to pass 200 OK.
# Purpose: Verify path parameter parsing and GetByID logic.
echo -e "${GREEN}[5/5] Testing: Get Single Product (Static ID Test)${NC}"
# We'll use a fake ID to see the 404 Sentinel Error in action
curl -s -i "$BASE_URL/products/aa410705-d674-4a1d-a0da-6f491780bd6e" | grep "HTTP"
echo -e "Note: Expected 404 if ID doesn't exist."

echo -e "\n${BLUE}=== Catalog Tests Completed ===${NC}"