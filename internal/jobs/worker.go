package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/dev-subhadeep/gogetpdf/internal/pdf"
	"github.com/dev-subhadeep/gogetpdf/internal/storage"
)

type WorkerPoolConfig struct {
	Repository  *Repository
	Storage     storage.PDFStorage
	Concurrency int
	PollDelay   time.Duration
	LockTTL     time.Duration
}

type WorkerPool struct{ cfg WorkerPoolConfig }

func NewWorkerPool(cfg WorkerPoolConfig) *WorkerPool { return &WorkerPool{cfg: cfg} }

func (p *WorkerPool) Start(ctx context.Context) {
	for i := 0; i < p.cfg.Concurrency; i++ {
		go p.loop(ctx, fmt.Sprintf("worker-%d", i+1))
	}
}

func (p *WorkerPool) loop(ctx context.Context, workerID string) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, ok, err := p.cfg.Repository.ClaimNext(ctx, workerID, p.cfg.LockTTL)
		if err != nil {
			log.Printf("claim job: %v", err)
			sleep(ctx, p.cfg.PollDelay)
			continue
		}
		if !ok {
			sleep(ctx, p.cfg.PollDelay)
			continue
		}
		if err := p.process(ctx, job); err != nil {
			log.Printf("job %s failed: %v", job.ID, err)
			if markErr := p.cfg.Repository.MarkFailed(ctx, job.ID, err); markErr != nil {
				log.Printf("mark failed %s: %v", job.ID, markErr)
			}
		}
	}
}

func (p *WorkerPool) process(ctx context.Context, job Job) error {
	tmpl, err := p.cfg.Repository.GetActiveTemplate(ctx, job.TemplateID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("template %q is not available", job.TemplateID)
	}
	if err != nil {
		return fmt.Errorf("load template: %w", err)
	}
	bytes, err := pdf.RenderByRenderer(ctx, tmpl.Renderer, job.RequestJSON)
	if err != nil {
		return fmt.Errorf("render PDF: %w", err)
	}
	stored, err := p.cfg.Storage.SavePDF(ctx, job.ID, bytes)
	if err != nil {
		return fmt.Errorf("store PDF: %w", err)
	}
	return p.cfg.Repository.MarkReady(ctx, job.ID, stored.URL, stored.ExpiresAt)
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
