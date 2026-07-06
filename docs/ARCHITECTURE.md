# GoGetPDF Architecture

GoGetPDF is an async PDF generation service. The HTTP API accepts invoice data, stores a durable generation job in Turso, background workers render the PDF with Maroto, the PDF is uploaded to MinIO/S3-compatible object storage, and the API returns job status plus a signed download URL when generation is complete.

## System Shape

```text
Client
  -> HTTP API
     -> Turso/libSQL pdf_jobs table
     -> Worker pool in same process
        -> Maroto PDF renderer
        -> MinIO/S3-compatible object storage
  <- Poll status and signed PDF URL
```

The app currently runs as one Go process. That process owns both the HTTP server and the worker pool. The queue is durable because job state is stored in Turso, not in memory.

## Runtime Startup

Startup happens in `cmd/server/main.go`.

1. `.env` is loaded with `godotenv.Load()` if present.
2. The `-mode` flag decides whether to run the HTTP server or one-off CLI rendering.
3. In server mode, `config.Load()` reads and validates environment variables.
4. `jobs.OpenDB()` opens a libSQL/Turso database connection.
5. `repo.Migrate()` creates the `pdf_templates` and `pdf_jobs` tables and queue index if missing.
6. `storage.NewMinIO()` creates a MinIO client.
7. `jobs.NewWorkerPool(...).Start(ctx)` starts background worker goroutines.
8. `httpapi.NewServer(repo).Routes()` wires the HTTP routes.
9. `http.Server` listens on `APP_ADDR` and shuts down on `SIGINT` or `SIGTERM`.

CLI mode is still available for local renderer testing. It renders `pdf.SampleInvoiceData()` directly to a local file and does not use Turso, MinIO, or the HTTP API.

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```

## Request Flow

```text
POST /v1/pdfs
  -> limit body to 200 KB
  -> decode JSON with unknown fields disallowed
  -> accept template_id, with template_key as fallback
  -> require an active row in pdf_templates
  -> require a renderer supported by this binary
  -> unmarshal data into the renderer-specific model
  -> validate renderer-specific fields and constraints
  -> insert queued job in Turso
  <- 202 Accepted with job state

Worker loop
  -> claim next queued job with a DB lock window
  -> load the job template and renderer
  -> unmarshal stored request_json into the renderer-specific model
  -> render PDF bytes in memory with Maroto
  -> ensure MinIO bucket exists
  -> upload PDF object
  -> create signed GET URL
  -> mark job ready with url and expires_at

GET /v1/pdfs/{id}
  -> load job by id from Turso
  <- current job status and metadata
```

Clients do not receive the PDF synchronously from `POST /v1/pdfs`. They receive a job ID immediately, then poll `GET /v1/pdfs/{id}` until the job becomes `ready` or `failed`.

## HTTP API

The API layer lives in `internal/httpapi/server.go` and uses Go's standard `net/http` mux.

Routes:

```text
GET  /healthz       Returns {"status":"ok"}
POST /v1/pdfs       Creates an async PDF job
GET  /v1/pdfs/{id}  Reads job status/result
```

Create request shape:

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
      }
    ],
    "tax_rate": 0.18,
    "notes": "Payment is due within 14 days."
  }
}
```

`template_key` is accepted as a fallback input name, but the canonical field is `template_id`.

Create response:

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

Errors are JSON objects with `error` and `message` fields. Examples include `invalid_json`, `missing_template_id`, `template_not_found`, `missing_data`, `invalid_template_data`, `validation_failed`, `job_create_failed`, `job_not_found`, and `job_lookup_failed`.

## Template And PDF Rendering

The PDF layer lives in `internal/pdf/`.

Seeded templates:

```text
invoice_basic_v1    -> invoice renderer
change_order_v1     -> change_order renderer
```

Invoice data model:

```text
InvoiceData
  invoice_number
  invoice_date
  due_date
  seller
  buyer
  items
  tax_rate
  notes
```

Validation rules:

- `invoice_number`, `invoice_date`, and `due_date` are required.
- `seller.name` and `buyer.name` are required.
- `items` must contain at least one item and no more than 100 items.
- Each item requires `description`.
- Each item requires `quantity > 0`.
- Each item requires `unit_price` to be non-negative, not NaN, and not infinite.
- `tax_rate` must be between `0` and `1`.

