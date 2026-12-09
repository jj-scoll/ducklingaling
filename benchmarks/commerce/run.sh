#!/usr/bin/env bash
# Reproduce the e-commerce analytics benchmark. Needs: Go (CGO), Python 3 with
# duckdb==1.4.3 and psycopg2-binary, and a local PostgreSQL 16 on port 5432
# (user postgres, trust auth) tuned as described in BENCHMARKS.md.
set -euo pipefail
cd "$(dirname "$0")"
ROOT=../..
mkdir -p bench-data/out
(cd "$ROOT" && CGO_ENABLED=1 go build -o bin/ducklingaling ./cmd/ducklingaling)

# 1. Generate synthetic data (deterministic)
(cd bench-data && python3 -c "import duckdb; c=duckdb.connect('gen.duckdb'); c.sql(open('../generate.sql').read())")

# 2. Load PostgreSQL
psql -h 127.0.0.1 -U postgres -q -c "DROP DATABASE IF EXISTS store" -c "CREATE DATABASE store"
psql -h 127.0.0.1 -U postgres -q -d store -f schema_postgres.sql
for t in customers products orders line_items; do
  psql -h 127.0.0.1 -U postgres -q -d store -c "\copy $t from 'bench-data/out/$t.csv' csv"
done
psql -h 127.0.0.1 -U postgres -q -d store -f indexes_postgres.sql

# 3. Load DuckLake (COPY is not supported over the wire yet, so load the catalog directly)
python3 load_ducklake.py bench-data/gen.duckdb bench-data/catalog.db bench-data/data/
printf 'users:\n  - username: bench\n    password_hash: "bench"\n    databases: []\n' > bench-data/users.yaml

# 4. Start ducklingaling and run both
"$ROOT/bin/ducklingaling" serve --config config.bench.yaml > bench-data/server.log 2>&1 &
PID=$!; trap 'kill $PID' EXIT; sleep 8
python3 run_bench.py ducklingaling "host=127.0.0.1 port=5433 user=bench password=bench dbname=main sslmode=disable" 5
python3 run_bench.py postgres "host=127.0.0.1 port=5432 user=postgres dbname=store" 5
du -sb bench-data/data
psql -h 127.0.0.1 -U postgres -At -c "SELECT pg_database_size('store')"
