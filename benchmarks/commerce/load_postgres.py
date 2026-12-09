"""Load the generated tables into PostgreSQL through DuckDB's postgres extension (binary COPY).
Usage: python3 load_postgres.py <gen.duckdb> "<libpq dsn>" """
import sys, duckdb
gen, dsn = sys.argv[1:3]
c = duckdb.connect()
c.execute("INSTALL postgres; LOAD postgres;")
c.execute(f"ATTACH '{gen}' AS gen (READ_ONLY)")
c.execute(f"ATTACH '{dsn}' AS pg (TYPE postgres)")
for t in ["customers", "products", "orders", "line_items"]:
    c.execute(f"INSERT INTO pg.public.{t} SELECT * FROM gen.{t}")
    print(t, "loaded", flush=True)
