package models

import (
    "time"
    
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type File struct {
    ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    UserID       primitive.ObjectID `bson:"user_id" json:"user_id"`
    OriginalName string             `bson:"original_name" json:"original_name"`
    ObjectKey    string             `bson:"object_key" json:"-"`
    Size         int64              `bson:"size" json:"size"`
    Mimetype     string             `bson:"mimetype" json:"mimetype"`
    Bucket       string             `bson:"bucket" json:"-"`
    CreatedAt    time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt    time.Time          `bson:"updated_at" json:"updated_at"`
    DeletedAt    *time.Time         `bson:"deleted_at,omitempty" json:"-"`
}

type FileResponse struct {
    ID           primitive.ObjectID `json:"id"`
    UserID       primitive.ObjectID `json:"user_id"`
    OriginalName string             `json:"original_name"`
    Size         int64              `json:"size"`
    Mimetype     string             `json:"mimetype"`
    CreatedAt    time.Time          `json:"created_at"`
}