package utils

import (
    "fmt"
    "go.mongodb.org/mongo-driver/bson/primitive"
)

// ObjectIDToUint конвертирует ObjectID в uint для использования в Redis
func ObjectIDToUint(id primitive.ObjectID) uint {
    if id.IsZero() {
        return 0
    }
    // Используем timestamp из ObjectID
    return uint(id.Timestamp().Unix())
}

// StringToObjectID конвертирует строку в ObjectID
func StringToObjectID(s string) (primitive.ObjectID, error) {
	return primitive.ObjectIDFromHex(s)
}

// UintToObjectID конвертирует uint в ObjectID (для совместимости с Redis)
func UintToObjectID(id uint) primitive.ObjectID {
	// Это не идеально, но для демо подходит
	hex := fmt.Sprintf("%024x", id)
	objID, _ := primitive.ObjectIDFromHex(hex)
	return objID
}