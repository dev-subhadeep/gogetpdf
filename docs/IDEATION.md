# Backend Conversion Triage And Ideation

## Goal

Convert the current Go CLI PDF generator into a scalable backend service that can generate PDFs from multiple templates.

The target behavior:

- The service exposes an endpoint that accepts a template key and dynamic data.
- Each PDF template is identified by an alphanumeric key.
- The request body carries variables used to populate the selected template.
- The backend generates the PDF dynamically.
- The endpoint returns a link to the generated PDF file.

No implementation has been done for this yet. This document is a triage and design note only.

## Confirmed Product And Architecture Decisions

These answers have been provided and should now drive the backend design:

- PDF generation should be synchronous for the first version.
- Generated PDFs should be stored in a MinIO bucket and returned through signed links.
- Generated PDFs should be retained for 30 days.
- Template metadata should live in Turso/SQL.
- Expected request volume is about 100 requests per second.
- Maximum acceptable PDF generation time is 10 seconds.
- Maximum request body size is 200 KB.
- Templates need support for custom fonts, images, logos, and other external assets.
- Clients should be able to list only the templates they have access to.
- Failed PDF generations should be retried once.

The important consequence is that this is no longer just a small HTTP wrapper around the CLI. It needs a real service boundary around templates, access control, storage, metadata, and observability from the first backend version.

## Current State

The project is currently a single command-line app.

Current flow:

```text
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
        |
        v
buildInvoicePDF()
        |
        v
Maroto generates one hardcoded invoice template
        |
        v
sample.pdf is written to local disk
```

Current limitations:

- There is no HTTP server.
- There is only one template.
- The template is hardcoded in `main.go`.
- The invoice data is hardcoded in `sampleItems()` and `billingDetails()`.
- There is no request validation.
- There is no generated-file storage strategy beyond writing to the local filesystem.
- There is no database or template registry.
- There is no public or authenticated URL layer for generated PDFs.

## Main Architectural Shift

The app needs to move from:

```text
CLI command -> hardcoded data -> hardcoded template -> local PDF
```

To:

```text
HTTP request -> template lookup -> payload validation -> dynamic PDF generation -> file storage -> PDF link response
```

## Proposed Backend Flow

Recommended first backend flow:

```text
POST /v1/pdfs
        |
        v
Parse request body
        |
        v
Validate template key
        |
        v
Find template renderer from registry
        |
        v
Validate variables for that template
        |
        v
Generate PDF with Maroto
        |
        v
Store generated PDF
        |
        v
Return JSON response containing a file link
```

Updated first-version flow based on the answered questions:

```text
POST /v1/pdfs
        |
        v
Authenticate caller
        |
        v
Limit request body to 200 KB
        |
        v
Parse request body
        |
        v
Validate template key format
        |
        v
Load template metadata from Turso/SQL
        |
        v
Verify caller has access to this template
        |
        v
Load renderer and required assets
        |
        v
Validate template-specific variables
        |
        v
Generate PDF synchronously with a 10-second timeout
        |
        v
If generation fails, retry once
        |
        v
Upload generated PDF to MinIO
        |
        v
Create signed URL
        |
        v
Persist generation metadata with 30-day expiry
        |
        v
Return JSON response containing the signed PDF link
```

Example request shape:

```json
{
  "template_key": "invoice_basic_v1",
  "data": {
    "invoice_number": "INV-2026-001",
    "invoice_date": "2026-07-03",
    "due_date": "2026-07-17",
    "seller": {
      "name": "GoGetPDF",
      "email": "hello@example.com",
      "phone": "+91 98765 43210"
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
}
```

Example response shape:

```json
{
  "id": "pdf_01jz6a4k2s7d8f9g0h1j2k3m4n",
  "template_key": "invoice_basic_v1",
  "status": "ready",
  "url": "https://minio.example.com/generated-pdfs/pdf_01jz6a4k2s7d8f9g0h1j2k3m4n.pdf?...",
  "expires_at": "2026-07-03T12:15:00Z",
  "retention_expires_at": "2026-08-02T12:00:00Z"
}
```

## Template Identification

Each template should have an alphanumeric key.

Recommended key format:

```text
^[a-zA-Z0-9_-]+$
```

Examples:

```text
invoice_basic_v1
invoice_modern_v1
receipt_simple_v1
statement_compact_v2
```

Recommendation:

- Include versioning in the key.
- Never silently change an existing template key's visual contract.
- Add a new key for breaking layout or data-schema changes.

