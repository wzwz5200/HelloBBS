package task

import (
	"time"

	"github.com/hibiken/asynq"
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
