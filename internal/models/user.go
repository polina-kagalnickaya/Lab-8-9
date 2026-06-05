package models

import (
    "time"
    
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type User struct {
    ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
    Email       string              `bson:"email" json:"email"`
    Password    string              `bson:"password,omitempty" json:"-"`
    FullName    string              `bson:"full_name" json:"full_name"`
    YandexID    *string             `bson:"yandex_id,omitempty" json:"-"`
    AvatarFileID *primitive.ObjectID `bson:"avatar_file_id,omitempty" json:"avatar_file_id,omitempty"`
    Bio         string              `bson:"bio,omitempty" json:"bio,omitempty"`
    CreatedAt   time.Time           `bson:"created_at" json:"created_at"`
    UpdatedAt   time.Time           `bson:"updated_at" json:"updated_at"`
    DeletedAt   *time.Time          `bson:"deleted_at,omitempty" json:"-"`
}

type UserProfileResponse struct {
    ID          primitive.ObjectID  `json:"id"`
    Email       string              `json:"email"`
    FullName    string              `json:"full_name"`
    Bio         string              `json:"bio"`
    AvatarURL   string              `json:"avatar_url,omitempty"`
    CreatedAt   time.Time           `json:"created_at"`
}