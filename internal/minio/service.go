package minio

import (
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

// Service wraps MinIO client with application-specific methods
type Service struct {
	client     *minio.Client
	bucketName string
}

// FileInfo represents file information
type FileInfo struct {
	Filename    string    `json:"filename"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	UploadDate  time.Time `json:"upload_date"`
	Path        string    `json:"path"`
}

// NewService creates a new MinIO service wrapper
func NewService(client *minio.Client, bucketName string) *Service {
	return &Service{
		client:     client,
		bucketName: bucketName,
	}
}

// EnsureBucketExists creates the bucket if it doesn't exist
func (s *Service) EnsureBucketExists(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucketName)
	if err != nil {
		return fmt.Errorf("failed to check bucket existence: %w", err)
	}

	if !exists {
		err = s.client.MakeBucket(ctx, s.bucketName, minio.MakeBucketOptions{})
		if err != nil {
			return fmt.Errorf("failed to create bucket: %w", err)
		}
		log.Printf("Created MinIO bucket: %s", s.bucketName)
	}

	return nil
}

// SaveFile uploads a file to MinIO with optimized naming strategy
func (s *Service) SaveFile(ctx context.Context, reader io.Reader, folderPath, originalFileName string, size int64, contentType string) (string, error) {
	if reader == nil {
		return "", fmt.Errorf("reader cannot be nil")
	}

	if size <= 0 {
		return "", fmt.Errorf("file size must be greater than 0")
	}

	// Generate optimized file name
	fileName := s.generateOptimizedFileName(originalFileName, contentType)
	objectName := fmt.Sprintf("%s/%s", strings.Trim(folderPath, "/"), fileName)

	// Upload file
	_, err := s.client.PutObject(ctx, s.bucketName, objectName, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload file: %w", err)
	}

	log.Printf("File saved successfully to MinIO: %s", objectName)
	return objectName, nil
}

// GetFile retrieves a file from MinIO
func (s *Service) GetFile(ctx context.Context, filePath string) (io.Reader, *FileInfo, error) {
	if filePath == "" {
		return nil, nil, fmt.Errorf("file path cannot be empty")
	}

	// Check if object exists
	stat, err := s.client.StatObject(ctx, s.bucketName, filePath, minio.StatObjectOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("file not found: %w", err)
	}

	// Get object
	object, err := s.client.GetObject(ctx, s.bucketName, filePath, minio.GetObjectOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get object: %w", err)
	}

	fileInfo := &FileInfo{
		Filename:    getFileName(filePath),
		Size:        stat.Size,
		ContentType: determineContentType(filePath),
		UploadDate:  stat.LastModified,
		Path:        filePath,
	}

	return object, fileInfo, nil
}

// UpdateFile updates an existing file: deletes old file if exists, uploads new file
func (s *Service) UpdateFile(ctx context.Context, reader io.Reader, folderPath, originalFileName, oldFilePath string, size int64, contentType string) (string, error) {
	if reader == nil || size <= 0 {
		return oldFilePath, nil // No new file to upload, return old path
	}

	// Delete old file if exists
	if oldFilePath != "" && s.FileExists(ctx, oldFilePath) {
		if err := s.DeleteFile(ctx, oldFilePath); err != nil {
			log.Printf("Warning: failed to delete old file %s: %v", oldFilePath, err)
		}
	}

	// Upload new file
	return s.SaveFile(ctx, reader, folderPath, originalFileName, size, contentType)
}

// DeleteFile removes a file from MinIO
func (s *Service) DeleteFile(ctx context.Context, filePath string) error {
	if filePath == "" {
		return fmt.Errorf("file path cannot be empty")
	}

	err := s.client.RemoveObject(ctx, s.bucketName, filePath, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}

	log.Printf("File deleted successfully from MinIO: %s", filePath)
	return nil
}

// FileExists checks if a file exists in MinIO
func (s *Service) FileExists(ctx context.Context, filePath string) bool {
	if filePath == "" {
		return false
	}

	_, err := s.client.StatObject(ctx, s.bucketName, filePath, minio.StatObjectOptions{})
	return err == nil
}

// ListFiles lists files in a folder
func (s *Service) ListFiles(ctx context.Context, folderPath string) ([]FileInfo, error) {
	var files []FileInfo

	objectCh := s.client.ListObjects(ctx, s.bucketName, minio.ListObjectsOptions{
		Prefix:    folderPath,
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			return nil, fmt.Errorf("error listing objects: %w", object.Err)
		}

		files = append(files, FileInfo{
			Filename:    getFileName(object.Key),
			Size:        object.Size,
			ContentType: determineContentType(object.Key),
			UploadDate:  object.LastModified,
			Path:        object.Key,
		})
	}

	return files, nil
}

// GetFileURL generates a presigned URL for file access
func (s *Service) GetFileURL(ctx context.Context, filePath string, expiry time.Duration) (string, error) {
	if filePath == "" {
		return "", fmt.Errorf("file path cannot be empty")
	}

	if !s.FileExists(ctx, filePath) {
		return "", fmt.Errorf("file does not exist: %s", filePath)
	}

	url, err := s.client.PresignedGetObject(ctx, s.bucketName, filePath, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return url.String(), nil
}

// GetUploadURL generates a presigned URL for file upload
func (s *Service) GetUploadURL(ctx context.Context, filePath string, expiry time.Duration) (string, error) {
	if filePath == "" {
		return "", fmt.Errorf("file path cannot be empty")
	}

	url, err := s.client.PresignedPutObject(ctx, s.bucketName, filePath, expiry)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned upload URL: %w", err)
	}

	return url.String(), nil
}

// generateOptimizedFileName creates a unique filename to avoid duplicates
func (s *Service) generateOptimizedFileName(originalFileName, contentType string) string {
	timestamp := time.Now().Format("20060102_150405")
	uuidStr := uuid.New().String()[:8] // Use first 8 characters for shorter names

	// Get file extension
	extension := ""
	if originalFileName != "" && strings.Contains(originalFileName, ".") {
		extension = filepath.Ext(originalFileName)
	} else {
		extension = getExtensionFromContentType(contentType)
	}

	// Generate file name: timestamp_uuid.extension
	return fmt.Sprintf("%s_%s%s", timestamp, uuidStr, extension)
}

// getFileName extracts filename from file path
func getFileName(filePath string) string {
	return filepath.Base(filePath)
}

// getExtensionFromContentType returns file extension based on content type
func getExtensionFromContentType(contentType string) string {
	if contentType == "" {
		return ""
	}

	switch strings.ToLower(contentType) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "application/pdf":
		return ".pdf"
	case "application/msword":
		return ".doc"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return ".docx"
	case "application/vnd.ms-excel":
		return ".xls"
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return ".xlsx"
	case "application/vnd.ms-powerpoint":
		return ".ppt"
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return ".pptx"
	case "text/plain":
		return ".txt"
	case "text/csv":
		return ".csv"
	case "application/json":
		return ".json"
	case "application/xml", "text/xml":
		return ".xml"
	case "application/zip":
		return ".zip"
	case "application/x-rar-compressed":
		return ".rar"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav":
		return ".wav"
	default:
		return ""
	}
}

// determineContentType determines content type based on file extension
func determineContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))

	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".pdf":
		return "application/pdf"
	case ".doc":
		return "application/msword"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".ppt":
		return "application/vnd.ms-powerpoint"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".txt":
		return "text/plain"
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	case ".xml":
		return "application/xml"
	case ".zip":
		return "application/zip"
	case ".rar":
		return "application/x-rar-compressed"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	default:
		// Try to detect from file extension using Go's mime package
		contentType := mime.TypeByExtension(ext)
		if contentType != "" {
			return contentType
		}
		return "application/octet-stream"
	}
}
