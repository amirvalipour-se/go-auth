package redis

import (
	"go-auth/config"

	"github.com/redis/go-redis/v9"
)

func Connect(cfg *config.RedisConfig) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}
