# Loads demo data. Run from the repo root after `docker compose up` (tables are created by the services).
# Database names are taken from each service's .env (DB_NAME).
function Get-DbName($service) {
    $line = Select-String -Path "$service/.env" -Pattern '^DB_NAME=(.+)$' | Select-Object -First 1
    if ($line) { $line.Matches[0].Groups[1].Value.Trim() } else { $service }
}
$catalogDb = Get-DbName 'catalog_service'
$orderDb   = Get-DbName 'order_service'
Get-Content infra/postgres/seed_catalog.sql -Raw | docker compose exec -T postgres psql -U postgres -d $catalogDb
Get-Content infra/postgres/seed_orders.sql  -Raw | docker compose exec -T postgres psql -U postgres -d $orderDb
