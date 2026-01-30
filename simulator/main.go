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
	Topic         = "loc-pings-v2"
	NumShoppers   = 10000
	EmitFrequency = 1 * time.Second
)

// Global Center for Attractor (Downtown Birmingham approx)
const (
	CenterLat = 33.5186
	CenterLng = -86.8104
	MaxRadius = 0.40 // ~40-50km roughly in degrees
)

// Shopper Types
type ShopperType int

const (
	TypeConsumer ShopperType = iota
	TypeNomad
	TypeNoise
)

// --- Major Road Network (Simplified Segments) ---
type Segment struct {
	StartLat, StartLng float64
	EndLat, EndLng     float64
}

var MajorRoads = []Segment{
	// I-65 (North-South spine)
	{33.6000, -86.8200, 33.5000, -86.8200},
	{33.5000, -86.8200, 33.4000, -86.8000},

	// I-20/59 (East-West diagonal)
	{33.5400, -86.9500, 33.5200, -86.8000}, // West side
	{33.5200, -86.8000, 33.5600, -86.6500}, // East side (airport area)

	// US-280 (Southeast corridor - major retail vein)
	{33.4800, -86.7900, 33.4000, -86.7000},
	{33.4000, -86.7000, 33.3500, -86.6500},

	// I-459 (Southern loop)
	{33.3500, -86.9000, 33.3500, -86.8000}, // Hoover area
	{33.3500, -86.8000, 33.4500, -86.6500}, // Towards Trussville
}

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
		Sigma:  0.005,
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
	{Name: "Hoover", Lat: 33.4050, Lng: -86.8110, Sigma: 0.035},
	{Name: "Bessemer", Lat: 33.4010, Lng: -86.9540, Sigma: 0.035},
	{Name: "Mountain Brook", Lat: 33.4830, Lng: -86.7560, Sigma: 0.030},
	{Name: "Gardendale", Lat: 33.6470, Lng: -86.8120, Sigma: 0.035},
	{Name: "Trussville", Lat: 33.6190, Lng: -86.6080, Sigma: 0.035},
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
	AssignedZone *ResidentialZone
}

func NewShopper(id int) *Shopper {
	s := &Shopper{
		ID:    id,
		Speed: 0.0001 + rand.Float64()*0.0002,
	}

	r := rand.Float64()

	if r < 0.75 {
		// 75% Consumer
		s.Type = TypeConsumer
		hub := selectWeightedHub()
		s.AssignedHub = hub
		s.Lat = generateGaussianCoord(hub.Lat, hub.Sigma)
		s.Lng = generateGaussianCoord(hub.Lng, hub.Sigma)

	} else if r < 0.95 {
		// 20% Nomad
		s.Type = TypeNomad
		zone := ResidentialZones[rand.Intn(len(ResidentialZones))]
		s.AssignedZone = &zone
		s.Lat = generateGaussianCoord(zone.Lat, zone.Sigma)
		s.Lng = generateGaussianCoord(zone.Lng, zone.Sigma)

	} else {
		// 5% Global Noise
		s.Type = TypeNoise
		// Random start near center + wide noise
		s.Lat = generateGaussianCoord(CenterLat, 0.1)
		s.Lng = generateGaussianCoord(CenterLng, 0.1)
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

func pickNextResidentialZone(currentLat, currentLng float64) *ResidentialZone {
	weights := make([]float64, len(ResidentialZones))
	totalWeight := 0.0
	for i, z := range ResidentialZones {
		distSq := (z.Lat-currentLat)*(z.Lat-currentLat) + (z.Lng-currentLng)*(z.Lng-currentLng)
		dist := math.Sqrt(distSq)
		weight := 1.0 / (dist + 0.01)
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

// Geometric primitives for snapping
func distToSegment(lat, lng, sLat, sLng, eLat, eLng float64) (float64, float64, float64) {
	// Vector segment
	dx := eLat - sLat
	dy := eLng - sLng
	if dx == 0 && dy == 0 {
		return math.Hypot(lat-sLat, lng-sLng), sLat, sLng
	}

	// Project point onto line (parameter t)
	t := ((lat-sLat)*dx + (lng-sLng)*dy) / (dx*dx + dy*dy)

	// Clamp to segment [0, 1]
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}

	nearestLat := sLat + t*dx
	nearestLng := sLng + t*dy
	dist := math.Hypot(lat-nearestLat, lng-nearestLng)
	return dist, nearestLat, nearestLng
}

func snapToRoads(lat, lng float64) (float64, float64) {
	minDist := 100.0 // Large init
	bestLat, bestLng := lat, lng

	snapThreshold := 0.015 // ~1.5km capture radius

	for _, seg := range MajorRoads {
		d, nLat, nLng := distToSegment(lat, lng, seg.StartLat, seg.StartLng, seg.EndLat, seg.EndLng)
		if d < minDist {
			minDist = d
			bestLat = nLat
			bestLng = nLng
		}
	}

	if minDist < snapThreshold {
		// Add small jitter so they don't form a perfect single-pixel line
		jitter := 0.0003
		return bestLat + (rand.Float64()-0.5)*jitter, bestLng + (rand.Float64()-0.5)*jitter
	}

	return lat, lng
}

func snapToParking(lat, lng float64, hub *RetailHub) (float64, float64) {
	// Simulate parking grid logic: Snap to 0.001 grid (~100m)
	gridSize := 0.0008
	snappedLat := math.Round(lat/gridSize) * gridSize
	snappedLng := math.Round(lng/gridSize) * gridSize

	// Ensure we don't snap too far from the Gaussian result (limit error)
	// Just return snapped
	return snappedLat, snappedLng
}

func (s *Shopper) PickNewDest() {
	if s.Type == TypeConsumer {
		// Retail: Gaussian -> Snap to "Parking Grid"
		rawLat := generateGaussianCoord(s.AssignedHub.Lat, s.AssignedHub.Sigma)
		rawLng := generateGaussianCoord(s.AssignedHub.Lng, s.AssignedHub.Sigma)
		s.DestLat, s.DestLng = snapToParking(rawLat, rawLng, s.AssignedHub)

	} else if s.Type == TypeNomad {
		// Nomad: Zone -> Gaussian -> Snap to Road
		targetZone := pickNextResidentialZone(s.Lat, s.Lng)
		s.AssignedZone = targetZone

		rawLat := generateGaussianCoord(targetZone.Lat, targetZone.Sigma)
		rawLng := generateGaussianCoord(targetZone.Lng, targetZone.Sigma)

		s.DestLat, s.DestLng = snapToRoads(rawLat, rawLng)

	} else {
		// Noise: Pure Random -> Global Attractor check later
		s.DestLat = generateGaussianCoord(CenterLat, 0.15)
		s.DestLng = generateGaussianCoord(CenterLng, 0.15)
	}
}

func (s *Shopper) Move() {
	// 1. Calculate Vector
	dLat := s.DestLat - s.Lat
	dLng := s.DestLng - s.Lng
	distSq := dLat*dLat + dLng*dLng

	// 2. Global Attractor (Boundary Dissolution)
	// If too far from center, pull back slightly
	distFromCenter := math.Hypot(s.Lat-CenterLat, s.Lng-CenterLng)
	if distFromCenter > MaxRadius {
		// Gentle pull towards center
		pullStr := 0.00005
		s.Lat += (CenterLat - s.Lat) * pullStr
		s.Lng += (CenterLng - s.Lng) * pullStr
	}

	speedSq := s.Speed * s.Speed

	if distSq < speedSq {
		// Arrived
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
	log.Printf("Simulating %d shoppers (Road-Snapped & Micro-Grid)", NumShoppers)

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
