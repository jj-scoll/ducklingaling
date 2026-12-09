"""Load the generated tables into the DuckLake catalog that ducklingaling serves.
Run with the server stopped. Usage: python3 load_ducklake.py <gen.duckdb> <catalog.db> <data_dir>"""
import sys, duckdb
gen, catalog, data = sys.argv[1:4]
c = duckdb.connect()
c.execute("INSTALL ducklake; LOAD ducklake;")
c.execute(f"ATTACH '{gen}' AS gen (READ_ONLY)")
c.execute(f"ATTACH 'ducklake:{catalog}' AS lake (DATA_PATH '{data}')")
c.execute("SET threads TO 16")
for t in ["customers", "products", "orders", "line_items"]:
    c.execute(f"CREATE TABLE lake.{t} AS SELECT * FROM gen.{t}")
    print(t, c.execute(f"SELECT count(*) FROM lake.{t}").fetchone()[0])
