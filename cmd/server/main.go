package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dev-subhadeep/gogetpdf/internal/config"
	"github.com/dev-subhadeep/gogetpdf/internal/httpapi"
	"github.com/dev-subhadeep/gogetpdf/internal/jobs"
	"github.com/dev-subhadeep/gogetpdf/internal/pdf"
	"github.com/dev-subhadeep/gogetpdf/internal/storage"

	"github.com/joho/godotenv"
)

func main() {
	mode := flag.String("mode", "server", "run mode: server or cli")
	output := flag.String("output", "sample.pdf", "path where the generated PDF will be saved in cli mode")
	flag.Parse()

	_ = godotenv.Load()

	if *mode == "cli" {
		if err := runCLI(*output); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := runServer(); err != nil {
		log.Fatal(err)
	}
}

func runCLI(output string) error {
	pdfBytes, err := pdf.RenderInvoice(context.Background(), pdf.SampleInvoiceData())
	if err != nil {
		return fmt.Errorf("generate PDF: %w", err)
	}

	if err := os.WriteFile(output, pdfBytes, 0o644); err != nil {
		return fmt.Errorf("save PDF: %w", err)
	}

	log.Printf("PDF generated: %s", output)
	return nil
}

func runServer() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := jobs.OpenDB(cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	repo := jobs.NewRepository(db)
	if err := repo.Migrate(ctx); err != nil {
		return err
	}
	log.Println("database migrations applied")

	store, err := storage.NewMinIO(cfg.MinIO)
	if err != nil {
		return err
	}

	workerPool := jobs.NewWorkerPool(jobs.WorkerPoolConfig{
		Repository:  repo,
		Storage:     store,
		Concurrency: cfg.Worker.Concurrency,
		PollDelay:   cfg.Worker.PollDelay,
		LockTTL:     cfg.Worker.LockTTL,
	})
	workerPool.Start(ctx)

	handler := httpapi.NewServer(repo)
	httpServer := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("server listening on %s", cfg.HTTP.Addr)
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