Rendering uses Maroto v2. The generated PDF includes a header, invoice title, buyer/invoice metadata, an item table, subtotal/tax/total rows, notes, footer, and page numbering. PDF bytes are generated in memory and returned to the worker; the API does not stream PDFs directly.

Layout rule for upcoming PDFs: keep generous x-axis padding inside table cells so text and numeric values do not sit too close to row boundaries. Existing renderers keep normal page margins and apply `tableCellXPadding` to table headers, body cells, totals, and empty-state rows.

Change order data model:

```text
ChangeOrderData
  documentNumber
  requestedBy
  projectName
  changeOrderId
  projectTitle
  orderValue
  projectAddress
  owner
  contractor
  requestDate
  changeOrderDescription
  changeOrderReason
  scheduleImpact
  costBreakdown.items
  modifiedTasks.items
  miscellaneous.items
```

The `change_order` renderer creates a construction change order document with project details, description/reason sections, schedule impact, cost breakdown, modified tasks, miscellaneous items, and approval signature lines.

## Queue And Database

The queue layer lives in `internal/jobs/repository.go` and uses Turso/libSQL through `github.com/tursodatabase/go-libsql`.

The application creates these tables automatically on startup:

```sql
CREATE TABLE IF NOT EXISTS pdf_templates (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT,
  renderer TEXT NOT NULL,
  schema_json TEXT NOT NULL DEFAULT '{}',
  layout_json TEXT NOT NULL DEFAULT '{}',
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
```

`repo.Migrate()` seeds `invoice_basic_v1` with the `invoice` renderer and `change_order_v1` with the `change_order` renderer if they are missing.

Additional templates can be inserted as rows:

```sql
INSERT INTO pdf_templates (
  id,
  name,
  description,
  renderer,
  schema_json,
  layout_json,
  active,
  created_at,
  updated_at
) VALUES (
  'invoice_modern_v1',
  'Modern Invoice',
  'Additional invoice template entry.',
  'invoice',
  '{"type":"invoice"}',
  '{"renderer":"invoice"}',
  1,
  strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
  strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
);
```

The current binary supports the `invoice` and `change_order` renderers, and `layout_json` is stored for future renderer configuration rather than interpreted today. Rows with another `renderer` can be stored, but requests using them are rejected until a matching renderer is implemented.

```sql
CREATE TABLE IF NOT EXISTS pdf_jobs (
  id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  template_id TEXT NOT NULL,
  request_json TEXT NOT NULL,
  url TEXT,
  error TEXT,
  attempts INTEGER NOT NULL DEFAULT 0,
  max_attempts INTEGER NOT NULL DEFAULT 3,
  locked_by TEXT,
  locked_until TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  completed_at TEXT,
  expires_at TEXT,
  retention_expires_at TEXT
);
```

Queue index:

```sql
CREATE INDEX IF NOT EXISTS idx_pdf_jobs_queue
ON pdf_jobs(status, locked_until, created_at);
```

Job statuses:

```text
queued       Waiting for a worker
processing   Claimed by a worker
ready        PDF uploaded and signed URL stored
failed       Attempts exhausted
```

Job IDs are generated as `pdf_` plus 16 random bytes encoded as hex.

New jobs start with:

- `status=queued`
- `attempts=0`
- `max_attempts=3`
- `retention_expires_at=created_at + 30 days`

Times are stored as UTC RFC3339Nano strings.

## Worker Behavior

The worker pool lives in `internal/jobs/worker.go`.

Each worker goroutine loops until the process context is canceled:

1. Call `ClaimNext(ctx, workerID, lockTTL)`.
2. If no job is available, sleep for `WORKER_POLL_DELAY`.
3. If a job is claimed, render and store the PDF.
4. On success, call `MarkReady()`.
5. On failure, call `MarkFailed()`.

Claiming uses a transaction:

1. Select the oldest queued job where `attempts < max_attempts` and the lock is empty or expired.
2. Update that row to `processing`.
3. Increment `attempts`.
4. Set `locked_by` and `locked_until`.
5. Commit, then load the full job.

Failure handling:

