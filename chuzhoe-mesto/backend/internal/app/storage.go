package app

import (
	"chuzhoe-mesto/backend/internal/evidence"
	"chuzhoe-mesto/backend/internal/platform/objectstorage"
)

type ObjectStore = evidence.ObjectStore

func NewObjectStore(cfg Config) (*objectstorage.MinioStore, error) {
	return objectstorage.New(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3AccessKey, cfg.S3SecretKey)
}