Good:

```text
invoice_basic_v1
invoice_basic_v2
```

Risky:

```text
invoice
```

Without versioning, old API clients may receive visually different PDFs after a deploy.

## Template Registry

The backend needs a registry that maps template keys to renderers, but template metadata should come from Turso/SQL.

Conceptually:

```text
template_key -> renderer
```

Example:

```text
invoice_basic_v1 -> InvoiceBasicRenderer
receipt_simple_v1 -> ReceiptSimpleRenderer
```

The registry should answer:

- Does this template key exist?
- What request data shape does this template expect?
- Which renderer generates the PDF?
- Is this template active or deprecated?

For the first implementation, keep renderer registration in code but store template metadata in Turso/SQL.

This means there are two related concepts:

```text
Code registry:
template_key -> renderer implementation

Database metadata:
template_key -> display name, version, status, schema, owner/access data, asset references
```

The code registry answers which Go renderer should run. The database answers whether a template exists, whether it is active, who can access it, and which assets or schema version it uses.

Later, this can move to:

- Config-backed template registration.
- Admin-managed template lifecycle.

Required metadata fields should include:

- `template_key`
- `name`
- `version`
- `status`
- `renderer_key`
- `schema_version`
- `created_at`
- `updated_at`
- `deprecated_at`

Access-related metadata should include either direct ownership or a join table:

```text
template_access
  template_key
  tenant_id/client_id/user_id
  permission
```

## Dynamic Variables

The request body must hold template variables.

Important design decision:

- Avoid passing raw unstructured data directly into PDF rendering.
- Decode and validate template-specific data before rendering.

For example, `invoice_basic_v1` should map to a typed input model:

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

Benefits:

- Missing fields can be rejected clearly.
- Numeric fields can be validated.
- Template renderers do not need to defend against arbitrary JSON everywhere.
- The code remains maintainable as template count grows.

## Validation Requirements

Validation should happen before PDF generation.

Minimum validation:

- `template_key` is required.
- `template_key` matches the allowed alphanumeric format.
- The template exists and is active.
- The caller has access to the selected template.
- Required variables are present.
- Numeric values are valid.
- Arrays are within reasonable limits.
- Strings have maximum lengths.
- Dates are in accepted formats.
- The request body is at most 200 KB.
- Asset references belong to the selected template or caller.

Example failures:

```json
{
  "error": "invalid_template_key",
  "message": "Template key must contain only letters, numbers, underscores, or hyphens."
}
```

```json
{
  "error": "validation_failed",
  "message": "Invoice requires at least one line item."
}
```

## Endpoint Design

Recommended MVP endpoint:

```text
POST /v1/pdfs
```

Request:

```json
{
  "template_key": "invoice_basic_v1",
  "data": {}
}
```

Response:

```json
{
  "id": "pdf_...",
  "status": "ready",
  "url": "...",
  "expires_at": "...",
  "retention_expires_at": "..."
}
```

For the first version, generation should be synchronous. The service should still use request timeouts because the maximum acceptable generation time is 10 seconds.

Recommended synchronous behavior:

- Return `200 OK` if generation succeeds.
- Return `400 Bad Request` for malformed JSON or validation failures.
- Return `401 Unauthorized` if authentication is missing or invalid.
- Return `403 Forbidden` if the caller cannot access the template.
- Return `404 Not Found` if the template key does not exist.
- Return `408 Request Timeout` or `504 Gateway Timeout` if generation exceeds the configured timeout.
- Return `500 Internal Server Error` if generation fails twice.

Additional endpoint now required:

```text
GET /v1/templates
```

This endpoint should return only templates the caller can access.

Example:

```json
{
  "templates": [
    {
      "template_key": "invoice_basic_v1",
      "name": "Basic Invoice",
      "version": "1",
      "status": "active"
    }
  ]
}
```

Future scalable model:

```text
POST /v1/pdfs
        |
        v
Return 202 Accepted with job id
        |
        v
Worker generates PDF asynchronously
        |
        v
Client polls GET /v1/pdfs/{id}
```

Potential async endpoints:

```text
POST /v1/pdfs
GET /v1/pdfs/{id}
GET /v1/pdfs/{id}/download
```

## PDF File Link Strategy

The service must return a PDF file link.

Decision:

- Store generated PDFs in MinIO.
- Return signed links.
- Retain generated PDFs for 30 days.

### Option 1: Local Filesystem