- If `attempts < max_attempts`, `MarkFailed()` returns the job to `queued` and stores the error text.
- If `attempts >= max_attempts`, `MarkFailed()` marks the job `failed`, stores the error text, clears the lock, and sets `completed_at`.

This means retries happen automatically on later worker polls. The lock window protects against a worker dying mid-job, but the current claim query only selects `queued` jobs. A job left in `processing` after a worker crash is not currently moved back to `queued` by a recovery sweep.

## Object Storage

The storage layer lives in `internal/storage/minio.go`.

`PDFStorage` exposes one operation:

```go
SavePDF(ctx context.Context, pdfID string, pdfBytes []byte) (StoredPDF, error)
```

The MinIO implementation:

1. Checks whether the configured bucket exists.
2. Creates the bucket if it does not exist.
3. Stores the PDF with content type `application/pdf`.
4. Creates a presigned GET URL using `MINIO_SIGNED_URL_EXPIRY`.
5. Returns the signed URL and expiry time to the worker.

Object key format:

```text
generated-pdfs/YYYY/MM/DD/{pdf_id}.pdf
```

The default bucket name is also `generated-pdfs`, so a local object path may look like this:

```text
generated-pdfs/generated-pdfs/2026/07/03/pdf_....pdf
```

The first `generated-pdfs` is the bucket. The second is part of the object key prefix.

## Configuration

Configuration lives in `internal/config/config.go` and is loaded from environment variables. `.env` is loaded automatically for local development.

Required variables:

```bash
MINIO_ENDPOINT=localhost:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
DB_URL=libsql://your-db.turso.io
```

`DB_TOKEN` is required when `DB_URL` starts with `libsql://`.

Variables with defaults:

```bash
APP_ADDR=:7878
MINIO_BUCKET=generated-pdfs
MINIO_USE_SSL=false
MINIO_SIGNED_URL_EXPIRY=1h
WORKER_CONCURRENCY=2
WORKER_POLL_DELAY=1s
WORKER_LOCK_TTL=5m
```

Production on a small droplet should usually use:

```bash
APP_ADDR=127.0.0.1:7878
WORKER_CONCURRENCY=1
MINIO_USE_SSL=true
```

## Package Responsibilities

```text
cmd/server/          Entrypoint, mode selection, startup wiring, graceful shutdown
internal/config/     Environment parsing, defaults, required-variable validation
internal/httpapi/    HTTP routes, request parsing, validation entrypoint, JSON responses
internal/jobs/       Turso queue schema, job repository, worker pool, retries
internal/pdf/        Invoice template model, validation, Maroto rendering
internal/storage/    PDF storage interface and MinIO implementation
docs/                API, server, architecture, deployment notes
bruno/               Local Bruno API request collection
```

## External Dependencies

Direct dependencies:

- `github.com/johnfercher/maroto/v2` for PDF layout/rendering.
- `github.com/joho/godotenv` for local `.env` loading.
- `github.com/minio/minio-go/v7` for object storage and presigned URLs.
- `github.com/tursodatabase/go-libsql` for Turso/libSQL access.

The Turso/libSQL driver requires CGO. Build and run commands should set `CGO_ENABLED=1`.

```bash
CGO_ENABLED=1 go build -buildvcs=false -o gogetpdf ./cmd/server
```

## Deployment Shape

The documented production shape is:

```text
Internet
  -> Caddy HTTPS reverse proxy
  -> GoGetPDF on 127.0.0.1:7878
  -> Turso remote database
  -> Remote MinIO/S3-compatible object storage
```

For a 1GB RAM / 1 vCPU droplet, the recommended approach is a compiled binary managed by `systemd`, not Docker. Keep worker concurrency low and avoid running MinIO or a database on the same small VPS for production.

## Current Limitations And Gaps

- Template metadata can be stored in `pdf_templates`, but only the `invoice` and `change_order` renderers are implemented.
- There is no API authentication or rate limiting yet.
- There is no cleanup process for expired retained jobs or old storage objects.
- Signed URLs expire, but the object may remain in storage until manually deleted or lifecycle rules remove it.
- Jobs stuck in `processing` after a worker crash are not currently recovered by a requeue sweep.
- The health check only reports process liveness; it does not check Turso or MinIO connectivity.
- The API validates invoice and change order data but does not enforce date formats beyond requiring non-empty strings.
