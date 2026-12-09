# Benchmarks: e-commerce analytics

How does ducklingaling compare with PostgreSQL when a store's reporting queries run over the same data, from the same Postgres driver?

Everything needed to reproduce it is in [`benchmarks/commerce/`](benchmarks/commerce/):
- `run.sh` runs the benchmark. Set `SF=10` for the large dataset.
- `results-sf*.json` holds the raw results.

## Datasets

The data is synthetic (`generate.sql`, seeded), shaped like an online store's core tables. It covers two years of orders.

| Table | SF1 | SF10 |
|---|---:|---:|
| customers | 1,000,000 | 10,000,000 |
| products | 50,000 | 500,000 |
| orders | 5,000,000 | 50,000,000 |
| line_items | 14,995,271 | 149,977,931 |

## Setup

- **Machine:** one 4 vCPU (Xeon 2.1 GHz) / 15 GB RAM Linux VM with local disk.
- **PostgreSQL 16.15:**
  - Primary keys on every table, plus indexes on `orders(customer_id)`, `orders(created_at)`, `line_items(order_id)` and `line_items(product_id)`, then `VACUUM ANALYZE`.
  - `shared_buffers=4GB`, `work_mem=256MB`, `effective_cache_size=10GB`, parallel query on.
- **ducklingaling** (DuckDB 1.4.3, DuckLake, SQLite catalog, Parquet on local disk):
  - The query cache is **off**, so every query reads Parquet, which is the slowest path.
  - `memory_limit=8GB` for SF10.
  - Data was loaded into the DuckLake catalog directly (`load_ducklake.py`), because `COPY` over the wire isn't supported yet.
- **Client:** `psycopg2` against both servers, timing wall clock including result transfer. Each query has one warm-up run, then timed runs (5 at SF1, 3 at SF10), and the median is reported.
- **SF10 isolation:** each server ran alone, with the other one stopped. The two don't fit in 15 GB together at this size.

## Results: SF10 (150M line items)

| Query | PostgreSQL | ducklingaling | Faster |
|---|---:|---:|---|
| Q1 Monthly gross sales (orders ⋈ line items) | 161.9 s | 11.2 s | ducklingaling, 14x |
| Q2 Top 20 products by revenue | 70.5 s | 30.1 s | ducklingaling, 2.3x |
| Q3 Sales by country and channel (orders ⋈ customers) | 71.8 s | 4.7 s | ducklingaling, 15x |
| Q4 Repeat-customer rate by first-order cohort | 86.6 s | 1.5 s | ducklingaling, 57x |
| Q5 Average order value by status, last 90 days | 41.6 s | 4.3 s | ducklingaling, 9.6x |
| Q6 Top vendors, Canadian customers, one quarter (4-way join) | 16.0 s | 2.5 s | ducklingaling, 6.5x |
| Q7 Point lookup: one order and its line items | 0.2 ms | 561 ms | PostgreSQL, ~2,800x |

## Results: SF1 (15M line items)

| Query | PostgreSQL | ducklingaling | Faster |
|---|---:|---:|---|
| Q1 Monthly gross sales | 18,684 ms | 1,209 ms | ducklingaling, 15x |
| Q2 Top 20 products by revenue | 6,552 ms | 1,054 ms | ducklingaling, 6x |
| Q3 Sales by country and channel | 24,496 ms | 607 ms | ducklingaling, 40x |
| Q4 Repeat-customer cohorts | 4,099 ms | 246 ms | ducklingaling, 17x |
| Q5 Average order value, last 90 days | 2,970 ms | 493 ms | ducklingaling, 6x |
| Q6 Top vendors, Canadian customers, one quarter | 629 ms | 342 ms | ducklingaling, 1.8x |
| Q7 Point lookup | 0.2 ms | 34 ms | PostgreSQL, 170x |

## Storage

| | SF1 | SF10 | Storage cost per month at SF10 |
|---|---:|---:|---:|
| PostgreSQL (tables + indexes) | 2.48 GB | 24.5 GB | $2.82 on RDS gp3 at $0.115/GB-month |
| ducklingaling (Parquet, Snappy) | 0.33 GB | 3.76 GB | $0.09 on S3 Standard at $0.023/GB-month |

The Parquet copy is **6.5x to 7.4x smaller**, and its storage is **about 33x cheaper** per month at list prices (us-east-1). Compute is not included.

## What this says, and what it doesn't

- For scans, joins and aggregations over tens to hundreds of millions of rows, the columnar engine behind ducklingaling is 2x to 57x faster than a tuned, indexed Postgres. That's true even with its cache off and while speaking the Postgres wire protocol to an ordinary Postgres driver.
- Postgres wins single-row lookups by a wide margin, and that gap grows with data size. ducklingaling is built for analytics. It doesn't replace a transactional database.
- Q2 (grouping 150M rows by 500k products under an 8 GB memory limit) shows the smallest gain at SF10, because it spills to disk.
- This is one machine and two synthetic datasets. The Parquet files sat on local disk, and S3 adds latency, so the S3 figures above cover cost, not speed. Run `run.sh` on your own hardware to check.
