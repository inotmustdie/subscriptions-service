# Subscriptions Service

REST-сервис на Go для хранения пользовательских онлайн-подписок и расчета суммарной стоимости за выбранный период.

## Что реализовано

- CRUDL для подписок
- Подсчет суммарной стоимости подписок за период
- PostgreSQL как хранилище
- SQL-миграции
- JSON-логи через `slog`
- Конфигурация через `.env`
- Swagger-документация
- Запуск через `docker compose`

## API

- `POST /subscriptions`
- `GET /subscriptions`
- `GET /subscriptions/{id}`
- `PUT /subscriptions/{id}`
- `DELETE /subscriptions/{id}`
- `GET /subscriptions/total?from=01-2025&to=03-2025&user_id=<uuid>&service_name=Yandex`
- `GET /health`
- `GET /swagger/`
- `GET /swagger/swagger.yaml`

## Пример создания подписки

```json
{
  "service_name": "Yandex Plus",
  "price": 400,
  "user_id": "60601fee-2bf1-4721-ae6f-7636e79a0cba",
  "start_date": "07-2025"
}
```

## Как считается сумма

Сервис считает сумму по месяцам. Если подписка пересекается с выбранным диапазоном, в итог попадает стоимость за каждый месяц пересечения.

Пример:

- подписка `400` рублей
- активна с `01-2025` по `03-2025`
- запрос на период `02-2025`..`03-2025`

Итог: `800` рублей.

## Локальный запуск

1. Скопировать `.env.example` в `.env`
2. Запустить:

```bash
docker compose up --build
```

После старта сервис будет доступен на `http://localhost:8080`.

## Локальный запуск без Docker

Нужен PostgreSQL. Затем:

```bash
go run ./cmd/api
```
