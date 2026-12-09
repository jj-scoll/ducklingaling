#!/bin/sh
set -e

# If users.yaml doesn't exist, generate it from env vars
if [ ! -f /app/users.yaml ]; then
    echo "[ENTRYPOINT] Generating users.yaml from environment variables"

    # Get password from env (injected by ECS from Secrets Manager)
    ADMIN_PASS="${DUCKLINGALING_ADMIN_PASSWORD:-admin}"

    # Generate MD5 hash for postgres auth: md5(password + username)
    # Format: md5 + md5hash
    MD5_HASH=$(printf '%s%s' "$ADMIN_PASS" "admin" | md5sum | cut -d' ' -f1)

    cat > /app/users.yaml << EOF
users:
  - username: admin
    password_hash: "${MD5_HASH}"
    databases:
      - main
      - analytics
      - reporting
      - app
      - lake  
      - memory
EOF
    echo "[ENTRYPOINT] Created /app/users.yaml with admin user"
fi

# If config.yaml doesn't exist, generate minimal config
if [ ! -f /app/config.yaml ]; then
    echo "[ENTRYPOINT] Generating config.yaml from environment variables"

    cat > /app/config.yaml << EOF
server:
  port: ${DUCKLINGALING_SERVER_PORT:-5432}
  host: "${DUCKLINGALING_SERVER_HOST:-0.0.0.0}"
  max_connections: ${DUCKLINGALING_SERVER_MAX_CONNECTIONS:-100}
  query_timeout: "${DUCKLINGALING_SERVER_QUERY_TIMEOUT:-600s}"
  max_result_rows: ${DUCKLINGALING_SERVER_MAX_RESULT_ROWS:-10000}

admin:
  enabled: true
  port: ${DUCKLINGALING_ADMIN_PORT:-8080}
  host: "${DUCKLINGALING_ADMIN_HOST:-0.0.0.0}"

auth:
  method: "md5"
  users_file: "/app/users.yaml"

storage:
  type: "${DUCKLINGALING_STORAGE_TYPE:-s3}"
  s3:
    bucket: "${DUCKLINGALING_S3_BUCKET:-emc-pj-regul8}"
    prefix: "${DUCKLINGALING_S3_PREFIX:-ducklaketest/}"
    region: "${DUCKLINGALING_S3_REGION:-us-east-1}"
    credential_source: "iam"
    refresh: true

catalog:
  type: "${DUCKLINGALING_CATALOG_TYPE:-postgres}"
  connection_string: "${DUCKLINGALING_CATALOG_CONNECTION_STRING:-}"

cache:
  enabled: true
  max_memory: "${DUCKLINGALING_CACHE_MAX_MEMORY:-50GB}"
  path: "${DUCKLINGALING_CACHE_PATH:-cache.db}"

duckdb:
  threads: ${DUCKLINGALING_DUCKDB_THREADS:-0}
  memory_limit: "${DUCKLINGALING_DUCKDB_MEMORY_LIMIT:-8GB}"

maintenance:
  enabled: true
  checkpoint_interval: "${DUCKLINGALING_MAINTENANCE_CHECKPOINT_INTERVAL:-24h}"

write_buffer:
  enabled: true
  flush_size: 1000
  flush_interval: 5s
EOF
    echo "[ENTRYPOINT] Created /app/config.yaml"
fi

echo "[ENTRYPOINT] Starting ducklingaling..."
exec ducklingaling serve --config /app/config.yaml "$@"
