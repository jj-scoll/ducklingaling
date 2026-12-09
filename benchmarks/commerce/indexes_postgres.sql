CREATE INDEX ON orders (customer_id);
CREATE INDEX ON orders (created_at);
CREATE INDEX ON line_items (order_id);
CREATE INDEX ON line_items (product_id);
VACUUM ANALYZE;
