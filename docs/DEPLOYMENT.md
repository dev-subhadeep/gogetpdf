# Production Deployment

This guide deploys GoGetPDF on a 1GB RAM / 1 vCPU DigitalOcean droplet with Caddy as the public reverse proxy.

For this droplet size, prefer a compiled binary managed by `systemd` instead of Docker. It uses less memory and is simpler to operate on a small VPS.

## Target Architecture

```text
Internet
  -> Caddy HTTPS reverse proxy
  -> GoGetPDF on localhost:7878
  -> Turso for job queue/database
  -> MinIO/S3-compatible object storage for PDFs
```

Recommended for 1GB RAM:

- Run GoGetPDF on the droplet.
- Use Turso remotely.
- Use remote MinIO/S3-compatible storage if possible.
- Avoid running MinIO on the same 1GB droplet for production.

## 1. Prepare The Droplet

SSH into the droplet:

```bash
ssh root@YOUR_SERVER_IP
```

Update packages:

```bash
apt update
apt upgrade -y
```

Install required packages:

```bash
apt install -y git build-essential curl ca-certificates
```

GoGetPDF uses Turso's `go-libsql` driver, which requires CGO. That is why `build-essential` is installed.

## 2. Install Go

Check if Go is already installed:

```bash
go version
```

If Go is missing or too old, install the version you use locally. Example:

```bash
cd /tmp
curl -LO https://go.dev/dl/go1.26.4.linux-amd64.tar.gz
rm -rf /usr/local/go
tar -C /usr/local -xzf go1.26.4.linux-amd64.tar.gz
```

Add Go to PATH:

```bash
cat >/etc/profile.d/go.sh <<'EOF'
export PATH=$PATH:/usr/local/go/bin
EOF
source /etc/profile.d/go.sh
```

Verify:

```bash
go version
```

## 3. Create App User

Create a dedicated non-root user:

```bash
useradd --system --create-home --shell /usr/sbin/nologin gogetpdf
```

Create app directories:

```bash
mkdir -p /opt/gogetpdf
mkdir -p /etc/gogetpdf
chown -R gogetpdf:gogetpdf /opt/gogetpdf
chmod 750 /etc/gogetpdf
```

## 4. Upload Or Clone The App

Option A: clone from git if the project is in a repository:

```bash
cd /opt/gogetpdf
git clone YOUR_REPO_URL src
chown -R gogetpdf:gogetpdf /opt/gogetpdf/src
```

Option B: copy the project from your local machine:

```bash
rsync -av --exclude '.env' --exclude '.git' /var/home/subhadeep/workspace/personal/gogetpdf/ root@YOUR_SERVER_IP:/opt/gogetpdf/src/
```

On the server, fix ownership:

```bash
chown -R gogetpdf:gogetpdf /opt/gogetpdf/src
```

## 5. Create Production Env File

Create the env file:

```bash
nano /etc/gogetpdf/gogetpdf.env
```

Use this template:

```bash
APP_ADDR=127.0.0.1:7878

MINIO_ENDPOINT=YOUR_MINIO_OR_S3_ENDPOINT
MINIO_ACCESS_KEY=YOUR_ACCESS_KEY
MINIO_SECRET_KEY=YOUR_SECRET_KEY
MINIO_BUCKET=generated-pdfs
MINIO_USE_SSL=true
MINIO_SIGNED_URL_EXPIRY=1h

DB_URL=libsql://YOUR_TURSO_DATABASE.turso.io
DB_TOKEN=YOUR_TURSO_TOKEN

WORKER_CONCURRENCY=1
WORKER_POLL_DELAY=1s
WORKER_LOCK_TTL=5m
```

Important settings for a 1GB droplet:

- `APP_ADDR=127.0.0.1:7878` keeps the app private behind Caddy.
- `WORKER_CONCURRENCY=1` avoids memory/CPU spikes.
- `MINIO_USE_SSL=true` for remote production object storage.

Secure the env file:

```bash
chown root:gogetpdf /etc/gogetpdf/gogetpdf.env
chmod 640 /etc/gogetpdf/gogetpdf.env
```

## 6. Build The Binary

Build on the droplet:

```bash
cd /opt/gogetpdf/src
CGO_ENABLED=1 go build -buildvcs=false -o /opt/gogetpdf/gogetpdf ./cmd/server
```

Set ownership and permissions:

```bash
chown gogetpdf:gogetpdf /opt/gogetpdf/gogetpdf
chmod 750 /opt/gogetpdf/gogetpdf
```

Test manually once:

```bash
set -a
. /etc/gogetpdf/gogetpdf.env
set +a
/opt/gogetpdf/gogetpdf
```

You should see:

```text
database migrations applied
server listening on 127.0.0.1:7878
```

Stop it with `Ctrl+C` after confirming it starts.

