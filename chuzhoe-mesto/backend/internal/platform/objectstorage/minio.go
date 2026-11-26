package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"time"

	"chuzhoe-mesto/backend/internal/evidence"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type MinioStore struct {
	client *minio.Client
	bucket string
}

func New(endpointURL, bucket, accessKey, secretKey string) (*MinioStore, error) {
	if endpointURL == "" {
		return nil, nil
	}
	endpoint, err := url.Parse(endpointURL)
	if err != nil {
		return nil, errors.New("invalid storage endpoint")
	}
	client, err := minio.New(endpoint.Host, &minio.Options{Creds: credentials.NewStaticV4(accessKey, secretKey, ""), Secure: endpoint.Scheme == "https"})
	if err != nil {
		return nil, errors.New("storage configuration invalid")
	}
	return &MinioStore{client: client, bucket: bucket}, nil
}

// Initialize must be invoked explicitly by an operator, never by an API request.
func (s *MinioStore) Initialize(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return errors.New("storage unavailable")
	}
	if !exists {
		if err = s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return errors.New("bucket initialization failed")
		}
	}
	return s.Ready(ctx)
}
func (s *MinioStore) Ready(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil || !exists {
		return errors.New("private bucket unavailable")
	}
	// This application supports a private bucket with no bucket policy. A public or
	// externally configured policy must be reviewed by an operator, not overwritten.
	policy, err := s.client.GetBucketPolicy(ctx, s.bucket)
	if err != nil {
		code := minio.ToErrorResponse(err).Code
		if code != "NoSuchBucketPolicy" {
			return errors.New("cannot verify private bucket policy")
		}
	}
	if policy != "" {
		return errors.New("bucket must have no public policy")
	}
	return nil
}
func (s *MinioStore) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: contentType, DisableMultipart: true})
	return err
}
func (s *MinioStore) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	data, err := io.ReadAll(io.LimitReader(obj, evidence.MaxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > evidence.MaxPhotoBytes {
		return nil, errors.New("storage object too large")
	}
	return data, nil
}
func (s *MinioStore) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}
func (s *MinioStore) Older(ctx context.Context, before time.Time, after string, limit int) ([]string, string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	keys := make([]string, 0)
	inspected := 0
	cursor := ""
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: "evidence/", Recursive: true, StartAfter: after}) {
		if obj.Err != nil {
			return nil, "", obj.Err
		}
		inspected++
		if obj.LastModified.Before(before) {
			keys = append(keys, obj.Key)
		}
		if inspected >= limit {
			cursor = obj.Key
			break
		}
	}
	return keys, cursor, nil
}
