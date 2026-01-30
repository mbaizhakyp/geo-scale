package main

import (
	"context"
	"encoding/json"
	"log"
	"math"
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
	NumShoppers   = 10000 // Increased to 10k as per requirements
	EmitFrequency = 1 * time.Second
)

// Birmingham, AL Bounding Box (for Nomadic shoppers)
const (
	MinLat = 33.30
	MaxLat = 33.60
	MinLng = -86.95
	MaxLng = -86.65
)

// Hotspot Configuration
type RetailHub struct {
	Name   string
	Lat    float64
	Lng    float64
	Weight float64 // Probability weight for assignment
	Sigma  float64 // Standard deviation for Gaussian distribution (Controls spread)
}

var Hubs = []RetailHub{
	{
		Name:   "Target (Brookwood)",
		Lat:    33.4735,
		Lng:    -86.7750,
		Weight: 0.30,
		Sigma:  0.006, // Moderate cluster
	},
	{
		Name:   "The Summit",
		Lat:    33.4485,
		Lng:    -86.7289,
		Weight: 0.30,
		Sigma:  0.008, // Wider spread (large mall)
	},
	{
		Name:   "UAB Campus",
		Lat:    33.5000,
		Lng:    -86.8000,
		Weight: 0.25,
		Sigma:  0.004, // Tight cluster
	},
	{
		Name:   "Riverchase Galleria",
		Lat:    33.3780,
		Lng:    -86.8073,
		Weight: 0.15,
		Sigma:  0.007,
	},
}

type Ping struct {
	ID        int     `json:"id"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Timestamp int64   `json:"timestamp"`
}

type Shopper struct {
	ID          int
	Lat         float64
	Lng         float64
	DestLat     float64
	DestLng     float64
	Speed       float64
	IsNomadic   bool
	AssignedHub *RetailHub
}

func NewShopper(id int) *Shopper {
	s := &Shopper{
		ID:    id,
		Speed: 0.0001 + rand.Float64()*0.0002, // Approx 10-30m/s
	}

	// 80% Assigned to Hotspots, 20% Nomadic
	if rand.Float64() < 0.20 {
		s.IsNomadic = true
		s.Lat = MinLat + rand.Float64()*(MaxLat-MinLat)
		s.Lng = MinLng + rand.Float64()*(MaxLng-MinLng)
	} else {
		// Assign to a hub based on weights
		hub := selectWeightedHub()
		s.AssignedHub = hub
		s.IsNomadic = false

		// Initial position: Gaussian around hub
		s.Lat = generateGaussianCoord(hub.Lat, hub.Sigma)
		s.Lng = generateGaussianCoord(hub.Lng, hub.Sigma)
	}

	s.PickNewDest()
	return s
}

func selectWeightedHub() *RetailHub {
	// Simple roulette wheel selection
	// Note: Weights in Hubs array should ideally sum to 1.0, but this handles if they don't
	totalWeight := 0.0
	for _, h := range Hubs {
		totalWeight += h.Weight
	}

	r := rand.Float64() * totalWeight
	current := 0.0
	for i := range Hubs {
		current += Hubs[i].Weight
		if r <= current {
			return &Hubs[i]
		}
	}
	return &Hubs[0] // Fallback
}

func generateGaussianCoord(mean, sigma float64) float64 {
	return (rand.NormFloat64() * sigma) + mean
}

func (s *Shopper) PickNewDest() {
	if s.IsNomadic {
		// Random destination in global bounding box
		s.DestLat = MinLat + rand.Float64()*(MaxLat-MinLat)
		s.DestLng = MinLng + rand.Float64()*(MaxLng-MinLng)
	} else {
		// Gaussian destination around assigned hub
		s.DestLat = generateGaussianCoord(s.AssignedHub.Lat, s.AssignedHub.Sigma)
		s.DestLng = generateGaussianCoord(s.AssignedHub.Lng, s.AssignedHub.Sigma)
	}
}

func (s *Shopper) Move() {
	// Simple vector movement
	dLat := s.DestLat - s.Lat
	dLng := s.DestLng - s.Lng
	distSq := dLat*dLat + dLng*dLng
	speedSq := s.Speed * s.Speed

	if distSq < speedSq {
		// Arrived
		s.Lat = s.DestLat
		s.Lng = s.DestLng
		s.PickNewDest()
	} else {
		// Move towards dest
		dist := math.Sqrt(distSq)
		ratio := s.Speed / dist
		s.Lat += dLat * ratio
		s.Lng += dLng * ratio
	}
}

func main() {
	log.Println("Starting Mobility Simulator...")
	log.Printf("Simulating %d shoppers (80%% Hub-bound, 20%% Nomadic)", NumShoppers)

	// 1. Initialize Kafka Writer
	writer := &kafka.Writer{
		Addr:     kafka.TCP(KafkaBroker),
		Topic:    Topic,
		Balancer: &kafka.LeastBytes{},
		Async:    true,
	}
	defer writer.Close()

	// 2. Initialize Shoppers
	shoppers := make([]*Shopper, NumShoppers)
	for i := 0; i < NumShoppers; i++ {
		shoppers[i] = NewShopper(i)
	}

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

				ping := Ping{
					ID:        s.ID,
					Lat:       s.Lat,
					Lng:       s.Lng,
					Timestamp: now,
				}

				bytes, _ := json.Marshal(ping)

				batchMessages = append(batchMessages, kafka.Message{
					Key:   nil,
					Value: bytes,
				})
			}

			err := writer.WriteMessages(context.Background(), batchMessages...)
			if err != nil {
				log.Printf("Error writing batch: %v", err)
			}

			if tickCount%5 == 0 {
				log.Printf("Emitted %d pings (Tick: %d)", len(batchMessages), tickCount)
			}
		}
	}
}
