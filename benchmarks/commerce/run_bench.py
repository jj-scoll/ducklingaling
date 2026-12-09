"""Run queries.sql against any Postgres-wire endpoint and report timings.
Usage: python3 run_bench.py <label> <dsn> [runs]
Each query: 1 untimed warm-up, then N timed runs; reports median and min wall time
(client side, including result transfer) through psycopg2."""
import sys, time, json, statistics, re, psycopg2
label, dsn = sys.argv[1], sys.argv[2]
runs = int(sys.argv[3]) if len(sys.argv) > 3 else 5
text = open(__file__.replace("run_bench.py", "queries.sql")).read()
blocks = re.findall(r"-- (Q\d+[^\n]*)\n(.*?;)", text, re.S)
conn = psycopg2.connect(dsn); conn.autocommit = True
out = []
for name, sql in blocks:
    cur = conn.cursor()
    cur.execute(sql); rows = cur.fetchall()
    ts = []
    for _ in range(runs):
        t = time.perf_counter(); cur.execute(sql); cur.fetchall(); ts.append((time.perf_counter() - t) * 1000)
    out.append({"query": name, "rows": len(rows), "median_ms": round(statistics.median(ts), 1), "min_ms": round(min(ts), 1)})
    print(f"{label:14} {name[:60]:60} rows={len(rows):4} median={statistics.median(ts):9.1f} ms")
json.dump(out, open(f"results-{label}.json", "w"), indent=1)