Store PDFs under a local directory, such as:

```text
storage/generated-pdfs/{id}.pdf
```

Pros:

- Simple.
- Good for local development.
- No external infrastructure.

Cons:

- Not good for multi-instance deployment.
- Files can disappear if the container or VM is replaced.
- Requires careful static file serving.
- Does not satisfy the signed MinIO link requirement.

### Option 2: Object Storage

Store PDFs in S3-compatible storage. For this project, that means MinIO.

Pros:

- Scales better.
- Works across multiple backend instances.
- Can return signed URLs.
- Easier retention and lifecycle policies.

Cons:

- Requires external infrastructure.
- More configuration.

Recommendation:

- Use MinIO for the backend version.
- Keep a storage interface anyway, so tests can use an in-memory or filesystem fake.
- Store generated PDFs under a prefix that supports lifecycle cleanup.

Recommended object key shape:

```text
generated-pdfs/{tenant_id}/{yyyy}/{mm}/{dd}/{pdf_id}.pdf
```

Recommended signed URL behavior:

- Signed URL expiry should be much shorter than file retention.
- A practical default is 15 minutes to 1 hour.
- The PDF object itself remains in MinIO for 30 days.
- The client can request a fresh signed URL while the PDF is retained, if the API supports lookup by ID.

## Storage Interface Boundary

The backend should not let renderers decide where files are saved.

Recommended separation:

```text
Renderer generates PDF bytes or a temporary file
        |
        v
Storage service saves it
        |
        v
Storage service returns URL or storage key
```

This separation keeps PDF layout code independent from deployment storage choices.

For MinIO, the storage service should own:

- Bucket name.
- Object key generation.
- Upload.
- Content type, usually `application/pdf`.
- Signed URL generation.
- Retention metadata.
- Deletion or lifecycle coordination.

## Suggested Package Shape

Possible future structure:

```text
.
├── cmd
│   └── server
│       └── main.go
├── internal
│   ├── api
│   │   ├── handlers.go
│   │   └── routes.go
│   ├── auth
│   │   └── auth.go
│   ├── db
│   │   ├── db.go
│   │   └── migrations
│   │       └── 001_initial.sql
│   ├── pdf
│   │   ├── generator.go
│   │   ├── registry.go
│   │   ├── assets.go
│   │   └── templates
│   │       ├── invoice_basic_v1.go
│   │       └── receipt_simple_v1.go
│   ├── storage
│   │   ├── storage.go
│   │   ├── minio.go
│   │   └── fake.go
│   ├── templates
│   │   ├── repository.go
│   │   └── access.go
│   └── validation
│       └── validation.go
├── docs
│   ├── IDEATION.md
│   └── TUT.md
├── go.mod
└── go.sum
```

The current `main.go` can eventually be split into:

- HTTP server entrypoint.
- PDF generator service.
- Template-specific renderer.
- Shared Maroto styling helpers.
- Storage service.
- Turso/SQL repository for template metadata and generation records.
- Access-control checks for template listing and generation.
- MinIO-backed asset and generated-PDF storage.

## Template Renderer Design

Each template should expose a consistent rendering contract.

Conceptually:

```text
Render(ctx, data) -> PDF bytes or document
```

The renderer should be responsible for:

- Converting validated template data into Maroto rows and columns.
- Applying template-specific styling.
- Handling page headers and footers.
- Resolving template assets through an asset provider.
- Returning generation errors.

The renderer should not be responsible for:

- HTTP parsing.
- Authentication.
- File storage.
- Public URL creation.
- Job orchestration.

Because templates need custom fonts, images, logos, and external assets, renderers should not directly read arbitrary paths or URLs. They should request assets from an asset provider that enforces ownership and template access.

Recommended asset flow:

```text
Template metadata references asset IDs or object keys
        |
        v
Renderer asks asset provider for needed asset bytes/path
        |
        v
Asset provider fetches from approved storage
        |
        v
Renderer embeds asset into Maroto document
```

Assets should be treated as part of the template contract. If a template version uses a specific logo, font, or background, that asset reference should be stable for that template version.

## Synchronous Versus Asynchronous Generation

### Synchronous MVP

The request waits until the PDF is generated and stored.

```text
POST /v1/pdfs -> 200 OK with URL
```

This is acceptable if:

- PDFs generate quickly.
- Traffic is low or moderate.
- Template rendering is CPU-light.
- The caller expects immediate output.

### Asynchronous Scalable Version

