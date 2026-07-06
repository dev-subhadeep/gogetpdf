# GoGetPDF Server

GoGetPDF runs as an async PDF generation service.

## Start

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server
```

Server mode is the default. CLI mode is still available:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```

## Environment Variables

```bash
APP_ADDR=:7878
MINIO_ENDPOINT=localhost:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_BUCKET=generated-pdfs
MINIO_USE_SSL=false
MINIO_SIGNED_URL_EXPIRY=1h
DB_URL=libsql://your-db.turso.io
DB_TOKEN=your-turso-token
WORKER_CONCURRENCY=2
WORKER_POLL_DELAY=1s
WORKER_LOCK_TTL=5m
```

## Endpoints

Health check:

```text
GET /healthz
```

Create PDF job:

```text
POST /v1/pdfs
```

Get PDF job:

```text
GET /v1/pdfs/{id}
```

## Request Flow

`POST /v1/pdfs` validates the request and stores a queued job in Turso. It returns `202 Accepted` immediately.

Background workers claim queued jobs, generate PDFs, upload them to MinIO, and mark jobs `ready` with a signed URL.

Clients poll `GET /v1/pdfs/{id}` until the status is `ready` or `failed`.

## Generate PDF Request

```bash
curl -X POST http://localhost:7878/v1/pdfs \
  -H 'Content-Type: application/json' \
  -d '{
    "template_id": "invoice_basic_v1",
    "data": {
      "invoice_number": "INV-2026-001",
      "invoice_date": "2026-07-03",
      "due_date": "2026-07-17",
      "seller": {
        "name": "GoGetPDF",
        "email": "hello@example.com",
        "phone": "+91 98765 43210",
        "address": "123 Example Road, Kolkata"
      },
      "buyer": {
        "name": "Acme Client Pvt. Ltd.",
        "address": "456 Client Street, Bengaluru"
      },
      "items": [
        {
          "description": "PDF template design",
          "quantity": 1,
          "unit_price": 12000
        }
      ],
      "tax_rate": 0.18,
      "notes": "Payment is due within 14 days."
    }
  }'
```

Queued response:

```json
{
  "id": "pdf_...",
  "template_id": "invoice_basic_v1",
  "status": "queued",
  "attempts": 0,
  "created_at": "2026-07-03T12:00:00Z",
  "updated_at": "2026-07-03T12:00:00Z",
  "retention_expires_at": "2026-08-02T12:00:00Z"
}
```

Poll:

```bash
curl http://localhost:7878/v1/pdfs/pdf_REPLACE_WITH_ID
```

Ready response:

```json
{
  "id": "pdf_...",
  "template_id": "invoice_basic_v1",
  "status": "ready",
  "attempts": 1,
  "url": "http://localhost:9000/generated-pdfs/...",
  "expires_at": "2026-07-03T13:00:00Z",
  "retention_expires_at": "2026-08-02T12:00:00Z",
  "created_at": "2026-07-03T12:00:00Z",
  "updated_at": "2026-07-03T12:00:02Z"
}
```
