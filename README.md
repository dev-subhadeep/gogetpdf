# GoGetPDF

GoGetPDF is a Go HTTP service that queues PDF generation jobs in Turso, renders invoice PDFs with Maroto in background workers, uploads PDFs to MinIO, and returns signed download URLs.

## Run Server

Configure `.env`, start MinIO, then run:

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server
```

The server listens on `http://localhost:7878` with the included env config.

## API Flow

Create a job:

```text
POST http://localhost:7878/v1/pdfs
```

Poll job status:

```text
GET http://localhost:7878/v1/pdfs/{id}
```

Health check:

```bash
curl http://localhost:7878/healthz
```

## Project Structure

```text
cmd/server/          HTTP server entrypoint
internal/config/     Environment config loading
internal/httpapi/    HTTP routes, request validation, responses
internal/jobs/       Turso-backed durable queue and worker pool
internal/pdf/        Invoice data model, validation, Maroto renderer
internal/storage/    MinIO object storage
docs/                API and architecture docs
```

## Build

`go-libsql` uses CGO, so production builds need CGO enabled:

```bash
CGO_ENABLED=1 go build -buildvcs=false -o gogetpdf ./cmd/server
./gogetpdf
```

## CLI Mode

```bash
CGO_ENABLED=1 go run -buildvcs=false ./cmd/server -mode cli -output sample.pdf
```
