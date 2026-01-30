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
	NumShoppers   = 10000
	EmitFrequency = 1 * time.Second
)

// Global Bounding Box (for 5% Global Noise)
const (
	GlobalMinLat = 33.30
	GlobalMaxLat = 33.70
	GlobalMinLng = -87.00
	GlobalMaxLng = -86.50
)

// Shopper Types
type ShopperType int

const (
	TypeConsumer ShopperType = iota // 75%
	TypeNomad                       // 20%
	TypeNoise                       // 5%
)

// Hotspot Configuration (Commercial)
type RetailHub struct {
	Name   string
	Lat    float64
	Lng    float64
	Weight float64
	Sigma  float64
}

var Hubs = []RetailHub{
	{
		Name:   "Target (Brookwood)",
		Lat:    33.4735,
		Lng:    -86.7750,
		Weight: 0.30,
		Sigma:  0.005, // Tight retail cluster
	},
	{
		Name:   "The Summit",
		Lat:    33.4485,
		Lng:    -86.7289,
		Weight: 0.30,
		Sigma:  0.006,
	},
	{
		Name:   "UAB Campus",
		Lat:    33.5000,
		Lng:    -86.8000,
		Weight: 0.25,
		Sigma:  0.004,
	},
	{
		Name:   "Riverchase Galleria",
		Lat:    33.3780,
		Lng:    -86.8073,
		Weight: 0.15,
		Sigma:  0.006,
	},
}

// Residential Zone Configuration (Nomadic)
type ResidentialZone struct {
	Name  string
	Lat   float64
	Lng   float64
	Sigma float64
}

var ResidentialZones = []ResidentialZone{
	{
		Name:  "Hoover",
		Lat:   33.4050,
		Lng:   -86.8110,
		Sigma: 0.035, // High sigma for Alpha Blending
	},
	{
		Name:  "Bessemer",
		Lat:   33.4010,
		Lng:   -86.9540,
		Sigma: 0.035,
	},
	{
		Name:  "Mountain Brook",
		Lat:   33.4830,
		Lng:   -86.7560,
		Sigma: 0.030,
	},
	{
		Name:  "Gardendale",
		Lat:   33.6470,
		Lng:   -86.8120,
		Sigma: 0.035,
	},
	{
		Name:  "Trussville",
		Lat:   33.6190,
		Lng:   -86.6080,
		Sigma: 0.035,
	},
}

type Ping struct {
	ID        int     `json:"id"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Timestamp int64   `json:"timestamp"`
}

type Shopper struct {
	ID           int
	Type         ShopperType
	Lat          float64
	Lng          float64
	DestLat      float64
	DestLng      float64
	Speed        float64
	AssignedHub  *RetailHub
	AssignedZone *ResidentialZone // Current focus zone for nomad
}

func NewShopper(id int) *Shopper {
	s := &Shopper{
		ID:    id,
		Speed: 0.0001 + rand.Float64()*0.0002,
	}

	r := rand.Float64()

	if r < 0.75 {
		// 75% Consumer (Retail)
		s.Type = TypeConsumer
		hub := selectWeightedHub()
		s.AssignedHub = hub
		s.Lat = generateGaussianCoord(hub.Lat, hub.Sigma)
		s.Lng = generateGaussianCoord(hub.Lng, hub.Sigma)

	} else if r < 0.95 {
		// 20% Nomad (Residential)
		s.Type = TypeNomad
		// Initial assignment: Any zone (uniform random for start)
		zone := ResidentialZones[rand.Intn(len(ResidentialZones))]
		s.AssignedZone = &zone
		s.Lat = generateGaussianCoord(zone.Lat, zone.Sigma)
		s.Lng = generateGaussianCoord(zone.Lng, zone.Sigma)

	} else {
		// 5% Global Noise (Pure Random)
		s.Type = TypeNoise
		s.Lat = GlobalMinLat + rand.Float64()*(GlobalMaxLat-GlobalMinLat)
		s.Lng = GlobalMinLng + rand.Float64()*(GlobalMaxLng-GlobalMinLng)
	}

	s.PickNewDest()
	return s
}

func selectWeightedHub() *RetailHub {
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
	return &Hubs[0]
}

// Distance-Based Weighting for Nomads
func pickNextResidentialZone(currentLat, currentLng float64) *ResidentialZone {
	weights := make([]float64, len(ResidentialZones))
	totalWeight := 0.0

	for i, z := range ResidentialZones {
		distSq := (z.Lat-currentLat)*(z.Lat-currentLat) + (z.Lng-currentLng)*(z.Lng-currentLng)
		dist := math.Sqrt(distSq)

		// Weight = 1 / (Distance + Epsilon)
		// 3x more likely to be closer? The inverse function does this naturally.
		// Actually, let's just use inverse distance weighting.
		epsilon := 0.01 // Avoid division by zero and extreme bias at very close range
		weight := 1.0 / (dist + epsilon)

		// Optional: Cubic weighting to REALLY prefer closer zones if needed
		// weight = weight * weight * weight

		weights[i] = weight
		totalWeight += weight
	}

	r := rand.Float64() * totalWeight
	current := 0.0
	for i, w := range weights {
		current += w
		if r <= current {
			return &ResidentialZones[i]
		}
	}
	return &ResidentialZones[0]
}

func generateGaussianCoord(mean, sigma float64) float64 {
	return (rand.NormFloat64() * sigma) + mean
}

func (s *Shopper) PickNewDest() {
	if s.Type == TypeConsumer {
		// Consumer: Stick to assigned Hub
		s.DestLat = generateGaussianCoord(s.AssignedHub.Lat, s.AssignedHub.Sigma)
		s.DestLng = generateGaussianCoord(s.AssignedHub.Lng, s.AssignedHub.Sigma)

	} else if s.Type == TypeNomad {
		// Nomad: Pick a target zone (distance weighted) and drift there
		targetZone := pickNextResidentialZone(s.Lat, s.Lng)
		s.AssignedZone = targetZone // Update focus

		s.DestLat = generateGaussianCoord(targetZone.Lat, targetZone.Sigma)
		s.DestLng = generateGaussianCoord(targetZone.Lng, targetZone.Sigma)

	} else {
		// Global Noise: Pure Random Walk
		s.DestLat = GlobalMinLat + rand.Float64()*(GlobalMaxLat-GlobalMinLat)
		s.DestLng = GlobalMinLng + rand.Float64()*(GlobalMaxLng-GlobalMinLng)
	}
}

func (s *Shopper) Move() {
	dLat := s.DestLat - s.Lat
	dLng := s.DestLng - s.Lng
	distSq := dLat*dLat + dLng*dLng
	speedSq := s.Speed * s.Speed

	if distSq < speedSq {
		s.Lat = s.DestLat
		s.Lng = s.DestLng
		s.PickNewDest()
	} else {
		dist := math.Sqrt(distSq)
		ratio := s.Speed / dist
		s.Lat += dLat * ratio
		s.Lng += dLng * ratio
	}
}

func main() {
	log.Println("Starting Mobility Simulator...")
	log.Printf("Simulating %d shoppers (75%% Hubs, 20%% Nomadic, 5%% Global Noise)", NumShoppers)

	writer := &kafka.Writer{
		Addr:     kafka.TCP(KafkaBroker),
		Topic:    Topic,
		Balancer: &kafka.LeastBytes{},
		Async:    true,
	}
	defer writer.Close()

	shoppers := make([]*Shopper, NumShoppers)
	for i := 0; i < NumShoppers; i++ {
		shoppers[i] = NewShopper(i)
	}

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