The request creates a job.

```text
POST /v1/pdfs -> 202 Accepted with job id
GET /v1/pdfs/{id} -> status and URL
```

This is better if:

- PDFs can be large.
- Generation can take several seconds.
- The service receives spikes.
- Retries and job tracking matter.
- Worker autoscaling is required.

Recommendation:

- Build the first version synchronously, as decided.
- Enforce a 10-second generation timeout.
- Keep generation behind a service interface so async jobs can be introduced later if 100 requests per second creates CPU pressure.

The 100 requests-per-second target makes synchronous generation risky if each request performs heavy PDF rendering. The initial architecture should include:

- HTTP server timeouts.
- A bounded generation worker pool or semaphore.
- Backpressure when the service is saturated.
- Metrics for queue wait time and render time.
- Horizontal scaling assumptions with shared MinIO and Turso/SQL.

Without a concurrency limit, 100 simultaneous PDF generations could exhaust CPU or memory.

## Retry Strategy

Failed PDF generations should be retried once.

Recommended behavior:

- Retry only generation or storage failures that are likely transient.
- Do not retry validation failures.
- Do not retry unknown template keys or authorization failures.
- Log both the first failure and final outcome.
- Return failure only after the second attempt fails.

For synchronous MVP:

```text
Attempt 1
  |
  | failure
  v
Attempt 2
  |
  v
return success or final error
```

If async processing is added later, the same retry policy can move into the job worker.

## Database Requirements

Turso/SQL should store template metadata, template access rules, and generated PDF records.

Recommended tables:

```text
templates
  template_key
  name
  version
  renderer_key
  schema_version
  status
  created_at
  updated_at
  deprecated_at

template_access
  id
  template_key
  principal_type
  principal_id
  permission
  created_at

template_assets
  id
  template_key
  asset_type
  storage_key
  checksum
  created_at

pdf_generations
  id
  template_key
  principal_id
  minio_bucket
  minio_object_key
  status
  attempts
  generated_at
  retention_expires_at
```

Turso should not store generated PDF binaries. It should store metadata and object keys only.

## Capacity Notes

Given the target of 100 requests per second and a maximum generation time of 10 seconds, the theoretical worst-case concurrency can become high:

```text
100 requests/second * 10 seconds = 1000 in-flight generations
```

That is too much for a naive single-process renderer. The first implementation should therefore include either:

- A conservative per-instance generation concurrency limit.
- Horizontal scaling with shared MinIO/Turso.
- Clear `429 Too Many Requests` or `503 Service Unavailable` responses when saturated.

This does not require async jobs immediately, but it does require backpressure.

## Retention And Cleanup

Generated PDFs should be retained for 30 days.

Recommended approach:

- Store `retention_expires_at` in `pdf_generations`.
- Configure MinIO bucket lifecycle expiration if available.
- Also provide an application cleanup task as a fallback.
- Do not rely only on signed URL expiry; signed URL expiry controls access, not object deletion.

The signed URL expiry and file retention are separate:

```text
Signed URL expiry: minutes or hours
Object retention: 30 days
```

## Operational Risks

Important risks to handle before production:

- Large request bodies causing memory pressure.
- Huge item arrays causing slow PDF generation.
- Generated PDFs accumulating in MinIO if retention cleanup fails.
- No cleanup or retention policy.
- Filename collisions.
- Unauthenticated access to generated PDFs.
- Template changes breaking old clients.
- Insufficient observability for failed generations.
- PII or financial data in logs.
- PDF links remaining public forever.
- Turso latency or outages blocking template lookup.
- MinIO upload or signing failures blocking successful responses.
- Asset fetch failures causing template-specific generation failures.
- 100 requests per second overwhelming CPU if generation concurrency is unbounded.
- Signed URL expiry being confused with 30-day object retention.

## Security Considerations

Minimum security requirements:

- Limit request body size.
- Validate template keys strictly.
- Do not use user input directly as a file path.
- Generate server-side file IDs.
- Avoid logging full request payloads if they contain private data.
- Use signed URLs for generated PDF access.
- Add rate limiting before exposing publicly.
- Add authentication if PDFs contain customer, invoice, or financial data.
- Enforce template access checks before generation.
- Enforce template access checks before listing templates.
- Never allow request data to specify arbitrary asset paths.

## Observability

The backend should log structured events:

- Request received.
- Template key selected.
- Validation failed.
- Generation started.
- Generation succeeded.
- Generation failed.
- File stored.

