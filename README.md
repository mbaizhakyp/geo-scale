# High-Throughput Geospatial Analytics Pipeline

A robust, scalable real-time geospatial data processing pipeline written in Go and TypeScript. This project simulates **10,000 active shoppers/vehicles** moving through Birmingham, AL, ingests their movement data via **Kafka**, processes it into **H3 hexagonal grids** for efficient spatial indexing, and exposes real-time density metrics via a **Next.js** dashboard with 3D visualizations.

## 🚀 Features

- **High-Throughput Ingestion**: Handles 10,000+ location events per second using Apache Kafka.
- **Geospatial Indexing**: Utilizes Uber’s H3 (Hexagonal Hierarchical Spatial Index) for fast, uniform spatial bucketing (Resolution 9).
- **Real-Time Analytics**: Aggregates density data in Redis with atomic operations for millisecond-latency queries.
- **3D Visualization**: Interactive, hardware-accelerated map using **Deck.GL** and **Mapbox GL JS**.
- **Modern Frontend**: Built with Next.js 14 (App Router), Tailwind CSS, and SWR for polled real-time updates.

## 🏗 System Architecture

The data flows from the simulator to the frontend dashboard in a unidirectional pipeline:

```mermaid
graph TD
    Sim[Mobility Simulator (Go)] -->|JSON Pings (10k/sec)| Kafka{Kafka Topic: loc-pings}
    Kafka -->|Consumer Group| Ingest[Ingestor Service (Go)]
    Ingest -->|Lat/Lng -> H3 Index| H3[Uber H3 Lib]
    H3 -->|HINCRBY| Redis[(Redis)]
    
    subgraph Frontend Layer
        Browser[Next.js Dashboard] -->|GET /density (1s Poll)| API[Analytics API (Go)]
    end
    
    API -->|HGETALL| Redis
```

## 🛠 Technology Stack

### Backend
- **Go (Golang)**: Core language for high-performance services (Simulator, Ingestor, API).
- **Apache Kafka**: Distributed event streaming platform for decoupling ingestion from processing.
- **Redis**: In-memory data structure store for high-speed counter aggregation.
- **Uber H3**: Hexagonal hierarchical spatial indexing system.

### Frontend
- **Next.js 14**: React framework with App Router.
- **Deck.GL**: WebGL-powered framework for visual exploratory data analysis of large datasets.
- **Mapbox GL JS**: Base map provider.
- **Tailwind CSS**: Utility-first CSS framework for styling.
- **SWR**: React Hooks for data fetching (used for efficient polling).

## 🧠 Core Components

### 1. Mobility Simulator (`/simulator`)
- **Behavior**: Simulates 10,000 entities within a bounding box of Birmingham, AL.
- **Movement Model**: Entities pick random destinations and move towards them with a calibrated speed (approx. driving speed).
- **Output**: Emits JSON payloads `{id, lat, lng, timestamp}` to the `loc-pings` Kafka topic.

### 2. Ingestor Service (`/ingestor`)
- **Role**: Consumes messages from Kafka.
- **Processing**: Converts raw Latitude/Longitude to an H3 Index (64-bit integer representation).
- **Storage**: Increments the count for that H3 index in a Redis Hash (`HINCRBY map_density <h3_index> 1`).
- **Scale**: Designed to run with multiple replicas in a consumer group (currently set to 1 for demo).

### 3. Analytics API (`/api`)
- **Endpoint**: `GET /density`
- **Logic**: Fetches all keys from the Redis hash and returns a JSON map of `{ "h3_index": count }`.
- **Purpose**: Decouples the frontend from the raw data storage.

### 4. Visualization Dashboard (`/frontend`)
- **Tech**: React + Deck.GL (`H3HexagonLayer`).
- **Rendering**: Extrudes hexagons based on density count.
- **Color Scale**: Dynamic interpolation from Yellow (Low) → Orange (Medium) → Red (High).
- **Updates**: Polls the API every 1 second to refresh the heatmap.

## 🚦 Getting Started

### Prerequisites
- **Docker & Docker Compose** (Essential for infrastructure)
- **Go 1.22+** (For running services locally)
- **Node.js 18+** (For frontend)

### Quick Start

1. **Start Infrastructure (Kafka & Redis)**
   ```bash
   docker-compose up -d
   ```
   *Wait for containers to be healthy.*

2. **Start the Ingestor** (Terminal 1)
   ```bash
   go run ingestor/main.go
   ```

3. **Start the API** (Terminal 2)
   ```bash
   go run api/main.go
   ```

4. **Start the Simulator** (Terminal 3)
   ```bash
   go run simulator/main.go
   ```

5. **Start the Frontend** (Terminal 4)
   ```bash
   cd frontend
   npm install
   npm run dev
   ```
   Access the dashboard at [http://localhost:3000/dashboard](http://localhost:3000/dashboard).

## 📊 Verification

1. **Check Logs**: The Ingestor should log "Processed X messages" indicating active data flow.
2. **Check API**: Visit `http://localhost:8080/density` to see raw JSON data.
3. **View Map**: The dashboard should show 3D bars growing in real-time over Birmingham.
