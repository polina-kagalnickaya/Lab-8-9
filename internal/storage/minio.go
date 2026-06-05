package storage

import (
    "context"
    "fmt"
    "io"
    "mime/multipart"
    "path/filepath"
    "strings"
    "time"
    
    "github.com/google/uuid"
    "github.com/minio/minio-go/v7"
    "github.com/minio/minio-go/v7/pkg/credentials"
)

type MinioClient struct {
    client     *minio.Client
    BucketName string 
    useSSL     bool
}

type MinioConfig struct {
    Endpoint   string
    AccessKey  string
    SecretKey  string
    BucketName string
    UseSSL     bool
}

func NewMinioClient(cfg MinioConfig) (*MinioClient, error) {
    client, err := minio.New(cfg.Endpoint, &minio.Options{
        Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
        Secure: cfg.UseSSL,
    })
    if err != nil {
        return nil, fmt.Errorf("failed to create minio client: %w", err)
    }
    
    ctx := context.Background()
    exists, err := client.BucketExists(ctx, cfg.BucketName)
    if err != nil {
        return nil, fmt.Errorf("failed to check bucket existence: %w", err)
    }
    
    if !exists {
        err = client.MakeBucket(ctx, cfg.BucketName, minio.MakeBucketOptions{})
        if err != nil {
            return nil, fmt.Errorf("failed to create bucket: %w", err)
        }
        
        policy := `{
            "Version": "2012-10-17",
            "Statement": [
                {
                    "Effect": "Deny",
                    "Principal": {"AWS": ["*"]},
                    "Action": ["s3:GetObject"],
                    "Resource": ["arn:aws:s3:::` + cfg.BucketName + `/*"]
                }
            ]
        }`
        err = client.SetBucketPolicy(ctx, cfg.BucketName, policy)
        if err != nil {
            return nil, fmt.Errorf("failed to set bucket policy: %w", err)
        }
    }
    
    return &MinioClient{
        client:     client,
        BucketName: cfg.BucketName,
        useSSL:     cfg.UseSSL,
    }, nil
}

// GetClient возвращает внутренний клиент MinIO для прямого доступа
func (m *MinioClient) GetClient() *minio.Client {
    return m.client
}

func (m *MinioClient) UploadFile(
    file multipart.File,
    header *multipart.FileHeader,
    userID string,
) (string, int64, error) {
    defer file.Close()
    
    ext := filepath.Ext(header.Filename)
    objectKey := fmt.Sprintf("%s/%s%s", userID, uuid.New().String(), ext)
    
    ctx := context.Background()
    
    info, err := m.client.PutObject(ctx, m.BucketName, objectKey, file, header.Size, minio.PutObjectOptions{
        ContentType: header.Header.Get("Content-Type"),
        UserMetadata: map[string]string{
            "original-name": header.Filename,
            "uploaded-at":   time.Now().Format(time.RFC3339),
        },
    })
    if err != nil {
        return "", 0, fmt.Errorf("failed to upload file: %w", err)
    }
    
    return objectKey, info.Size, nil
}

func (m *MinioClient) GetFileStream(objectKey string) (io.ReadCloser, error) {
    ctx := context.Background()
    
    obj, err := m.client.GetObject(ctx, m.BucketName, objectKey, minio.GetObjectOptions{})
    if err != nil {
        return nil, fmt.Errorf("failed to get file: %w", err)
    }
    
    return obj, nil
}

func (m *MinioClient) DeleteFile(objectKey string) error {
    ctx := context.Background()
    
    err := m.client.RemoveObject(ctx, m.BucketName, objectKey, minio.RemoveObjectOptions{})
    if err != nil {
        return fmt.Errorf("failed to delete file: %w", err)
    }
    
    return nil
}

func (m *MinioClient) FileExists(objectKey string) (bool, error) {
    ctx := context.Background()
    
    _, err := m.client.StatObject(ctx, m.BucketName, objectKey, minio.StatObjectOptions{})
    if err != nil {
        errResponse := minio.ToErrorResponse(err)
        if errResponse.Code == "NoSuchKey" {
            return false, nil
        }
        return false, err
    }
    
    return true, nil
}

func (m *MinioClient) GetPresignedURL(objectKey string, expiry time.Duration) (string, error) {
    ctx := context.Background()
    
    reqParams := make(map[string][]string)
    presignedURL, err := m.client.PresignedGetObject(ctx, m.BucketName, objectKey, expiry, reqParams)
    if err != nil {
        return "", fmt.Errorf("failed to generate presigned URL: %w", err)
    }
    
    return presignedURL.String(), nil
}

func (m *MinioClient) ValidateFile(header *multipart.FileHeader, maxSize int64, allowedTypes []string) error {
    if header.Size > maxSize {
        return fmt.Errorf("file size %d exceeds maximum allowed %d", header.Size, maxSize)
    }
    
    contentType := header.Header.Get("Content-Type")
    
    if idx := strings.Index(contentType, ";"); idx != -1 {
        contentType = strings.TrimSpace(contentType[:idx])
    }
    
    allowed := false
    for _, t := range allowedTypes {
        if contentType == t {
            allowed = true
            break
        }
    }
    
    if !allowed {
        return fmt.Errorf("file type %s is not allowed. Allowed: %v", contentType, allowedTypes)
    }
    
    return nil
}