package storage

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/dev-subhadeep/gogetpdf/internal/config"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type StoredPDF struct {
	URL       string
	ExpiresAt time.Time
}

type PDFStorage interface {
	SavePDF(ctx context.Context, pdfID string, pdfBytes []byte) (StoredPDF, error)
}

type MinIO struct {
	client *minio.Client
	bucket string
	expiry time.Duration
}

func NewMinIO(cfg config.MinIOConfig) (*MinIO, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create MinIO client: %w", err)
	}

	return &MinIO{client: client, bucket: cfg.Bucket, expiry: cfg.SignedURLExpiry}, nil
}

func (s *MinIO) SavePDF(ctx context.Context, pdfID string, pdfBytes []byte) (StoredPDF, error) {
	if err := s.ensureBucket(ctx); err != nil {
		return StoredPDF{}, err
	}

	now := time.Now().UTC()
	objectKey := fmt.Sprintf("generated-pdfs/%s/%s.pdf", now.Format("2006/01/02"), pdfID)
	reader := bytes.NewReader(pdfBytes)

	_, err := s.client.PutObject(ctx, s.bucket, objectKey, reader, int64(len(pdfBytes)), minio.PutObjectOptions{ContentType: "application/pdf"})
	if err != nil {
		return StoredPDF{}, fmt.Errorf("upload PDF to MinIO: %w", err)
	}

	presignedURL, err := s.client.PresignedGetObject(ctx, s.bucket, objectKey, s.expiry, url.Values{})
	if err != nil {
		return StoredPDF{}, fmt.Errorf("create signed URL: %w", err)
	}

	return StoredPDF{URL: presignedURL.String(), ExpiresAt: now.Add(s.expiry)}, nil
}

func (s *MinIO) ensureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check MinIO bucket: %w", err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("create MinIO bucket: %w", err)
	}
	return nil
}
