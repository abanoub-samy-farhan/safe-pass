package client

import (
	"os"

	"github.com/redis/go-redis/v9"
)

// DefaultAddr is where Redis / Valkey listen by default.
const DefaultAddr = "localhost:6379"

// Addr returns the Redis/Valkey address (override with REDIS_ADDR).
func Addr() string {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return addr
	}
	return DefaultAddr
}

// InitiateClient connects to the given logical database.
// Works with both Redis and Valkey (Arch Linux ships Valkey).
func InitiateClient(database int) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     Addr(),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       database,
	})
}
