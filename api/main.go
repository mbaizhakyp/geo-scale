package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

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

	// CORS Middleware
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	// 3. Define Endpoints
	r.GET("/density", func(c *gin.Context) {
		ctx := c.Request.Context()
		now := time.Now().Unix()

		// Aggregation window: fetch last 4 seconds
		// E.g. [now, now-1, now-2, now-3]
		pipe := rdb.Pipeline()
		for i := 0; i < 4; i++ {
			key := "density:" + strconv.FormatInt(now-int64(i), 10)
			pipe.HGetAll(ctx, key)
		}

		cmds, err := pipe.Exec(ctx)
		if err != nil && err != redis.Nil {
			log.Printf("Redis error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch data"})
			return
		}

		// Merge results
		totalDensity := make(map[string]int)
		for _, cmd := range cmds {
			res, ok := cmd.(*redis.MapStringStringCmd)
			if !ok {
				continue
			}
			val, _ := res.Result()
			for h3Idx, countStr := range val {
				count, _ := strconv.Atoi(countStr)
				totalDensity[h3Idx] += count
			}
		}

		c.JSON(http.StatusOK, totalDensity)
	})

	log.Printf("Starting Analytics API on %s...", Port)
	if err := r.Run(Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
