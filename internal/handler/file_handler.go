package handler

import (
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "strings"
    
    "newyear-app/internal/dto"
    "newyear-app/internal/middleware"
    "newyear-app/internal/service"
    
    "github.com/go-playground/validator/v10"
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type FileHandler struct {
    fileService *service.FileService
    validator   *validator.Validate
}

func NewFileHandler(fileService *service.FileService) *FileHandler {
    return &FileHandler{
        fileService: fileService,
        validator:   validator.New(),
    }
}

func (h *FileHandler) UploadFile(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    
    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    err := r.ParseMultipartForm(10 << 20)
    if err != nil {
        http.Error(w, "Failed to parse form: "+err.Error(), http.StatusBadRequest)
        return
    }
    
    file, header, err := r.FormFile("file")
    if err != nil {
        http.Error(w, "File is required", http.StatusBadRequest)
        return
    }
    defer file.Close()
    
    req := dto.UploadFileRequest{File: header}
    if err := h.validator.Struct(req); err != nil {
        http.Error(w, "Validation error: "+err.Error(), http.StatusBadRequest)
        return
    }
    
    fileResponse, err := h.fileService.UploadFile(userID, header)
    if err != nil {
        if strings.Contains(err.Error(), "exceeds maximum") {
            http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
        } else if strings.Contains(err.Error(), "not allowed") {
            http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
        } else {
            http.Error(w, "Failed to upload file: "+err.Error(), http.StatusInternalServerError)
        }
        return
    }
    
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusCreated)
    json.NewEncoder(w).Encode(fileResponse)
}

func (h *FileHandler) GetFile(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    
    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    pathParts := strings.Split(r.URL.Path, "/")
    if len(pathParts) < 3 {
        http.Error(w, "Invalid file ID", http.StatusBadRequest)
        return
    }
    fileIDHex := pathParts[len(pathParts)-1]
    
    fileID, err := primitive.ObjectIDFromHex(fileIDHex)
    if err != nil {
        http.Error(w, "Invalid file ID format", http.StatusBadRequest)
        return
    }
    
    file, stream, err := h.fileService.GetFile(userID, fileID)
    if err != nil {
        if err.Error() == "file not found" {
            http.Error(w, "File not found", http.StatusNotFound)
        } else if err.Error() == "access denied" {
            http.Error(w, "Access denied", http.StatusForbidden)
        } else {
            http.Error(w, "Failed to get file: "+err.Error(), http.StatusInternalServerError)
        }
        return
    }
    defer stream.Close()
    
    w.Header().Set("Content-Type", file.Mimetype)
    w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", file.OriginalName))
    w.Header().Set("Content-Length", fmt.Sprintf("%d", file.Size))
    
    _, err = io.Copy(w, stream)
    if err != nil {
        // Log error in production
        return
    }
}

func (h *FileHandler) DeleteFile(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodDelete {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    
    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    pathParts := strings.Split(r.URL.Path, "/")
    if len(pathParts) < 3 {
        http.Error(w, "Invalid file ID", http.StatusBadRequest)
        return
    }
    fileIDHex := pathParts[len(pathParts)-1]
    
    fileID, err := primitive.ObjectIDFromHex(fileIDHex)
    if err != nil {
        http.Error(w, "Invalid file ID format", http.StatusBadRequest)
        return
    }
    
    if err := h.fileService.DeleteFile(userID, fileID); err != nil {
        if err.Error() == "file not found or access denied" {
            http.Error(w, "File not found", http.StatusNotFound)
        } else {
            http.Error(w, "Failed to delete file: "+err.Error(), http.StatusInternalServerError)
        }
        return
    }
    
    w.WriteHeader(http.StatusNoContent)
}