-- Demo order streams for user 11111111-1111-1111-1111-111111111111.
-- Product IDs and example prices match seed_catalog.sql.
WITH lines(order_id, age, product_id, quantity, unit_price) AS (
  VALUES
    ('bbbbbbbb-0000-0000-0000-000000000001', interval '2 days', 'aaaaaaaa-0000-0000-0000-000000000001', 1, 8999),
    ('bbbbbbbb-0000-0000-0000-000000000001', interval '2 days', 'aaaaaaaa-0000-0000-0000-000000000002', 2, 3499),
    ('bbbbbbbb-0000-0000-0000-000000000002', interval '1 hour', 'aaaaaaaa-0000-0000-0000-000000000003', 1, 4999),
    ('bbbbbbbb-0000-0000-0000-000000000002', interval '1 hour', 'aaaaaaaa-0000-0000-0000-000000000002', 1, 3499)
)
INSERT INTO order_events (event_id, order_id, version, event_type, payload, timestamp)
SELECT gen_random_uuid(), order_id::uuid, 1, 'OrderCreated',
       jsonb_build_object(
         'orderId', order_id,
         'userId', '11111111-1111-1111-1111-111111111111',
         'createdAt', now() - age,
         'totalAmount', SUM(quantity * unit_price),
         'manualPayment', true,
         'items', jsonb_agg(jsonb_build_object(
           'productId', product_id, 'quantity', quantity, 'unitPrice', unit_price
         ) ORDER BY product_id)
       ), now() - age
FROM lines
GROUP BY order_id, age
ON CONFLICT (order_id, version) DO NOTHING;
