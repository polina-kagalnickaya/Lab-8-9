package service

import (
    "fmt"
    "io"  // Добавлен импорт io
    "mime/multipart"
    "time"
    
    "newyear-app/internal/cache"
    "newyear-app/internal/models"
    "newyear-app/internal/repository"
    "newyear-app/internal/storage"
    
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type FileService struct {
    fileRepo     *repository.FileRepository
    minioClient  *storage.MinioClient
    redisCache   *cache.RedisCache
    maxFileSize  int64
    allowedTypes []string
}

func NewFileService(
    fileRepo *repository.FileRepository,
    minioClient *storage.MinioClient,
    redisCache *cache.RedisCache,
    maxFileSize int64,
) *FileService {
    return &FileService{
        fileRepo:     fileRepo,
        minioClient:  minioClient,
        redisCache:   redisCache,
        maxFileSize:  maxFileSize,
        allowedTypes: []string{"image/png", "image/jpeg", "image/jpg"},
    }
}

func (s *FileService) UploadFile(userID primitive.ObjectID, fileHeader *multipart.FileHeader) (*models.FileResponse, error) {
    // Validate file
    src, err := fileHeader.Open()
    if err != nil {
        return nil, fmt.Errorf("failed to open file: %w", err)
    }
    defer src.Close()
    
    err = s.minioClient.ValidateFile(fileHeader, s.maxFileSize, s.allowedTypes)
    if err != nil {
        return nil, err
    }
    
    // Upload to MinIO with streaming
    objectKey, size, err := s.minioClient.UploadFile(src, fileHeader, userID.Hex())
    if err != nil {
        return nil, fmt.Errorf("failed to upload to MinIO: %w", err)
    }
    
    // Save metadata to MongoDB
    file := &models.File{
        UserID:       userID,
        OriginalName: fileHeader.Filename,
        ObjectKey:    objectKey,
        Size:         size,
        Mimetype:     fileHeader.Header.Get("Content-Type"),
        Bucket:       s.minioClient.BucketName, // Исправлено: экспортируемое поле
    }
    
    if err := s.fileRepo.Create(file); err != nil {
        // Attempt to clean up MinIO file if DB save fails
        _ = s.minioClient.DeleteFile(objectKey)
        return nil, fmt.Errorf("failed to save file metadata: %w", err)
    }
    
    // Cache file metadata
    cacheKey := fmt.Sprintf("wp:files:%s:meta", file.ID.Hex())
    s.redisCache.SetString(cacheKey, file.ID.Hex(), 300*time.Second)
    
    return &models.FileResponse{
        ID:           file.ID,
        UserID:       file.UserID,
        OriginalName: file.OriginalName,
        Size:         file.Size,
        Mimetype:     file.Mimetype,
        CreatedAt:    file.CreatedAt,
    }, nil
}

func (s *FileService) GetFile(userID, fileID primitive.ObjectID) (*models.File, io.ReadCloser, error) {
    // Check cache first
    cacheKey := fmt.Sprintf("wp:files:%s:meta", fileID.Hex())
    _, err := s.redisCache.GetString(cacheKey)
    
    var file *models.File
    if err == nil {
        // Cache hit - get from DB by ID
        file, err = s.fileRepo.FindByID(fileID)
        if err != nil {
            return nil, nil, fmt.Errorf("file not found")
        }
    } else {
        // Cache miss - get from DB
        file, err = s.fileRepo.FindByID(fileID)
        if err != nil {
            return nil, nil, fmt.Errorf("file not found")
        }
        // Cache for future requests
        s.redisCache.SetString(cacheKey, fileID.Hex(), 300*time.Second)
    }
    
    // Verify ownership
    if file.UserID != userID {
        return nil, nil, fmt.Errorf("access denied")
    }
    
    // Get file stream from MinIO
    stream, err := s.minioClient.GetFileStream(file.ObjectKey)
    if err != nil {
        return nil, nil, fmt.Errorf("failed to get file stream: %w", err)
    }
    
    return file, stream, nil
}

func (s *FileService) DeleteFile(userID, fileID primitive.ObjectID) error {
    file, err := s.fileRepo.FindByUserAndID(userID, fileID)
    if err != nil {
        return fmt.Errorf("file not found or access denied")
    }
    
    // Delete from MinIO
    if err := s.minioClient.DeleteFile(file.ObjectKey); err != nil {
        return fmt.Errorf("failed to delete from storage: %w", err)
    }
    
    // Soft delete from database
    if err := s.fileRepo.SoftDelete(fileID); err != nil {
        return fmt.Errorf("failed to delete file metadata: %w", err)
    }
    
    // Invalidate cache
    cacheKey := fmt.Sprintf("wp:files:%s:meta", fileID.Hex())
    s.redisCache.Delete(cacheKey)
    
    return nil
}