package dto

import (
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type UpdateProfileRequest struct {
    FullName     string              `json:"full_name" validate:"omitempty,max=255"`
    Bio          string              `json:"bio" validate:"omitempty,max=500"`
    AvatarFileID *primitive.ObjectID `json:"avatar_file_id,omitempty"`
}

type ProfileResponse struct {
    ID        primitive.ObjectID `json:"id"`
    Email     string             `json:"email"`
    FullName  string             `json:"full_name"`
    Bio       string             `json:"bio"`
    AvatarURL string             `json:"avatar_url,omitempty"`
    CreatedAt string             `json:"created_at"`
}