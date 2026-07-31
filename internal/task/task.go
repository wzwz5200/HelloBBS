package task

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"bbs/internal/mailer"
	"bbs/internal/notification"
)

func NewServer(redisAddr, redisPassword string, redisDB int) *asynq.Server {
	return asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword, DB: redisDB},
		asynq.Config{
			Concurrency:     10,
			ShutdownTimeout: 30 * time.Second,
		},
	)
}

func NewClient(redisAddr, redisPassword string, redisDB int) *asynq.Client {
	return asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword, DB: redisDB})
}

func NewMux() *asynq.ServeMux {
	return asynq.NewServeMux()
}

const TypeSendMail = "mail:send"

type SendMailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

func EnqueueSendMail(client *asynq.Client, to, subject, html string) error {
	if client == nil {
		return errors.New("asynq client 为 nil")
	}
	if to == "" {
		return errors.New("收件人为空")
	}
	payload, err := json.Marshal(SendMailPayload{To: to, Subject: subject, HTML: html})
	if err != nil {
		return err
	}
	_, err = client.Enqueue(asynq.NewTask(TypeSendMail, payload))
	return err
}

func HandleSendMail(m mailer.Mailer) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p SendMailPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		return m.Send(p.To, p.Subject, p.HTML)
	}
}

const TypeCreateNotification = "notification:create"

type CreateNotificationPayload struct {
	RecipientID int64  `json:"recipient_id"`
	ActorID     int64  `json:"actor_id"`
	Type        string `json:"type"`
	RefType     string `json:"ref_type"`
	RefID       int64  `json:"ref_id"`
}

func EnqueueCreateNotification(client *asynq.Client, p CreateNotificationPayload) error {
	if client == nil {
		return errors.New("asynq client 为 nil")
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = client.Enqueue(asynq.NewTask(TypeCreateNotification, payload))
	return err
}

func HandleCreateNotification(db *gorm.DB, rdb *redis.Client) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p CreateNotificationPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		svc := notification.NewService(notification.NewRepo(db), rdb)
		return svc.Create(ctx, p.RecipientID, p.ActorID, p.Type, p.RefType, p.RefID)
	}
}
