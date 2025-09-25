package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// MinIOUploadResponse represents the response for MinIO file upload
type MinIOUploadResponse struct {
	Success  bool   `json:"success"`
	FilePath string `json:"file_path,omitempty"`
	Message  string `json:"message,omitempty"`
}

// FileInfoResponse represents file information response
type FileInfoResponse struct {
	Filename    string `json:"filename"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	UploadDate  string `json:"upload_date"`
}

// UploadFileHandler handles file upload to MinIO
// @Summary Upload file to MinIO
// @Description Upload a file to MinIO storage
// @Tags files
// @Accept multipart/form-data
// @Produce json
// @Param folder_path formData string true "Folder path"
// @Param file formData file true "File to upload"
// @Success 200 {object} MinIOUploadResponse
// @Failure 400 {object} JSONResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/upload [post]
func (app *application) uploadFileHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB max
		writeJSONError(w, http.StatusBadRequest, "Failed to parse multipart form")
		return
	}

	// Get folder path
	folderPath := r.FormValue("folder_path")
	if folderPath == "" {
		folderPath = "uploads" // default folder
	}

	// Get file from form
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Failed to get file from form")
		return
	}
	defer file.Close()

	// Get file info
	originalFileName := header.Filename
	size := header.Size
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Upload to MinIO
	filePath, err := app.minioService.SaveFile(r.Context(), file, folderPath, originalFileName, size, contentType)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to upload file")
		return
	}

	response := MinIOUploadResponse{
		Success:  true,
		FilePath: filePath,
		Message:  "File uploaded successfully",
	}

	app.jsonResponse(w, http.StatusOK, response)
}

// GetFileHandler retrieves a file from MinIO
// @Summary Get file from MinIO
// @Description Retrieve a file from MinIO storage
// @Tags files
// @Produce application/octet-stream
// @Param file_path path string true "File path"
// @Success 200 "File content"
// @Failure 404 {object} JSONResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/{file_path} [get]
func (app *application) getFileHandler(w http.ResponseWriter, r *http.Request) {
	filePath := chi.URLParam(r, "file_path")
	if filePath == "" {
		writeJSONError(w, http.StatusBadRequest, "File path is required")
		return
	}

	// Get file from MinIO
	fileReader, fileInfo, err := app.minioService.GetFile(r.Context(), filePath)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeJSONError(w, http.StatusNotFound, "File not found")
		} else {
			writeJSONError(w, http.StatusInternalServerError, "Failed to get file")
		}
		return
	}

	// Set headers
	w.Header().Set("Content-Type", fileInfo.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", fileInfo.Filename))
	w.Header().Set("Content-Length", strconv.FormatInt(fileInfo.Size, 10))

	// Copy file content to response
	_, err = io.Copy(w, fileReader)
	if err != nil {
		app.logger.Errorw("Failed to copy file content", "error", err)
		return
	}
}

// GetFileInfoHandler gets file information without downloading
// @Summary Get file information
// @Description Get file metadata from MinIO storage
// @Tags files
// @Produce json
// @Param file_path path string true "File path"
// @Success 200 {object} FileInfoResponse
// @Failure 404 {object} JSONResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/{file_path}/info [get]
func (app *application) getFileInfoHandler(w http.ResponseWriter, r *http.Request) {
	filePath := chi.URLParam(r, "file_path")
	if filePath == "" {
		writeJSONError(w, http.StatusBadRequest, "File path is required")
		return
	}

	// Get file info from MinIO
	_, fileInfo, err := app.minioService.GetFile(r.Context(), filePath)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeJSONError(w, http.StatusNotFound, "File not found")
		} else {
			writeJSONError(w, http.StatusInternalServerError, "Failed to get file info")
		}
		return
	}

	response := FileInfoResponse{
		Filename:    fileInfo.Filename,
		Size:        fileInfo.Size,
		ContentType: fileInfo.ContentType,
		UploadDate:  fileInfo.UploadDate.Format("2006-01-02 15:04:05"),
	}

	app.jsonResponse(w, http.StatusOK, response)
}

// DeleteFileHandler deletes a file from MinIO
// @Summary Delete file from MinIO
// @Description Delete a file from MinIO storage
// @Tags files
// @Produce json
// @Param file_path path string true "File path"
// @Success 200 {object} MinIOUploadResponse
// @Failure 404 {object} JSONResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/{file_path} [delete]
func (app *application) deleteFileHandler(w http.ResponseWriter, r *http.Request) {
	filePath := chi.URLParam(r, "file_path")
	if filePath == "" {
		writeJSONError(w, http.StatusBadRequest, "File path is required")
		return
	}

	// Check if file exists first
	if !app.minioService.FileExists(r.Context(), filePath) {
		writeJSONError(w, http.StatusNotFound, "File not found")
		return
	}

	// Delete file from MinIO
	err := app.minioService.DeleteFile(r.Context(), filePath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to delete file")
		return
	}

	response := MinIOUploadResponse{
		Success: true,
		Message: "File deleted successfully",
	}

	app.jsonResponse(w, http.StatusOK, response)
}

// UpdateFileHandler updates an existing file
// @Summary Update file in MinIO
// @Description Update an existing file in MinIO storage
// @Tags files
// @Accept multipart/form-data
// @Produce json
// @Param old_file_path formData string true "Old file path to replace"
// @Param folder_path formData string true "Folder path"
// @Param file formData file true "New file to upload"
// @Success 200 {object} MinIOUploadResponse
// @Failure 400 {object} JSONResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/update [put]
func (app *application) updateFileHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB max
		writeJSONError(w, http.StatusBadRequest, "Failed to parse multipart form")
		return
	}

	// Get parameters
	oldFilePath := r.FormValue("old_file_path")
	folderPath := r.FormValue("folder_path")
	if folderPath == "" {
		folderPath = "uploads" // default folder
	}

	// Get file from form
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Failed to get file from form")
		return
	}
	defer file.Close()

	// Get file info
	originalFileName := header.Filename
	size := header.Size
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Update file in MinIO
	newFilePath, err := app.minioService.UpdateFile(r.Context(), file, folderPath, originalFileName, oldFilePath, size, contentType)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update file")
		return
	}

	response := MinIOUploadResponse{
		Success:  true,
		FilePath: newFilePath,
		Message:  "File updated successfully",
	}

	app.jsonResponse(w, http.StatusOK, response)
}

// ListFilesHandler lists files in a folder
// @Summary List files in folder
// @Description List all files in a specific folder
// @Tags files
// @Produce json
// @Param folder_path query string false "Folder path"
// @Success 200 {array} FileInfoResponse
// @Failure 500 {object} JSONResponse
// @Router /v1/files/list [get]
func (app *application) listFilesHandler(w http.ResponseWriter, r *http.Request) {
	folderPath := r.URL.Query().Get("folder_path")
	if folderPath == "" {
		folderPath = "" // List all files
	}

	// List files from MinIO
	files, err := app.minioService.ListFiles(r.Context(), folderPath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to list files")
		return
	}

	// Convert to response format
	var response []FileInfoResponse
	for _, file := range files {
		response = append(response, FileInfoResponse{
			Filename:    file.Filename,
			Size:        file.Size,
			ContentType: file.ContentType,
			UploadDate:  file.UploadDate.Format("2006-01-02 15:04:05"),
		})
	}

	app.jsonResponse(w, http.StatusOK, response)
}

// CheckFileExistsHandler checks if a file exists
// @Summary Check if file exists
// @Description Check if a file exists in MinIO storage
// @Tags files
// @Produce json
// @Param file_path path string true "File path"
// @Success 200 {object} map[string]bool
// @Failure 500 {object} JSONResponse
// @Router /v1/files/{file_path}/exists [get]
func (app *application) checkFileExistsHandler(w http.ResponseWriter, r *http.Request) {
	filePath := chi.URLParam(r, "file_path")
	if filePath == "" {
		writeJSONError(w, http.StatusBadRequest, "File path is required")
		return
	}

	exists := app.minioService.FileExists(r.Context(), filePath)

	response := map[string]bool{
		"exists": exists,
	}

	app.jsonResponse(w, http.StatusOK, response)
}
