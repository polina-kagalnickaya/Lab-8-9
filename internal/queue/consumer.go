package queue

import (
	"encoding/json"
	"fmt"
	"log"
	"net/smtp"
	"time"
)

type EmailService struct {
	host     string
	port     string
	user     string
	password string
	from     string
}

func NewEmailService(host, port, user, password, from string) *EmailService {
	return &EmailService{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		from:     from,
	}
}

func (e *EmailService) SendWelcomeEmail(to, name, userID string) error {
	subject := "Добро пожаловать в Новогодние желания 2026!"
	
	htmlBody := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="font-family: Arial, sans-serif; max-width: 600px; margin: 0 auto;">
	<div style="background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%); padding: 30px; text-align: center; border-radius: 20px 20px 0 0;">
		<h1 style="color: white;">🎄 Новогодние желания 2026</h1>
	</div>
	<div style="padding: 30px; background: #f9f9f9; border-radius: 0 0 20px 20px;">
		<h2>Здравствуйте, %s!</h2>
		<p>Спасибо за регистрацию в нашем приложении!</p>
		<p><strong>ID вашего аккаунта:</strong> %s</p>
		<p>Теперь вы можете:</p>
		<ul>
			<li>✨ Добавлять свои новогодние желания</li>
			<li>🎯 Следить за их исполнением</li>
			<li>👥 Делиться желаниями с друзьями</li>
		</ul>
		<div style="text-align: center; margin: 30px 0;">
			<a href="http://localhost:4200/login" style="background: #764ba2; color: white; padding: 12px 30px; text-decoration: none; border-radius: 25px;">Войти в аккаунт</a>
		</div>
		<p style="color: #666; font-size: 12px;">С наступающим Новым годом! 🎄</p>
	</div>
</body>
</html>
`, name, userID)
	
	addr := fmt.Sprintf("%s:%s", e.host, e.port)
	auth := smtp.PlainAuth("", e.user, e.password, e.host)
	
	headers := make(map[string]string)
	headers["From"] = e.from
	headers["To"] = to
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"
	
	message := ""
	for k, v := range headers {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + htmlBody
	
	err := smtp.SendMail(addr, auth, e.from, []string{to}, []byte(message))
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}
	
	log.Printf("Welcome email sent to %s", to)
	return nil
}

type CacheInterface interface {
    SetString(key string, value string, ttl time.Duration) error
    GetString(key string) (string, error)
    AcquireLock(lockKey string, ttl time.Duration) (bool, error)
    ReleaseLock(lockKey string) error
}

type EventConsumer struct {
	client       *RabbitMQClient
	emailService *EmailService
	redisCache   CacheInterface
}

func NewEventConsumer(client *RabbitMQClient, emailService *EmailService, cache CacheInterface) *EventConsumer {
	return &EventConsumer{
		client:       client,
		emailService: emailService,
		redisCache:   cache,
	}
}

func (c *EventConsumer) isEventProcessed(eventID string) (bool, error) {
	key := fmt.Sprintf("processed:event:%s", eventID)
	_, err := c.redisCache.GetString(key)
	if err != nil {
		return false, nil
	}
	return true, nil
}

func (c *EventConsumer) markEventAsProcessed(eventID string) error {
	key := fmt.Sprintf("processed:event:%s", eventID)
	return c.redisCache.SetString(key, "processed", 24*time.Hour)
}

func (c *EventConsumer) HandleUserRegistered(rawMsg Message) error {
    log.Printf("Processing user.registered event: %s", rawMsg.EventID)
    
    
    lockKey := fmt.Sprintf("lock:event:%s", rawMsg.EventID)
    
    acquired, err := c.redisCache.AcquireLock(lockKey, 30*time.Second)
    if err != nil {
        return fmt.Errorf("failed to acquire lock: %w", err)
    }
    if !acquired {
		
        log.Printf("Event %s is already being processed by another instance, skipping", rawMsg.EventID)
        return nil
    }
    
    
    defer c.redisCache.ReleaseLock(lockKey)
    
    
    processed, err := c.isEventProcessed(rawMsg.EventID)
    if err != nil {
        log.Printf("Failed to check event processed status: %v", err)
    } else if processed {
        log.Printf("Event %s already processed, skipping", rawMsg.EventID)
        return nil
    }
    
    
    var payload struct {
        UserID    string `json:"userId"`
        Email     string `json:"email"`
        FullName  string `json:"fullName"`
        CreatedAt string `json:"createdAt"`
    }
    
    if err := json.Unmarshal(rawMsg.Payload, &payload); err != nil {
        return fmt.Errorf("failed to unmarshal payload: %w", err)
    }
    

    if err := c.emailService.SendWelcomeEmail(payload.Email, payload.FullName, payload.UserID); err != nil {
        return fmt.Errorf("failed to send welcome email: %w", err)
    }
    
    
    if err := c.markEventAsProcessed(rawMsg.EventID); err != nil {
        log.Printf("Warning: failed to mark event as processed: %v", err)
    }
    
    log.Printf("Successfully processed user.registered event for user %s", payload.UserID)
    return nil
}

func (c *EventConsumer) Start() error {
	log.Println("Starting event consumer for queue: wp.auth.user.registered")
	
	return c.client.Consume("wp.auth.user.registered", func(msg Message) error {
		switch msg.EventType {
		case "user.registered":
			return c.HandleUserRegistered(msg)
		default:
			log.Printf("Unknown event type: %s", msg.EventType)
			return nil
		}
	})
}

