package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/dev-subhadeep/gogetpdf/internal/jobs"
	"github.com/dev-subhadeep/gogetpdf/internal/pdf"
)

const maxRequestBytes = 200 * 1024

type Server struct{ repo *jobs.Repository }

type generatePDFRequest struct {
	TemplateID  string          `json:"template_id"`
	TemplateKey string          `json:"template_key"`
	Data        json.RawMessage `json:"data"`
}
type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func NewServer(repo *jobs.Repository) *Server { return &Server{repo: repo} }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /v1/pdfs", s.createPDF)
	mux.HandleFunc("GET /v1/pdfs/{id}", s.getPDF)
	return mux
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) createPDF(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	defer r.Body.Close()
	var req generatePDFRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON and at most 200 KB.")
		return
	}
	templateID := req.TemplateID
	if templateID == "" {
		templateID = req.TemplateKey
	}
	if templateID == "" {
		writeError(w, http.StatusBadRequest, "missing_template_id", "template_id is required.")
		return
	}
	tmpl, err := s.repo.GetActiveTemplate(r.Context(), templateID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template_not_found", "Template is not available.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template_lookup_failed", "Could not load PDF template.")
		return
	}
	if len(req.Data) == 0 {
		writeError(w, http.StatusBadRequest, "missing_data", "data is required.")
		return
	}
	if err := pdf.ValidateRendererData(tmpl.Renderer, req.Data); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_template_data", "data does not match the selected template renderer.")
		return
	}
	job, err := s.repo.Create(r.Context(), templateID, req.Data)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "job_create_failed", "Could not queue PDF job.")
		return
	}
	writeJSON(w, http.StatusAccepted, responseFromJob(job))
}

func (s *Server) getPDF(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	job, err := s.repo.Get(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job_not_found", "PDF job was not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "job_lookup_failed", "Could not load PDF job.")
		return
	}
	writeJSON(w, http.StatusOK, responseFromJob(job))
}

func responseFromJob(job jobs.Job) map[string]any {
	res := map[string]any{"id": job.ID, "template_id": job.TemplateID, "status": job.Status, "attempts": job.Attempts, "created_at": job.CreatedAt.Format(time.RFC3339), "updated_at": job.UpdatedAt.Format(time.RFC3339)}
	if job.URL.Valid {
		res["url"] = job.URL.String
	}
	if job.Error.Valid {
		res["error"] = job.Error.String
	}
	if job.ExpiresAt.Valid {
		res["expires_at"] = job.ExpiresAt.Time.Format(time.RFC3339)
	}
	if job.RetentionExpiresAt.Valid {
		res["retention_expires_at"] = job.RetentionExpiresAt.Time.Format(time.RFC3339)
	}
	return res
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: code, Message: message})
}
