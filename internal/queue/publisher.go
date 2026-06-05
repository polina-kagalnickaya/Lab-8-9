package queue

import (
    "encoding/json"
    "time"

    "github.com/google/uuid"
)

type EventPublisher struct {
    client *RabbitMQClient
}

func NewEventPublisher(client *RabbitMQClient) *EventPublisher {
    return &EventPublisher{client: client}
}

type UserRegisteredEvent struct {
    UserID    string `json:"userId"`
    Email     string `json:"email"`
    FullName  string `json:"fullName"`
    CreatedAt string `json:"createdAt"`
}

func (p *EventPublisher) PublishUserRegistered(userID, email, fullName, createdAt string) error {
    if p.client == nil {
        return nil // RabbitMQ не подключен
    }
    
    payload := UserRegisteredEvent{
        UserID:    userID,
        Email:     email,
        FullName:  fullName,
        CreatedAt: createdAt,
    }
    
    payloadBytes, err := json.Marshal(payload)
    if err != nil {
        return err
    }
    
    msg := Message{
        EventID:   uuid.New().String(),
        EventType: "user.registered",
        Timestamp: time.Now(),
        Payload:   payloadBytes,
        Metadata: MessageMetadata{
            Attempt:       0,
            SourceService: "newyear-app",
        },
    }
    
    opts := &PublishOptions{Persistent: true}
    return p.client.Publish("app.events", "user.registered", msg, opts)
}