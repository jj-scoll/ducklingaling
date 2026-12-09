CREATE TABLE customers (id BIGINT PRIMARY KEY, email TEXT, country TEXT, province TEXT, created_at TIMESTAMP, accepts_marketing BOOLEAN);
CREATE TABLE products  (id BIGINT PRIMARY KEY, title TEXT, vendor TEXT, product_type TEXT, price NUMERIC(10,2));
CREATE TABLE orders    (id BIGINT PRIMARY KEY, customer_id BIGINT, created_at TIMESTAMP, currency TEXT, financial_status TEXT, fulfillment_status TEXT, channel TEXT);
CREATE TABLE line_items(id BIGINT PRIMARY KEY, order_id BIGINT, product_id BIGINT, quantity INT, price NUMERIC(10,2), discount_rate NUMERIC(4,2));
