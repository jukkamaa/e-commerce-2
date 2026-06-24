#!/usr/bin/env bash
set -euo pipefail # Strict mode: exit on error, undefined var, or pipe fail

# NOTE: Run this script from the project root or via its path (e.g., ./infra/scripts/migrate.sh)
# Prerequisite: PostgreSQL must be running (e.g., via Docker Compose).

# Navigate to the project root directory (two levels up from this script)
cd "$(dirname "$0")/../.."

# Path to the environment variables file
ENV_FILE=".env"

# Load environment variables from the file
# 'set -a' automatically exports all variables defined in the source file
set -a
source "$ENV_FILE"
set +a

# Construct the Database URL for the migration tool
# Uses credentials and port from the loaded .env file
# 'sslmode=disable' is used for local development
DB_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:${POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable"

echo "Running migrations against: $DB_URL"

# Run the golang-migrate tool using Docker
# --rm: Remove the container after it exits
# -v: Mount the local migrations directory to /migrations inside the container
# --network host: Use the host's network stack to access localhost:${POSTGRES_PORT}
docker run --rm \
  -v "$(pwd)/backend/migrations:/migrations" \
  --network host \
  migrate/migrate \
  -path=/migrations \
  -database "$DB_URL" up
