# Lushan Visit Pass

Lushan Visit Pass is a Go backend for real-name admission reservations and a seven-day regional access entitlement. It coordinates visitors, ticket inspectors, venue administrators, and traffic dispatchers across capacity, payment, gate checks, museum slots, closures, refunds, offline devices, and durable audit.

## Run

```bash
cp .env.example .env
go run ./cmd/server
```

The service creates and migrates the SQLite database at `LUSHAN_DATABASE_PATH`. Health endpoints are `GET /healthz` and `GET /readyz`.

Seeded development users use password `change-me-now`: `visitor@example.test`, `inspector@example.test`, `venue@example.test`, and `dispatcher@example.test`. Change these credentials outside local development.

## Main API flows

- `POST /v1/auth/login`, `POST /v1/auth/logout`
- `POST /v1/reservations`, `POST /v1/reservations/{id}/activate`
- `POST /v1/reservations/{id}/reschedule`, `POST /v1/reservations/{id}/refund`
- `POST /v1/gate-checks`, `POST /v1/offline-scans/upload`
- `POST /v1/museum-bookings`, `POST /v1/museum-bookings/{id}/cancel`
- `POST /v1/closures`, `POST /v1/exceptional-releases`
- `GET /v1/audit-events`

Every mutation accepts `Idempotency-Key`. Times are RFC3339; admission dates are `YYYY-MM-DD` in `Asia/Shanghai`.

## Verification

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
docker build --platform linux/amd64 -t lushan-pass:amd64 .
docker build --platform linux/arm64 -t lushan-pass:arm64 .
```
