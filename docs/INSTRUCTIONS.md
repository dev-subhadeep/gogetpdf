# Bruno Request Instructions

Start the server first:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server
```

## 1. Create PDF Job

Method:

```text
POST
```

Endpoint:

```text
http://localhost:7878/v1/pdfs
```

Header:

```text
Content-Type: application/json
```

Body type:

```text
JSON
```

Body:

```json
{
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
      "email": "accounts@acme.example",
      "phone": "+91 91234 56789",
      "address": "456 Client Street, Bengaluru"
    },
    "items": [
      {
        "description": "PDF template design",
        "quantity": 1,
        "unit_price": 12000
      },
      {
        "description": "Maroto integration",
        "quantity": 1,
        "unit_price": 18000
      },
      {
        "description": "Automated PDF generation workflow",
        "quantity": 2,
        "unit_price": 7500
      }
    ],
    "tax_rate": 0.18,
    "notes": "Payment is due within 14 days. Thank you for your business."
  }
}
```

Expected response:

```json
{
  "attempts": 0,
  "created_at": "2026-07-03T12:00:00Z",
  "id": "pdf_...",
  "retention_expires_at": "2026-08-02T12:00:00Z",
  "status": "queued",
  "template_id": "invoice_basic_v1",
  "updated_at": "2026-07-03T12:00:00Z"
}
```

Copy the `id` value from the response.

## 2. Poll Job Status

Method:

```text
GET
```

Endpoint:

```text
http://localhost:7878/v1/pdfs/pdf_REPLACE_WITH_ID
```

When the worker finishes, the response becomes:

```json
{
  "attempts": 1,
  "created_at": "2026-07-03T12:00:00Z",
  "expires_at": "2026-07-03T13:00:00Z",
  "id": "pdf_...",
  "retention_expires_at": "2026-08-02T12:00:00Z",
  "status": "ready",
  "template_id": "invoice_basic_v1",
  "updated_at": "2026-07-03T12:00:02Z",
  "url": "http://localhost:9000/generated-pdfs/..."
}
```

The `url` field is the signed MinIO download URL for the generated PDF.

## Health Check

Method:

```text
GET
```

Endpoint:

```text
http://localhost:7878/healthz
```

Expected response:

```json
{
  "status": "ok"
}
```