Useful metrics:

- PDF generation latency.
- PDF generation retry count.
- PDF generation failures by template key.
- Request count by template key.
- Generated PDF size.
- Storage failures.
- Validation failure count.
- MinIO upload latency.
- Signed URL generation failures.
- Turso query latency.
- Template access denial count.
- Generation concurrency and saturation count.

## Migration Plan

Recommended sequence:

1. Extract current invoice generation into a reusable renderer function.
2. Replace hardcoded invoice data with a typed input struct.
3. Add a code-level template renderer registry with `invoice_basic_v1`.
4. Add Turso/SQL schema for templates, access rules, assets, and generation records.
5. Add an HTTP server with `POST /v1/pdfs`.
6. Add authentication and access-control plumbing.
7. Add request parsing with a 200 KB body limit.
8. Add template lookup and access validation.
9. Generate the PDF dynamically from request data with a 10-second timeout.
10. Add one retry for transient generation/storage failures.
11. Upload generated PDFs to MinIO.
12. Return a signed MinIO URL.
13. Persist generation metadata with a 30-day retention timestamp.
14. Add `GET /v1/templates` scoped to caller access.
15. Add tests around validation, registry lookup, access checks, generation, retry behavior, and storage.
16. Add cleanup or MinIO lifecycle configuration for 30-day retention.
17. Add one more template to prove the registry abstraction.
18. Reassess async job processing after measuring generation latency under load.

## MVP Recommendation

For the first backend version, keep scope tight:

- Use Go standard `net/http` unless a router becomes necessary.
- Use one endpoint: `POST /v1/pdfs`.
- Add `GET /v1/templates` because clients need access-scoped template discovery.
- Use a code-level template renderer registry.
- Use Turso/SQL for template metadata and access rules.
- Use typed structs per template.
- Keep `invoice_basic_v1` as the first template.
- Save generated PDFs to MinIO.
- Return signed MinIO URLs.
- Add a 200 KB request body size limit.
- Add a 10-second generation timeout.
- Retry failed generation once when the failure is transient.
- Store generation metadata and 30-day retention expiry.
- Add clear validation errors.

This gives a working backend without prematurely adding queues. Turso/SQL and MinIO are no longer optional because they are part of the stated requirements.

## Open Questions

Before coding, these decisions should be made:

- Should PDF generation be synchronous for the first version? Answer: yes.
- Should generated PDFs be public links, signed links, or authenticated downloads? Answer: signed links from a MinIO bucket.
- How long should generated PDFs be retained? Answer: 30 days.
- Should template metadata live in code, config, or a database? Answer: database, specifically Turso/SQL.
- What is the expected request volume? Answer: 100 requests per second.
- What is the maximum acceptable PDF generation time? Answer: 10 seconds.
- What is the maximum allowed request size? Answer: 200 KB.
- Do templates need custom fonts, images, logos, or external assets? Answer: yes.
- Should clients be able to list available templates? Answer: yes, but only the templates they have access to.
- Should failed PDF generations be retried? Answer: yes, but only once.

Remaining open questions:

- What authentication model should identify the caller: API key, JWT, session, or service-to-service token?
- What is the access-control unit: user, tenant, organization, project, or API key?
- How long should signed URLs remain valid?
- Should generated PDFs be retrievable again by ID within the 30-day retention period?
- Should the service store the original request payload, a redacted version, or only metadata?
- Should template schemas be represented as JSON Schema, Go validation code, or both?
- Where should template assets be uploaded and managed?
- Should custom fonts and logos be shared across templates or versioned per template?
- What MinIO bucket naming and environment separation should be used?
- What response should be returned when the generation concurrency limit is reached?

## Immediate Next Step

Do not code yet.

The next useful step is to finalize the MVP contract using the confirmed decisions:

```text
POST /v1/pdfs
```

with:

```json
{
  "template_key": "invoice_basic_v1",
  "data": {}
}
```

and a synchronous response:

```json
{
  "id": "...",
  "status": "ready",
  "url": "signed MinIO URL",
  "expires_at": "signed URL expiry",
  "retention_expires_at": "30-day object expiry"
}
```

Also add:

```text
GET /v1/templates
```

to list only templates the authenticated caller can access.

Once that contract is accepted, implementation can start by extracting the current hardcoded invoice into a typed `invoice_basic_v1` template renderer, adding Turso metadata tables, and wiring MinIO-backed storage.
