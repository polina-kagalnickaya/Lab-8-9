package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQClient struct {
	conn         *amqp.Connection
	channel      *amqp.Channel
	url          string
	mu           sync.RWMutex
	reconnecting bool
}

type Message struct {
	EventID   string          `json:"eventId"`
	EventType string          `json:"eventType"`
	Timestamp time.Time       `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
	Metadata  MessageMetadata `json:"metadata"`
}

type MessageMetadata struct {
	Attempt       int    `json:"attempt"`
	SourceService string `json:"sourceService"`
}

type PublishOptions struct {
	Persistent bool
	Priority   uint8
}

func NewRabbitMQClient(host, port, user, password string) (*RabbitMQClient, error) {
	url := fmt.Sprintf("amqp://%s:%s@%s:%s/", user, password, host, port)
	client := &RabbitMQClient{url: url}
	
	if err := client.connect(); err != nil {
		return nil, err
	}
	
	return client, nil
}

func (r *RabbitMQClient) connect() error {
	conn, err := amqp.Dial(r.url)
	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}
	
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to open channel: %w", err)
	}
	
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.conn != nil {
		r.conn.Close()
	}
	if r.channel != nil {
		r.channel.Close()
	}
	
	r.conn = conn
	r.channel = ch
	
	err = r.channel.Qos(1, 0, false)
	if err != nil {
		return fmt.Errorf("failed to set QoS: %w", err)
	}
	
	return nil
}

func (r *RabbitMQClient) EnsureConnected() error {
	r.mu.RLock()
	connClosed := r.conn == nil || r.conn.IsClosed()
	r.mu.RUnlock()
	
	if connClosed {
		return r.connect()
	}
	return nil
}

func (r *RabbitMQClient) Publish(exchange, routingKey string, payload interface{}, opts *PublishOptions) error {
	if err := r.EnsureConnected(); err != nil {
		return err
	}
	
	r.mu.RLock()
	ch := r.channel
	r.mu.RUnlock()
	
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}
	
	msg := amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Transient,
		Timestamp:    time.Now(),
	}
	
	if opts != nil && opts.Persistent {
		msg.DeliveryMode = amqp.Persistent
	}
	
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	return ch.PublishWithContext(ctx, exchange, routingKey, false, false, msg)
}

func (r *RabbitMQClient) Consume(queue string, handler func(Message) error) error {
	if err := r.EnsureConnected(); err != nil {
		return err
	}
	
	r.mu.RLock()
	ch := r.channel
	r.mu.RUnlock()
	
	deliveries, err := ch.Consume(
		queue,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}
	
	go func() {
		for delivery := range deliveries {
			var msg Message
			if err := json.Unmarshal(delivery.Body, &msg); err != nil {
				log.Printf("Failed to unmarshal message: %v", err)
				delivery.Nack(false, false)
				continue
			}
			
			log.Printf("Received message: eventId=%s, eventType=%s, attempt=%d", 
				msg.EventID, msg.EventType, msg.Metadata.Attempt)
			
			if err := handler(msg); err != nil {
				log.Printf("Handler error: %v", err)
				msg.Metadata.Attempt++
				
				if msg.Metadata.Attempt >= 3 {
					log.Printf("Message %s exceeded max attempts, sending to DLQ", msg.EventID)
					delivery.Nack(false, false)
				} else {
					delivery.Nack(true, true)
				}
			} else {
				delivery.Ack(false)
				log.Printf("Message %s processed successfully", msg.EventID)
			}
		}
	}()
	
	return nil
}

func (r *RabbitMQClient) DeclareInfrastructure() error {
	if err := r.EnsureConnected(); err != nil {
		return err
	}
	
	r.mu.RLock()
	ch := r.channel
	r.mu.RUnlock()
	
	err := ch.ExchangeDeclare(
		"app.events",
		"direct",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to declare exchange 'app.events': %w", err)
	}
	
	err = ch.ExchangeDeclare(
		"app.dlx",
		"direct",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to declare DLX: %w", err)
	}
	
	_, err = ch.QueueDeclare(
		"wp.auth.user.registered",
		true,
		false,
		false,
		false,
		amqp.Table{
			"x-dead-letter-exchange":    "app.dlx",
			"x-dead-letter-routing-key": "user.registered",
		},
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}
	
	_, err = ch.QueueDeclare(
		"wp.auth.user.registered.dlq",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to declare DLQ: %w", err)
	}
	
	err = ch.QueueBind(
		"wp.auth.user.registered",
		"user.registered",
		"app.events",
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind queue: %w", err)
	}
	
	err = ch.QueueBind(
		"wp.auth.user.registered.dlq",
		"user.registered",
		"app.dlx",
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind DLQ: %w", err)
	}
	
	log.Println("RabbitMQ infrastructure declared successfully")
	return nil
}

func (r *RabbitMQClient) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.channel != nil {
		r.channel.Close()
	}
	if r.conn != nil {
		return r.conn.Close()
	}
	return nil
}