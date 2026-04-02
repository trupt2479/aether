package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/trupt2479/aether/internal/limiter"
)

func main() {
	ctx := context.Background()

	// Initialize Redis client configured for high concurrency
	rdb := redis.NewClient(&redis.Options{
		Addr:         "localhost:6379",
		PoolSize:     100, // Support 100 concurrent connections
		MinIdleConns: 10,  // Keep at least 10 idle connections for immediate bursts
	})

	// Verify connection to the distributed state store
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("CRITICAL: Failed to connect to Redis state store: %v", err)
	}
	log.Println("SUCCESS: Connected to Redis state store.")

	// Instantiate the core rate limiter: 100 requests per 60 seconds
	rateLimiter := limiter.NewRateLimiter(rdb, 100, 60*time.Second)

	// Setup HTTP Multiplexer
	mux := http.NewServeMux()

	// Test resource endpoint wrapped by our RateLimiter Middleware
	mux.Handle("/api/v1/resource", rateLimiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})))

	// Start Engine on Port 8080
	log.Println("Aether Engine started. Listening on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("CRITICAL: Server crashed: %v", err)
	}
}
