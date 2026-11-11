-- Demo products for catalog_service (price is in cents).
INSERT INTO products (id, name, description, price, stock, created_at) VALUES
  ('aaaaaaaa-0000-0000-0000-000000000001', 'Mechanical Keyboard', 'Hot-swappable 75% keyboard', 8999, 25, now()),
  ('aaaaaaaa-0000-0000-0000-000000000002', 'Wireless Mouse',      'Ergonomic 2.4GHz mouse',      3499, 50, now()),
  ('aaaaaaaa-0000-0000-0000-000000000003', 'USB-C Hub',           '7-in-1 aluminium hub',        4999, 40, now())
ON CONFLICT (id) DO NOTHING;
