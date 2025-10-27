package server

import (
	"sync"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"nbd-server/backend"
)

type ExportManager struct {
	s3Client   *s3.Client
	bucket     string
	deviceSize int64
	exports    map[string]*backend.S3Backend
	mu         sync.RWMutex
}

func NewExportManager(s3Client *s3.Client, bucket string, deviceSize int64) *ExportManager {
	return &ExportManager{
		s3Client:   s3Client,
		bucket:     bucket,
		deviceSize: deviceSize,
		exports:    make(map[string]*backend.S3Backend),
	}
}

func (em *ExportManager) GetOrCreateExport(exportName string) *backend.S3Backend {
	em.mu.RLock()
	if exp, ok := em.exports[exportName]; ok {
		em.mu.RUnlock()
		return exp
	}
	em.mu.RUnlock()

	em.mu.Lock()
	defer em.mu.Unlock()

	if exp, ok := em.exports[exportName]; ok {
		return exp
	}

	s3Backend := backend.NewS3Backend(em.s3Client, em.bucket, exportName, em.deviceSize)
	em.exports[exportName] = s3Backend
	return s3Backend
}
