package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"go.uber.org/zap"
)

var ErrMediaNotFound = errors.New("media not found")

type mediaStore struct {
	enabled bool
	bucket  string
	client  *minio.Client
	log     *zap.Logger
}

func newMediaStore(cfg gatewayConfig, log *zap.Logger) *mediaStore {
	store := &mediaStore{
		enabled: cfg.MinioEnabled,
		bucket:  strings.TrimSpace(cfg.MinioBucket),
		log:     log,
	}
	if !store.enabled {
		return store
	}
	if store.bucket == "" {
		store.bucket = "messenger"
	}

	client, err := minio.New(cfg.MinioEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinioAccessKey, cfg.MinioSecretKey, ""),
		Secure: cfg.MinioUseSSL,
	})
	if err != nil {
		log.Error("minio_client_init_failed", zap.Error(err))
		store.enabled = false
		return store
	}
	store.client = client

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	exists, err := client.BucketExists(ctx, store.bucket)
	if err != nil {
		log.Error("minio_bucket_exists_failed", zap.Error(err), zap.String("bucket", store.bucket))
		store.enabled = false
		return store
	}
	if !exists {
		if err := client.MakeBucket(ctx, store.bucket, minio.MakeBucketOptions{}); err != nil {
			log.Error("minio_make_bucket_failed", zap.Error(err), zap.String("bucket", store.bucket))
			store.enabled = false
			return store
		}
	}
	log.Info("minio_enabled", zap.String("bucket", store.bucket), zap.String("endpoint", cfg.MinioEndpoint))
	return store
}

const defaultTimeout = 8 * time.Second

func (m *mediaStore) Enabled() bool {
	return m != nil && m.enabled && m.client != nil
}

func (m *mediaStore) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	if !m.Enabled() {
		return errors.New("media store disabled")
	}
	_, err := m.client.PutObject(ctx, m.bucket, key, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

func (m *mediaStore) Get(ctx context.Context, key string) (*minio.Object, minio.ObjectInfo, error) {
	if !m.Enabled() {
		return nil, minio.ObjectInfo{}, errors.New("media store disabled")
	}
	obj, err := m.client.GetObject(ctx, m.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, minio.ObjectInfo{}, err
	}
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		resp := minio.ToErrorResponse(err)
		if resp.Code == "NoSuchKey" || resp.Code == "NoSuchBucket" {
			return nil, minio.ObjectInfo{}, ErrMediaNotFound
		}
		return nil, minio.ObjectInfo{}, err
	}
	return obj, info, nil
}
