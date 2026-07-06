package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/dev-subhadeep/gogetpdf/internal/config"
	"github.com/dev-subhadeep/gogetpdf/internal/pdf"
)

import _ "github.com/tursodatabase/go-libsql"

const (
	StatusQueued     = "queued"
	StatusProcessing = "processing"
	StatusReady      = "ready"
	StatusFailed     = "failed"
)

type Job struct {
	ID                 string
	Status             string
	TemplateID         string
	RequestJSON        json.RawMessage
	URL                sql.NullString
	Error              sql.NullString
	Attempts           int
	MaxAttempts        int
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CompletedAt        sql.NullTime
	ExpiresAt          sql.NullTime
	RetentionExpiresAt sql.NullTime
}

type Template struct {
	ID          string
	Name        string
	Description sql.NullString
	Renderer    string
	SchemaJSON  json.RawMessage
	LayoutJSON  json.RawMessage
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Repository struct{ db *sql.DB }

func OpenDB(cfg config.DatabaseConfig) (*sql.DB, error) {
	dsn := cfg.URL
	if cfg.Token != "" && strings.HasPrefix(dsn, "libsql://") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "authToken=" + url.QueryEscape(cfg.Token)
	}
	db, err := sql.Open("libsql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(5)
	db.SetConnMaxIdleTime(30 * time.Second)
	return db, nil
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Migrate(ctx context.Context) error {
	statements := []string{`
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
	`, `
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
	`, `CREATE INDEX IF NOT EXISTS idx_pdf_jobs_queue ON pdf_jobs(status, locked_until, created_at);`}

	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
	}
	if err := r.seedDefaultTemplate(ctx); err != nil {
		return err
	}
	return nil
}

func (r *Repository) seedDefaultTemplate(ctx context.Context) error {
	now := formatTime(time.Now().UTC())
	templates := []Template{
		{
			ID:          pdf.InvoiceTemplateID,
			Name:        "Basic Invoice",
			Description: sql.NullString{String: "Default invoice PDF template.", Valid: true},
			Renderer:    pdf.InvoiceRenderer,
			SchemaJSON:  json.RawMessage(`{"type":"invoice"}`),
			LayoutJSON:  json.RawMessage(`{"renderer":"invoice"}`),
			Active:      true,
		},
		{
			ID:          pdf.ChangeOrderTemplateID,
			Name:        "Change Order",
			Description: sql.NullString{String: "Construction change order PDF template.", Valid: true},
			Renderer:    pdf.ChangeOrderRenderer,
			SchemaJSON:  json.RawMessage(`{"type":"change_order"}`),
			LayoutJSON:  json.RawMessage(`{"renderer":"change_order"}`),
			Active:      true,
		},
	}
	for _, tmpl := range templates {
		active := 0
		if tmpl.Active {
			active = 1
		}
		_, err := r.db.ExecContext(ctx, `INSERT OR IGNORE INTO pdf_templates (id,name,description,renderer,schema_json,layout_json,active,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			tmpl.ID,
			tmpl.Name,
			tmpl.Description.String,
			tmpl.Renderer,
			string(tmpl.SchemaJSON),
			string(tmpl.LayoutJSON),
			active,
			now,
			now,
		)
		if err != nil {
			return fmt.Errorf("seed default template %q: %w", tmpl.ID, err)
		}
	}
	return nil
}

func (r *Repository) GetActiveTemplate(ctx context.Context, id string) (Template, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id,name,description,renderer,schema_json,layout_json,active,created_at,updated_at FROM pdf_templates WHERE id=? AND active=1`, id)
	return scanTemplate(row)
}

func (r *Repository) Create(ctx context.Context, templateID string, requestJSON json.RawMessage) (Job, error) {
	id, err := NewID()
	if err != nil {
		return Job{}, err
	}
	now := time.Now().UTC()
	retention := now.Add(30 * 24 * time.Hour)
	_, err = r.db.ExecContext(ctx, `INSERT INTO pdf_jobs (id,status,template_id,request_json,max_attempts,created_at,updated_at,retention_expires_at) VALUES (?,?,?,?,?,?,?,?)`, id, StatusQueued, templateID, string(requestJSON), 3, formatTime(now), formatTime(now), formatTime(retention))
	if err != nil {
		return Job{}, fmt.Errorf("create job: %w", err)
	}
	return r.Get(ctx, id)
}

func (r *Repository) Get(ctx context.Context, id string) (Job, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id,status,template_id,request_json,url,error,attempts,max_attempts,created_at,updated_at,completed_at,expires_at,retention_expires_at FROM pdf_jobs WHERE id=?`, id)
	return scanJob(row)
}

func (r *Repository) ClaimNext(ctx context.Context, workerID string, lockTTL time.Duration) (Job, bool, error) {
	now := time.Now().UTC()
	deadline := now.Add(lockTTL)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, false, err
	}
	defer tx.Rollback()

	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM pdf_jobs WHERE status=? AND attempts < max_attempts AND (locked_until IS NULL OR locked_until < ?) ORDER BY created_at LIMIT 1`, StatusQueued, formatTime(now)).Scan(&id)
	if err == sql.ErrNoRows {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}

	res, err := tx.ExecContext(ctx, `UPDATE pdf_jobs SET status=?, attempts=attempts+1, locked_by=?, locked_until=?, updated_at=? WHERE id=? AND status=?`, StatusProcessing, workerID, formatTime(deadline), formatTime(now), id, StatusQueued)
	if err != nil {
		return Job{}, false, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return Job{}, false, nil
	}
	if err := tx.Commit(); err != nil {
		return Job{}, false, err
	}
	job, err := r.Get(ctx, id)
	return job, true, err
}

func (r *Repository) MarkReady(ctx context.Context, id, signedURL string, expiresAt time.Time) error {
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx, `UPDATE pdf_jobs SET status=?, url=?, error=NULL, locked_by=NULL, locked_until=NULL, updated_at=?, completed_at=?, expires_at=? WHERE id=?`, StatusReady, signedURL, formatTime(now), formatTime(now), formatTime(expiresAt), id)
	return err
}

