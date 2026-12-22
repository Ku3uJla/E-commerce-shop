# Marketplace

Микросервисный учебный магазин. Все сервисы и инфраструктура запускаются из корня проекта через Docker Compose.

```powershell
docker compose up -d
docker compose ps
docker compose --profile test run --rm e2e
```

Первый запуск собирает Go-образы. Bootstrap создаёт случайные ключи JWT и регистрации администратора во внутреннем Docker volume. Можно задать собственные `JWT_SECRET`, `ADMIN_REGISTRATION_KEY` и `POSTGRES_PASSWORD` в локальном корневом `.env`. Для уже инициализированного PostgreSQL смена пароля требует обновления пароля в самой БД. Набор тестовых записей сценарий создаёт через API. Повторный запуск использует отдельного тестового пользователя.

| Компонент | Локальный адрес |
|---|---|
| REST Gateway | http://127.0.0.1:8080 |
| OpenAPI Auth | http://127.0.0.1:8080/docs/auth/api-docs |
| OpenAPI Catalog | http://127.0.0.1:8080/docs/catalog/api-docs |
| OpenAPI Order | http://127.0.0.1:8080/docs/orders/api-docs |
| GraphQL Playground | http://127.0.0.1:8080/graphql |
| Consul | http://127.0.0.1:8500 |
| Grafana | http://127.0.0.1:3000 |
| Jaeger | http://127.0.0.1:16687 |
| Prometheus | http://127.0.0.1:9090 |
| Kafka UI | http://127.0.0.1:8085 |

REST и GraphQL используют JWT для защищённых запросов. Пример GraphQL: `query($id: ID!) { ordersByUserId(userId: $id) { id items { quantity product { id name price } } } }`. В REST сначала запрашивается `GET /api/orders?userId=...`, затем каталог по идентификаторам товаров. GraphQL отдаёт данные одним клиентским запросом.

## Проверка и нагрузка

В Grafana доступны **Marketplace Technical** и **Marketplace Business**. В Explore с Loki можно выполнить `{service_name="payment-service",level="ERROR"} | json`. Тестовая ошибка управляется переменной `DEMONSTRATE_ERROR=1` у сервиса e2e. Скрипт выводит traceId для поиска в Jaeger.

```powershell
docker compose --profile test run --rm -e DEMONSTRATE_ERROR=1 e2e
docker compose up -d --scale catalog-service=2
docker compose -f docker-compose.yml -f infra/load.compose.yml up -d --no-deps gateway
docker compose -f docker-compose.yml -f infra/load.compose.yml --profile test run --rm --no-deps load
docker compose up -d --no-deps gateway
```

Overlay повышает лимиты шлюза только на время локального k6. Прогон длится две минуты, от 20 до 60 виртуальных пользователей. Результаты записываются в `artifacts/load`. Для проверки отказа выберите один ID из `docker compose ps -q catalog-service`, остановите его после разогрева и запустите обратно после теста. Consul исключает остановленную реплику после неуспешной проверки здоровья.

[Архитектура и форматы обмена](ARCHITECTURE.md).

## Результат контрольного прогона

За две минуты k6 выполнил 6 307 HTTP-запросов, в среднем 52,3 запроса в секунду. В пятисекундном интервале без ошибок был достигнут пик 101,4 запроса в секунду. Задержки p50, p95 и p99 составили 13,4, 577,9 и 2 900,2 мс. Доля HTTP-ошибок составила 0,41%.

Самым медленным запросом было создание заказа с p95 около 984 мс. Это время принятия команды. Асинхронную оплату и уведомление проверяет E2E. После остановки одной реплики Catalog Consul показывал одну доступную реплику. По завершении прогона обе реплики и штатные лимиты шлюза были восстановлены.
