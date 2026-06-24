#!/usr/bin/env bash
set -euo pipefail # Strict mode: exit on error, undefined var, or pipe fail

# Navigate to project root (two levels up from this script's directory)
cd "$(dirname "$0")/../.."

# Start the infrastructure services in detached mode (-d)
# Uses the .env file from root and the default docker-compose.yml
docker compose --env-file .env up -d

# Show the status of running containers
docker compose --env-file .env ps
