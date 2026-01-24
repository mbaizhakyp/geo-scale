package main

import (
	"context"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	RedisAddr = "localhost:6379"
	Port      = ":8080"
)

func main() {
	// 1. Initialize Redis Client
	rdb := redis.NewClient(&redis.Options{
		Addr: RedisAddr,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	// 2. Setup Gin Router
	r := gin.Default()

	// 3. Define Endpoints
	r.GET("/density", func(c *gin.Context) {
		ctx := c.Request.Context()

		// Fetch all from "current_density"
		val, err := rdb.HGetAll(ctx, "current_density").Result()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch data"})
			return
		}

		c.JSON(http.StatusOK, val)
	})

	log.Printf("Starting Analytics API on %s...", Port)
	if err := r.Run(Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
