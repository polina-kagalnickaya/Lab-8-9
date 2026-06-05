package repository

import (
    "context"
    "time"
    
    "newyear-app/internal/models"
    
    "go.mongodb.org/mongo-driver/bson"
    "go.mongodb.org/mongo-driver/bson/primitive"
    "go.mongodb.org/mongo-driver/mongo"
)

type FileRepository struct {
    collection *mongo.Collection
}

func NewFileRepository(db *mongo.Database) *FileRepository {
    collection := db.Collection("files")
    
    ctx := context.Background()
    indexes := []mongo.IndexModel{
        {
            Keys: bson.D{{Key: "user_id", Value: 1}},
        },
        {
            Keys: bson.D{{Key: "deleted_at", Value: 1}},
        },
        {
            Keys: bson.D{{Key: "object_key", Value: 1}},
        },
    }
    collection.Indexes().CreateMany(ctx, indexes)
    
    return &FileRepository{collection: collection}
}

func (r *FileRepository) Create(file *models.File) error {
    ctx := context.Background()
    file.ID = primitive.NewObjectID()
    file.CreatedAt = time.Now()
    file.UpdatedAt = time.Now()
    
    _, err := r.collection.InsertOne(ctx, file)
    return err
}

func (r *FileRepository) FindByID(id primitive.ObjectID) (*models.File, error) {
    ctx := context.Background()
    filter := bson.M{
        "_id": id,
        "deleted_at": nil,
    }
    
    var file models.File
    err := r.collection.FindOne(ctx, filter).Decode(&file)
    if err != nil {
        return nil, err
    }
    
    return &file, nil
}

func (r *FileRepository) FindByUserAndID(userID, fileID primitive.ObjectID) (*models.File, error) {
    ctx := context.Background()
    filter := bson.M{
        "_id": fileID,
        "user_id": userID,
        "deleted_at": nil,
    }
    
    var file models.File
    err := r.collection.FindOne(ctx, filter).Decode(&file)
    if err != nil {
        return nil, err
    }
    
    return &file, nil
}

func (r *FileRepository) SoftDelete(id primitive.ObjectID) error {
    ctx := context.Background()
    now := time.Now()
    
    filter := bson.M{"_id": id}
    update := bson.M{
        "$set": bson.M{
            "deleted_at": now,
            "updated_at": now,
        },
    }
    
    _, err := r.collection.UpdateOne(ctx, filter, update)
    return err
}

func (r *FileRepository) GetFilesByUserID(userID primitive.ObjectID) ([]models.File, error) {
    ctx := context.Background()
    filter := bson.M{
        "user_id": userID,
        "deleted_at": nil,
    }
    
    cursor, err := r.collection.Find(ctx, filter)
    if err != nil {
        return nil, err
    }
    defer cursor.Close(ctx)
    
    var files []models.File
    if err := cursor.All(ctx, &files); err != nil {
        return nil, err
    }
    
    return files, nil
}
