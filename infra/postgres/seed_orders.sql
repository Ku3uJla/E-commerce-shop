-- Demo orders for order_service. Demo user id: 11111111-1111-1111-1111-111111111111
-- Product ids match seed_catalog.sql.
DO $$
BEGIN
  -- some volumes have a NOT NULL updated_at without default (left from a newer schema)
  IF EXISTS (SELECT 1 FROM information_schema.columns
             WHERE table_name = 'orders' AND column_name = 'updated_at') THEN
    INSERT INTO orders (id, user_id, created_at, updated_at) VALUES
      ('bbbbbbbb-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', now() - interval '2 days', now() - interval '2 days'),
      ('bbbbbbbb-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', now() - interval '1 hour', now() - interval '1 hour')
    ON CONFLICT (id) DO NOTHING;
  ELSE
    INSERT INTO orders (id, user_id, created_at) VALUES
      ('bbbbbbbb-0000-0000-0000-000000000001', '11111111-1111-1111-1111-111111111111', now() - interval '2 days'),
      ('bbbbbbbb-0000-0000-0000-000000000002', '11111111-1111-1111-1111-111111111111', now() - interval '1 hour')
    ON CONFLICT (id) DO NOTHING;
  END IF;
END $$;

INSERT INTO order_items (order_id, product_id, quantity)
SELECT v.order_id::uuid, v.product_id::uuid, v.quantity
FROM (VALUES
  ('bbbbbbbb-0000-0000-0000-000000000001', 'aaaaaaaa-0000-0000-0000-000000000001', 1),
  ('bbbbbbbb-0000-0000-0000-000000000001', 'aaaaaaaa-0000-0000-0000-000000000002', 2),
  ('bbbbbbbb-0000-0000-0000-000000000002', 'aaaaaaaa-0000-0000-0000-000000000003', 1),
  ('bbbbbbbb-0000-0000-0000-000000000002', 'aaaaaaaa-0000-0000-0000-000000000002', 1)
) AS v(order_id, product_id, quantity)
WHERE NOT EXISTS (
  SELECT 1 FROM order_items oi WHERE oi.order_id = v.order_id::uuid AND oi.product_id = v.product_id::uuid
);
