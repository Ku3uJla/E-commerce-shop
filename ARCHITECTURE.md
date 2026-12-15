# Архитектура маркетплейса

Монолит упрощает транзакции и развёртывание небольшой системы. Разделение на сервисы позволяет масштабировать чтение каталога отдельно от обработки заказов и изолировать сбой оплаты. У этой архитектуры есть цена: сетевые сбои, асинхронная согласованность и сложнее диагностика.

```mermaid
flowchart LR
    Client["Клиент"] --> Edge["Go API Gateway"]
    Edge --> Router["Nginx"]
    Router -. "discovery" .-> Consul
    Router --> Auth
    Router --> Catalog
    Router --> Order
    Router --> Payment
    Router --> Notification
    Router --> Analytics
    Router --> GraphQL
    GraphQL --> Order
    GraphQL --> Catalog
    Order -->|"REST / JSON"| Catalog
    Order -->|"gRPC / Protobuf"| Payment
    Order -->|"события JSON"| RabbitMQ
    RabbitMQ --> Payment
    Payment --> RabbitMQ
    RabbitMQ --> Order
    RabbitMQ --> Notification
    Order -->|"orders-events"| Kafka
    Kafka --> Order
    Kafka --> Analytics
    Auth --> PostgreSQL
    Catalog --> PostgreSQL
    Order --> PostgreSQL
    Payment --> PostgreSQL
    Analytics --> PostgreSQL
```

| Контейнер | Данные и ответственность |
|---|---|
| Auth | Регистрация, bcrypt, выдача JWT, профиль |
| Catalog | Товары и цены, CRUD. Создание, редактирование и удаление требуют admin |
| Order | Позиции заявки, оформление, состояние заказа через Event Sourcing, read model |
| Payment | Симуляция платёжной системы, проверка платежа через gRPC |
| Notification | Реакция на события саги, имитация отправки, выдача уведомлений |
| Analytics | Проекция Kafka, статистика по заказам |
| Gateway | JWT, проверка Bearer, лимиты по IP, проксирование |
| Nginx и Consul | Discovery и балансировка по доступным экземплярам |
| GraphQL Gateway | Объединение заказов с данными о товарах |

Категории товаров и отдельное долговременное API корзины относятся к границам Catalog и Order соответственно. В текущем API корзина представлена позициями, передаваемыми при оформлении.

## Оформление заказа

```mermaid
sequenceDiagram
    actor U as Пользователь
    participant G as Gateway
    participant C as Catalog
    participant O as Order
    participant R as RabbitMQ
    participant P as Payment
    participant N as Notification
    participant K as Kafka
    participant A as Analytics
    U->>G: POST /api/orders с JWT
    G->>O: Проверенная роль и userId
    O->>C: Получить цены
    O->>O: Дописать OrderCreated и outbox
    O-->>U: 201 PENDING через Gateway
    O->>R: OrderCreated
    R->>P: Обработать оплату
    P->>R: PaymentCompleted или PaymentFailed
    R->>O: Результат оплаты
    R->>N: Сформировать уведомление
    O->>K: OrderPaid или OrderCancelled
    K->>O: Обновить модель чтения
    K->>A: Обновить статистику
```

Как покупатель я оформляю заказ и вижу подтверждение после обработки оплаты. Успешный сценарий завершается статусом `CONFIRMED` и уведомлением. Если платёж отклонён, компенсация переводит заказ в `CANCELLED`. Повторная доставка событий проверяется по заказу и версии. Тест использует `POST /api/orders`, который запускает автоматическую сагу. `POST /orders` предназначен для сценария ручной оплаты из Л6.

## Наблюдаемость

Go-сервисы → Prometheus (`/metrics`), Jaeger (OTLP) и Promtail/Loki (JSON stdout). API Gateway, Order, Catalog, Payment и Notification передают W3C Trace Context по HTTP, gRPC или полем конверта RabbitMQ. Grafana использует все три источника. `trace_id` в JSON связывает лог с Jaeger.

Состояние записи определяется журналом PostgreSQL. Kafka доставляет публикуемые события упорядоченно в пределах заказа. Асинхронное чтение может отставать от ответа команды.
