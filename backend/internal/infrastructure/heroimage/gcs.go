package heroimage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"google.golang.org/api/googleapi"
	storageapi "google.golang.org/api/storage/v1"
)

const gcsTimeout = 20 * time.Second

type gcs struct {
	svc    *storageapi.Service
	bucket string
}

func newGCS(ctx context.Context, bucket string) (*gcs, error) {
	svc, err := storageapi.NewService(ctx)
	if err != nil {
		return nil, fmt.Errorf("ストレージのクライアントの作成(Cloud Storage): %w", err)
	}
	return &gcs{svc: svc, bucket: bucket}, nil
}

func (g *gcs) exists(ctx context.Context, name string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, gcsTimeout)
	defer cancel()
	_, err := g.svc.Objects.Get(g.bucket, name).Fields("name").Context(ctx).Do()
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("ストレージの操作(Cloud Storage %s/%s): %w", g.bucket, name, err)
	}
	return true, nil
}

func (g *gcs) put(ctx context.Context, name, contentType string, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, gcsTimeout)
	defer cancel()
	obj := &storageapi.Object{
		Name:        name,
		ContentType: contentType,
		// 同じ名前の中身は変わらない(URL ごとに 1 回だけ取り込む)ため、長くキャッシュさせる
		CacheControl: "public, max-age=31536000, immutable",
	}
	// 同じ名前が既にあれば作らない(別の実行が先に作った場合)
	_, err := g.svc.Objects.Insert(g.bucket, obj).IfGenerationMatch(0).Media(bytes.NewReader(data)).Context(ctx).Do()
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == http.StatusPreconditionFailed {
		return nil
	}
	if err != nil {
		return fmt.Errorf("ストレージの操作(Cloud Storage %s/%s): %w", g.bucket, name, err)
	}
	return nil
}
