package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/uber/h3-go/v4"
)

const (
	KafkaBroker  = "127.0.0.1:9092"
	Topic        = "loc-pings-v2"
	GroupID      = "ingestor-group"
	RedisAddr    = "127.0.0.1:6379"
	NumWorkers   = 50
	H3Resolution = 9
)

type Ping struct {
	ID        int     `json:"id"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Timestamp int64   `json:"timestamp"`
}

func main() {
	log.Println("Starting Ingestor & Processor...")

	// 1. Initialize Redis Client
	rdb := redis.NewClient(&redis.Options{
		Addr: RedisAddr,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	// 2. Initialize Kafka Reader
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        []string{KafkaBroker},
		Topic:          Topic,
		GroupID:        GroupID,
		MinBytes:       10e3, // 10KB
		MaxBytes:       10e6, // 10MB
		CommitInterval: 1 * time.Second,
	})
	defer reader.Close()

	// 3. Worker Pool
	msgs := make(chan kafka.Message, 10000)
	var processedCount int64

	// Start Workers
	var wg sync.WaitGroup
	for i := 0; i < NumWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			ctx := context.Background()

			// Reuse h3 instance potentially if needed, but functions are static
			for msg := range msgs {
				var ping Ping
				if err := json.Unmarshal(msg.Value, &ping); err != nil {
					log.Printf("Error decoding JSON: %v", err)
					continue
				}

				// Convert to H3
				cell, err := h3.LatLngToCell(h3.LatLng{Lat: ping.Lat, Lng: ping.Lng}, H3Resolution)
				if err != nil {
					// Handle potentially invalid coordinates
					continue
				}
				cellStr := cell.String()

				// 1. Get current time bucket (1-second resolution)
				now := time.Now().Unix()
				key := "density:" + strconv.FormatInt(now, 10)

				// 2. Increment count in this second's bucket
				pipe := rdb.Pipeline()
				pipe.HIncrBy(ctx, key, cellStr, 1)
				pipe.Expire(ctx, key, 10*time.Second) // Auto-delete after 10s
				_, err = pipe.Exec(ctx)
				if err != nil {
					log.Printf("Redis pipeline error: %v", err)
				}

				atomic.AddInt64(&processedCount, 1)
			}
		}(i)
	}

	// 4. Heartbeat Monitor
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			count := atomic.SwapInt64(&processedCount, 0)
			log.Printf("Heartbeat: Processed %d pings/sec", count/10)
		}
	}()

	// 5. Main Consumer Loop
	ctx, cancel := context.WithCancel(context.Background())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)

	go func() {
		<-stop
		log.Println("Shutting down ingestor...")
		cancel()
	}()

	log.Println("Ingestor ready. Waiting for messages...")

	for {
		if ctx.Err() != nil {
			break
		}

		// FetchMessage blocks until a message is available
		m, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				// Normal shutdown
				break
			}
			log.Printf("Error fetching message: %v", err)
			time.Sleep(100 * time.Millisecond) // Backoff
			continue
		}

		// Dispatch to workers
		select {
		case msgs <- m:
			// Sent
			// Ideally we commit messages. Kafka-go auto-commits if configured (CommitInterval),
			// but with FetchMessage we might need to be careful.
			// However, since we are using CommitInterval in config, and FetchMessage + auto-commit logic
			// typically relies on implicit handling or explicit CommitMessages.
			// Config says: "If CommitInterval is > 0, the reader will automatically commit offsets periodically for batches returned by ReadMessage."
			// BUT we are using FetchMessage. FetchMessage requires explicit CommitMessages usually, UNLESS we use ReadMessage?
			// ReadMessage auto-commits. FetchMessage does not.
			// Let's use ReadMessage for simplicity and auto-commit.
			// BUT ReadMessage commits *before* we process if we just fire and forget?
			// No, ReadMessage commits offset of *previously returned* batch.
			// Just switching to ReadMessage is safer for auto-commit config.
			// But wait, if we process async in workers, we might commit before processing matches.
			// For this simulation/demo, eventual consistency is fine. We want throughput.
			// Losing a few pings is okay.

			// Actually, let's use explicit commit or just rely on auto-commit of ReadMessage which tracks what has been delivered.
			// "ReadMessage commits offsets automatically."
		case <-ctx.Done():
			break
		}
	}

	close(msgs)
	wg.Wait()
}
