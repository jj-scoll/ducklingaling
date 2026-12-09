-- Q1 Monthly gross sales (store dashboard)
SELECT date_trunc('month', o.created_at) AS month, count(DISTINCT o.id) AS orders, sum(li.price * li.quantity * (1 - li.discount_rate)) AS gross_sales FROM orders o JOIN line_items li ON li.order_id = o.id WHERE o.financial_status <> 'refunded' GROUP BY 1 ORDER BY 1;
-- Q2 Top 20 products by revenue
SELECT p.id, p.title, sum(li.price * li.quantity) AS revenue, sum(li.quantity) AS units FROM line_items li JOIN products p ON p.id = li.product_id GROUP BY p.id, p.title ORDER BY revenue DESC LIMIT 20;
-- Q3 Sales by country and channel
SELECT c.country, o.channel, count(*) AS orders, count(DISTINCT o.customer_id) AS customers FROM orders o JOIN customers c ON c.id = o.customer_id GROUP BY 1, 2 ORDER BY orders DESC;
-- Q4 Repeat-customer rate by first-order month (cohorts)
WITH firsts AS (SELECT customer_id, min(created_at) AS first_at, count(*) AS n FROM orders GROUP BY customer_id) SELECT date_trunc('month', first_at) AS cohort, count(*) AS customers, avg(CASE WHEN n > 1 THEN 1.0 ELSE 0.0 END) AS repeat_rate FROM firsts GROUP BY 1 ORDER BY 1;
-- Q5 Average order value by status, last 90 days
SELECT o.financial_status, count(DISTINCT o.id) AS orders, sum(li.price * li.quantity) / count(DISTINCT o.id) AS aov FROM orders o JOIN line_items li ON li.order_id = o.id WHERE o.created_at >= TIMESTAMP '2024-12-31' - INTERVAL '90 days' GROUP BY 1 ORDER BY 2 DESC;
-- Q6 Top vendors by units sold to Canadian customers in Q4 2024
SELECT p.vendor, sum(li.quantity) AS units FROM line_items li JOIN orders o ON o.id = li.order_id JOIN customers c ON c.id = o.customer_id JOIN products p ON p.id = li.product_id WHERE c.country = 'CA' AND o.created_at >= TIMESTAMP '2024-10-01' AND o.created_at < TIMESTAMP '2025-01-01' GROUP BY 1 ORDER BY 2 DESC LIMIT 10;
-- Q7 Point lookup: one order with its line items (transactional, Postgres's home turf)
SELECT o.id, o.created_at, li.product_id, li.quantity, li.price FROM orders o JOIN line_items li ON li.order_id = o.id WHERE o.id = 4242424;
