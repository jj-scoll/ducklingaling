# Benchmarks: e-commerce analytics

How does ducklingaling compare with PostgreSQL when a store's reporting queries run over the same data, from the same Postgres driver?

Everything needed to reproduce it is in [`benchmarks/commerce/`](benchmarks/commerce/). The run script is `run.sh`, and the raw results are in `results-*.json`.

## Dataset

The data is synthetic and deterministic (`generate.sql`, seeded), shaped like an online store's core tables:

| Table | Rows |
|---|---|
| customers | 1,000,000 |
| products | 50,000 |
| orders | 5,000,000 (two years) |
| line_items | 14,995,271 |

## Setup

- **Machine:** one 4 vCPU (Xeon 2.1 GHz) / 15 GB RAM Linux VM, local disk, both servers on the same box.
- **PostgreSQL 16.15:**
  - Primary keys on every table, plus indexes on `orders(customer_id)`, `orders(created_at)`, `line_items(order_id)` and `line_items(product_id)`, then `VACUUM ANALYZE`.
  - `shared_buffers=4GB`, `work_mem=256MB`, `effective_cache_size=10GB`, parallel query on.
- **ducklingaling** (DuckDB 1.4.3, DuckLake, SQLite catalog, Parquet on local disk):
  - The query cache is **off**, so every query reads Parquet, which is the slowest path.
  - The data was loaded into the DuckLake catalog directly (`load_ducklake.py`), because `COPY` over the wire isn't supported yet.
- **Client:** `psycopg2` against both servers, timing wall clock including result transfer. Each query has one warm-up run, then 5 timed runs, and the median is reported.

## Results

| Query | PostgreSQL | ducklingaling | Faster |
|---|---:|---:|---|
| Q1 Monthly gross sales (orders ⋈ line items, 15M rows) | 18,684 ms | 1,209 ms | ducklingaling, 15x |
| Q2 Top 20 products by revenue | 6,552 ms | 1,054 ms | ducklingaling, 6x |
| Q3 Sales by country and channel (orders ⋈ customers) | 24,496 ms | 607 ms | ducklingaling, 40x |
| Q4 Repeat-customer rate by first-order cohort | 4,099 ms | 246 ms | ducklingaling, 17x |
| Q5 Average order value by status, last 90 days | 2,970 ms | 493 ms | ducklingaling, 6x |
| Q6 Top vendors, Canadian customers, one quarter (4-way join) | 629 ms | 342 ms | ducklingaling, 1.8x |
| Q7 Point lookup: one order and its line items | 0.2 ms | 34 ms | PostgreSQL, 170x |

## Storage

| | Size on disk | Storage cost per month |
|---|---:|---:|
| PostgreSQL (tables + indexes) | 2.48 GB | $0.29 on RDS gp3 at $0.115/GB-month |
| ducklingaling (Parquet, Snappy) | 0.33 GB | $0.008 on S3 Standard at $0.023/GB-month |

The Parquet copy is **7.4x smaller**, and its storage is **about 37x cheaper** per month at list prices (us-east-1). Compute is not included.

## What this says, and what it doesn't

- For scans, joins and aggregations over millions of rows, the columnar engine behind ducklingaling is 2x to 40x faster than a tuned, indexed Postgres. That's true even with its cache off and while speaking the Postgres wire protocol to an ordinary Postgres driver.
- Postgres wins single-row lookups by a wide margin. ducklingaling is built for analytics. It doesn't replace a transactional database.
- This is one machine and one dataset. The Parquet files sat on local disk, and S3 adds latency, so the S3 figures above cover cost, not speed. Run `run.sh` on your own hardware to check.
