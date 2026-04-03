package service

import (
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"

	"video/server/internal/config"
	"video/server/internal/util"
)

type OSSService struct {
	config config.Config
	client *oss.Client
	bucket *oss.Bucket
}

func NewOSSService(cfg config.Config) (*OSSService, error) {
	service := &OSSService{config: cfg}
	if !cfg.HasOSSConfig() {
		return service, nil
	}

	client, err := oss.New(cfg.OSS.Endpoint, cfg.OSS.AccessKeyID, cfg.OSS.AccessKeySecret)
	if err != nil {
		return nil, err
	}

	bucket, err := client.Bucket(cfg.OSS.Bucket)
	if err != nil {
		return nil, err
	}

	service.client = client
	service.bucket = bucket
	return service, nil
}

func (service *OSSService) Upload(kind string, filename string, contentType string, file io.Reader) (string, error) {
	if service.bucket == nil {
		return "", fmt.Errorf("oss is not configured")
	}

	objectKey := service.buildObjectKey(kind, filename)

	options := []oss.Option{}
	if strings.TrimSpace(contentType) != "" {
		options = append(options, oss.ContentType(contentType))
	}

	if err := service.bucket.PutObject(objectKey, file, options...); err != nil {
		return "", err
	}

	return objectKey, nil
}

func (service *OSSService) StartMultipartUpload(kind string, filename string, contentType string) (string, string, error) {
	if service.bucket == nil {
		return "", "", fmt.Errorf("oss is not configured")
	}

	objectKey := service.buildObjectKey(kind, filename)
	options := []oss.Option{}
	if strings.TrimSpace(contentType) != "" {
		options = append(options, oss.ContentType(contentType))
	}

	result, err := service.bucket.InitiateMultipartUpload(objectKey, options...)
	if err != nil {
		return "", "", err
	}

	return objectKey, result.UploadID, nil
}

func (service *OSSService) UploadMultipartPart(objectKey string, uploadID string, partNumber int, sizeBytes int64, reader io.Reader) (oss.UploadPart, error) {
	if service.bucket == nil {
		return oss.UploadPart{}, fmt.Errorf("oss is not configured")
	}

	return service.bucket.UploadPart(
		oss.InitiateMultipartUploadResult{
			Bucket:   service.config.OSS.Bucket,
			Key:      objectKey,
			UploadID: uploadID,
		},
		reader,
		sizeBytes,
		partNumber,
	)
}

func (service *OSSService) CompleteMultipartUpload(objectKey string, uploadID string, parts []oss.UploadPart) error {
	if service.bucket == nil {
		return fmt.Errorf("oss is not configured")
	}

	_, err := service.bucket.CompleteMultipartUpload(
		oss.InitiateMultipartUploadResult{
			Bucket:   service.config.OSS.Bucket,
			Key:      objectKey,
			UploadID: uploadID,
		},
		parts,
	)
	return err
}

func (service *OSSService) AbortMultipartUpload(objectKey string, uploadID string) error {
	if service.bucket == nil || strings.TrimSpace(objectKey) == "" || strings.TrimSpace(uploadID) == "" {
		return nil
	}

	return service.bucket.AbortMultipartUpload(
		oss.InitiateMultipartUploadResult{
			Bucket:   service.config.OSS.Bucket,
			Key:      objectKey,
			UploadID: uploadID,
		},
	)
}

func (service *OSSService) Delete(objectKey string) error {
	if service.bucket == nil || strings.TrimSpace(objectKey) == "" {
		return nil
	}

	if err := service.bucket.DeleteObject(objectKey); err != nil {
		if serviceError, ok := err.(oss.ServiceError); ok && serviceError.StatusCode == 404 {
			return nil
		}
		return err
	}

	return nil
}

func (service *OSSService) SignURL(objectKey string, downloadName string) (string, error) {
	if service.bucket == nil || strings.TrimSpace(objectKey) == "" {
		return "", nil
	}

	options := []oss.Option{}
	if strings.TrimSpace(downloadName) != "" {
		options = append(options, oss.ResponseContentDisposition(formatResponseFilename(downloadName)))
	}

	return service.bucket.SignURL(objectKey, oss.HTTPGet, service.config.OSS.SignExpiresIn, options...)
}

func (service *OSSService) SignURLSafe(objectKey *string, downloadName string) *string {
	if objectKey == nil || strings.TrimSpace(*objectKey) == "" {
		return nil
	}

	value, err := service.SignURL(*objectKey, downloadName)
	if err != nil || strings.TrimSpace(value) == "" {
		return nil
	}

	return &value
}

func (service *OSSService) buildObjectKey(kind string, filename string) string {
	now := time.Now().UTC()
	return path.Join(
		kind,
		fmt.Sprintf("%d", now.Year()),
		fmt.Sprintf("%02d", int(now.Month())),
		fmt.Sprintf("%d-%s-%s", now.UnixMilli(), util.NewID("asset"), util.SlugifyFileName(filename)),
	)
}

func formatResponseFilename(filename string) string {
	safe := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(filename)
	encoded := url.QueryEscape(safe)
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", safe, encoded)
}