## 7. Create systemd Service

Create the service file:

```bash
nano /etc/systemd/system/gogetpdf.service
```

Paste:

```ini
[Unit]
Description=GoGetPDF PDF generation service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=gogetpdf
Group=gogetpdf
WorkingDirectory=/opt/gogetpdf
EnvironmentFile=/etc/gogetpdf/gogetpdf.env
ExecStart=/opt/gogetpdf/gogetpdf
Restart=always
RestartSec=5
TimeoutStopSec=20

NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ProtectHome=true
ReadWritePaths=/opt/gogetpdf

MemoryMax=700M
CPUQuota=90%

[Install]
WantedBy=multi-user.target
```

Reload systemd:

```bash
systemctl daemon-reload
```

Enable and start:

```bash
systemctl enable gogetpdf
systemctl start gogetpdf
```

Check status:

```bash
systemctl status gogetpdf --no-pager
```

Check logs:

```bash
journalctl -u gogetpdf -f
```

## 8. Configure Caddy

Assuming Caddy is already installed, edit the Caddyfile:

```bash
nano /etc/caddy/Caddyfile
```

Use this configuration:

```caddyfile
YOUR_DOMAIN.com {
    encode zstd gzip

    reverse_proxy 127.0.0.1:7878

    header {
        X-Content-Type-Options nosniff
        X-Frame-Options DENY
        Referrer-Policy no-referrer
    }
}
```

If this API is under a subdomain, use something like:

```caddyfile
api.YOUR_DOMAIN.com {
    encode zstd gzip
    reverse_proxy 127.0.0.1:7878
}
```

Validate Caddy config:

```bash
caddy validate --config /etc/caddy/Caddyfile
```

Reload Caddy:

```bash
systemctl reload caddy
```

## 9. Firewall

Allow SSH, HTTP, and HTTPS only:

```bash
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw enable
ufw status
```

Do not expose port `7878` publicly. Caddy should be the only public entrypoint.

## 10. Verify Production

Check local app health from the droplet:

```bash
curl http://127.0.0.1:7878/healthz
```

Expected:

```json
{"status":"ok"}
```

Check public health through Caddy:

```bash
curl https://YOUR_DOMAIN.com/healthz
```

Create a PDF job:

```bash
curl -X POST https://YOUR_DOMAIN.com/v1/pdfs \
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
  }'
```

Copy the returned `id`, then poll:

```bash
curl https://YOUR_DOMAIN.com/v1/pdfs/pdf_REPLACE_WITH_ID
```

When ready, the response includes `url`.

## 11. Deployment Updates

When you deploy new code:

```bash
cd /opt/gogetpdf/src
git pull
CGO_ENABLED=1 go build -buildvcs=false -o /opt/gogetpdf/gogetpdf.new ./cmd/server
chown gogetpdf:gogetpdf /opt/gogetpdf/gogetpdf.new
chmod 750 /opt/gogetpdf/gogetpdf.new
mv /opt/gogetpdf/gogetpdf.new /opt/gogetpdf/gogetpdf
systemctl restart gogetpdf
systemctl status gogetpdf --no-pager
```

Check logs:

```bash
journalctl -u gogetpdf -n 100 --no-pager
```

## 12. Operational Checks

Memory usage:

```bash
systemctl status gogetpdf --no-pager
free -h
```

Service logs:

```bash
journalctl -u gogetpdf -f
```

Caddy logs:

```bash
journalctl -u caddy -f
```

Open port check:

```bash
ss -ltnp
```

Expected public listeners:

- `:80` by Caddy
- `:443` by Caddy
- `127.0.0.1:7878` by GoGetPDF

## 13. Production Notes For 1GB RAM

Keep these settings conservative:

```bash
WORKER_CONCURRENCY=1
```

Increase to `2` only after watching memory and CPU under real traffic.

Avoid these on the same 1GB droplet:

- Running MinIO locally
- Running a local database
- Large concurrent PDF batches
- Very large images/fonts inside PDFs

If traffic grows, the first upgrades should be:

1. Move object storage to managed S3/MinIO if not already remote.
2. Upgrade droplet to 2GB RAM.
3. Increase `WORKER_CONCURRENCY` to `2`.
4. Add API authentication/rate limiting before public usage.

## 14. Current Security Gaps To Close Before Public Launch

The current app does not yet enforce API authentication. Before exposing this beyond trusted clients, add one of these:

- API key middleware.
- JWT auth.
- Caddy basic auth for temporary protection.

Temporary Caddy basic auth example:

```bash
caddy hash-password
```

Then add to the Caddy site block:

```caddyfile
basicauth {
    YOUR_USERNAME HASHED_PASSWORD_FROM_CADDY
}
```

Reload Caddy after editing:

```bash
systemctl reload caddy
```