func (r *Repository) MarkFailed(ctx context.Context, id string, cause error) error {
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx, `UPDATE pdf_jobs SET status=CASE WHEN attempts >= max_attempts THEN ? ELSE ? END, error=?, locked_by=NULL, locked_until=NULL, updated_at=?, completed_at=CASE WHEN attempts >= max_attempts THEN ? ELSE completed_at END WHERE id=?`, StatusFailed, StatusQueued, cause.Error(), formatTime(now), formatTime(now), id)
	return err
}

type scanner interface{ Scan(dest ...any) error }

func scanJob(row scanner) (Job, error) {
	var j Job
	var request string
	var created, updated string
	var completed, expires, retention sql.NullString
	err := row.Scan(&j.ID, &j.Status, &j.TemplateID, &request, &j.URL, &j.Error, &j.Attempts, &j.MaxAttempts, &created, &updated, &completed, &expires, &retention)
	if err != nil {
		return Job{}, err
	}
	j.RequestJSON = json.RawMessage(request)
	j.CreatedAt = parseTime(created)
	j.UpdatedAt = parseTime(updated)
	j.CompletedAt = nullTime(completed)
	j.ExpiresAt = nullTime(expires)
	j.RetentionExpiresAt = nullTime(retention)
	return j, nil
}

func scanTemplate(row scanner) (Template, error) {
	var t Template
	var schema, layout string
	var active int
	var created, updated string
	err := row.Scan(&t.ID, &t.Name, &t.Description, &t.Renderer, &schema, &layout, &active, &created, &updated)
	if err != nil {
		return Template{}, err
	}
	t.SchemaJSON = json.RawMessage(schema)
	t.LayoutJSON = json.RawMessage(layout)
	t.Active = active == 1
	t.CreatedAt = parseTime(created)
	t.UpdatedAt = parseTime(updated)
	return t, nil
}

func NewID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "pdf_" + hex.EncodeToString(buf), nil
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func parseTime(v string) time.Time  { t, _ := time.Parse(time.RFC3339Nano, v); return t }
func nullTime(v sql.NullString) sql.NullTime {
	if !v.Valid {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: parseTime(v.String), Valid: true}
}
