package dto

import (
    "mime/multipart"
    
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type UploadFileRequest struct {
    File *multipart.FileHeader `form:"file" validate:"required"`
}

type FileResponse struct {
    ID           primitive.ObjectID `json:"id"`
    OriginalName string             `json:"original_name"`
    Size         int64              `json:"size"`
    Mimetype     string             `json:"mimetype"`
    CreatedAt    string             `json:"created_at"`
}