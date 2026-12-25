package cache

import (
	"log"

	"github.com/redis/go-redis/v9"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
)

type Cache struct {
	logger *log.Logger
	client *redis.Client
	config *config.Config
}

type CacheResult struct {
	Key                 string
	Queue               string
	Item                string
	Data                string
	ExpirationInSeconds int
	Message             string
}

type CacheErrorResult struct {
	Error string
}
