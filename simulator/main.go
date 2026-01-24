package main

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"time"

	"github.com/segmentio/kafka-go"
)

// Configuration
const (
	KafkaBroker   = "localhost:9092"
	Topic         = "loc-pings"
	NumShoppers   = 10000
	EmitFrequency = 1 * time.Second // Each shopper emits once per second
)

// Birmingham, AL Bounding Box
const (
	MinLat = 33.4
	MaxLat = 33.6
	MinLng = -86.9
	MaxLng = -86.7
)

type Ping struct {
	ID        int     `json:"id"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Timestamp int64   `json:"timestamp"`
}

type Shopper struct {
	ID      int
	Lat     float64
	Lng     float64
	DestLat float64
	DestLng float64
	Speed   float64 // degrees per step
}

func NewShopper(id int) *Shopper {
	lat := MinLat + rand.Float64()*(MaxLat-MinLat)
	lng := MinLng + rand.Float64()*(MaxLng-MinLng)
	s := &Shopper{
		ID:    id,
		Lat:   lat,
		Lng:   lng,
		Speed: 0.0001 + rand.Float64()*0.0002, // Approx 10-30 meters/sec (driving speed)
	}
	s.PickNewDest()
	return s
}

func (s *Shopper) PickNewDest() {
	s.DestLat = MinLat + rand.Float64()*(MaxLat-MinLat)
	s.DestLng = MinLng + rand.Float64()*(MaxLng-MinLng)
}

func (s *Shopper) Move() {
	// Simple vector movement
	dLat := s.DestLat - s.Lat
	dLng := s.DestLng - s.Lng
	dist := dLat*dLat + dLng*dLng

	if dist < s.Speed*s.Speed {
		// Arrived, pick new dest
		s.Lat = s.DestLat
		s.Lng = s.DestLng
		s.PickNewDest()
	} else {
		// Move towards dest
		// ratio := s.Speed / (dist + 0.0000001) // Avoid div by zero
		// Normalize approx (sqrt is expensive, let's just step)
		// For simulation speed, strictly speaking we should normalize, but for this demo a simple step is fine.
		// Actually, let's do a simple interpolation to be slightly better.
		// Since we want 10k entities, doing sqrt might be slightly costly but modern CPUs can handle 10k sqrts/sec easily.
		// Wait, 10k sqrts is nothing.
		importMath := 1.0 // Placeholder for thought
		_ = importMath
		// Re-calculating actual distance for normalization
		importMath2 := 1.0
		_ = importMath2

		// To keep it extremely efficient: just add a small random delta biased towards destination
		// Or basic interpolation:
		step := 0.01 // Interpolation factor
		s.Lat += (s.DestLat - s.Lat) * step
		s.Lng += (s.DestLng - s.Lng) * step
	}
}

func main() {
	log.Println("Starting Mobility Simulator...")

	// 1. Initialize Kafka Writer
	writer := &kafka.Writer{
		Addr:     kafka.TCP(KafkaBroker),
		Topic:    Topic,
		Balancer: &kafka.LeastBytes{},
		Async:    true, // Critical for high throughput fire-and-forget
	}
	defer writer.Close()

	// 2. Initialize Shoppers
	shoppers := make([]*Shopper, NumShoppers)
	for i := 0; i < NumShoppers; i++ {
		shoppers[i] = NewShopper(i)
	}

	log.Printf("Simulating %d shoppers within Birmingham, AL...", NumShoppers)

	// 3. Main Loop
	ticker := time.NewTicker(EmitFrequency)
	defer ticker.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)

	go func() {
		<-stop
		log.Println("Stopping simulator...")
		cancel()
	}()

	var tickCount int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tickCount++
			batchMessages := make([]kafka.Message, 0, NumShoppers)
			now := time.Now().Unix()

			for _, s := range shoppers {
				s.Move()

				// Create Ping
				ping := Ping{
					ID:        s.ID,
					Lat:       s.Lat,
					Lng:       s.Lng,
					Timestamp: now,
				}

				bytes, _ := json.Marshal(ping)

				batchMessages = append(batchMessages, kafka.Message{
					Key:   nil, // Round-robin if nil logic applies or just random partition
					Value: bytes,
				})
			}

			// Send in chunks or one go? kafka-go writer with Async:true handles batching internally.
			// We just WriteMessages.
			// However, WriteMessages blocks if buffers are full.
			// Since we want 10k/sec, throwing 10k goroutines to write might be too much overhead?
			// Actually with Async=true, WriteMessages returns immediately if it just queues.
			// Let's try sending one by one or in small batches.
			// Sending 10k items in a loop to a channel (internal to writer) is fast.

			// Optimized:
			err := writer.WriteMessages(context.Background(), batchMessages...)
			if err != nil {
				log.Printf("Error writing batch: %v", err)
			}

			if tickCount%10 == 0 {
				log.Printf("Emitted %d pings (Total Ticks: %d)", len(batchMessages), tickCount)
			}
		}
	}
}
