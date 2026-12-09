-- Synthetic e-commerce store data. Deterministic (setseed), no real data.
-- Scale: 1M customers, 50k products, 5M orders, ~15M line items.
SELECT setseed(0.42);
CREATE OR REPLACE TABLE customers AS
SELECT i AS id,
       'customer' || i || '@example.com' AS email,
       (['CA','US','GB','AU','DE','FR','NL','JP','MX','BR'])[1 + (hash(i) % 10)::INT] AS country,
       (['ON','BC','QC','AB','CA','NY','TX','FL','WA','IL'])[1 + (hash(i*7) % 10)::INT] AS province,
       TIMESTAMP '2022-01-01' + INTERVAL (hash(i*3) % (3*365*24*60)) MINUTE AS created_at,
       (hash(i*11) % 3 = 0) AS accepts_marketing
FROM range(1, 1000001) t(i);

CREATE OR REPLACE TABLE products AS
SELECT i AS id,
       'Product ' || i AS title,
       'Vendor ' || (1 + hash(i) % 500) AS vendor,
       (['Apparel','Footwear','Home','Beauty','Electronics','Toys','Sports','Food','Jewelry','Books'])[1 + (hash(i*5) % 10)::INT] AS product_type,
       round(5 + (hash(i*13) % 49500) / 100.0, 2)::DECIMAL(10,2) AS price
FROM range(1, 50001) t(i);

CREATE OR REPLACE TABLE orders AS
SELECT i AS id,
       1 + (hash(i) % 1000000)::BIGINT AS customer_id,
       TIMESTAMP '2023-01-01' + INTERVAL (hash(i*3) % (2*365*24*60)) MINUTE AS created_at,
       (['CAD','USD','GBP','EUR','AUD'])[1 + (hash(i*7) % 5)::INT] AS currency,
       (['paid','paid','paid','paid','paid','paid','paid','refunded','partially_refunded','pending'])[1 + (hash(i*11) % 10)::INT] AS financial_status,
       (['fulfilled','fulfilled','fulfilled','partial','unfulfilled'])[1 + (hash(i*13) % 5)::INT] AS fulfillment_status,
       (['online_store','online_store','online_store','pos','shop_app','buy_button'])[1 + (hash(i*17) % 6)::INT] AS channel
FROM range(1, 5000001) t(i);

CREATE OR REPLACE TABLE line_items AS
SELECT row_number() OVER () AS id, o.id AS order_id,
       1 + (hash(o.id * 31 + n) % 50000)::BIGINT AS product_id,
       1 + (hash(o.id * 37 + n) % 4)::INT AS quantity,
       0::DECIMAL(10,2) AS price,
       CASE WHEN hash(o.id * 41 + n) % 5 = 0 THEN 0.10 ELSE 0 END::DECIMAL(4,2) AS discount_rate
FROM orders o, range(1, 1 + 1 + (hash(o.id*43) % 5)::INT) r(n);

UPDATE line_items SET price = p.price FROM products p WHERE p.id = line_items.product_id;

COPY customers  TO 'out/customers.csv'  (HEADER false);
COPY products   TO 'out/products.csv'   (HEADER false);
COPY orders     TO 'out/orders.csv'     (HEADER false);
COPY line_items TO 'out/line_items.csv' (HEADER false);
SELECT 'customers', count(*) FROM customers UNION ALL SELECT 'products', count(*) FROM products
UNION ALL SELECT 'orders', count(*) FROM orders UNION ALL SELECT 'line_items', count(*) FROM line_items;
