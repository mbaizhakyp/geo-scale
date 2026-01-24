# High-Throughput Geospatial Analytics Pipeline

A robust, scalable real-time geospatial data processing pipeline written in Go. This project simulates 10,000 active shoppers/vehicles in Birmingham, AL, ingests their movement data via Kafka, processes it into H3 hexagonal grids, and exposes real-time density metrics via a REST API.

## Project Architecture

```mermaid
graph TD
    Sim[Mobility Simulator] -->|JSON Pings| Kafka{Kafka Topic: loc-pings}
    Kafka -->|Consumer Group| Ingest[Ingestor Service]
    Ingest -->|Spatial Indexing| H3/Go[Uber H3 Lib]
    H3/Go -->|HINCRBY| Redis[(Redis)]
    API[Analytics API] -->|GET /density| Redis
```

## Why These Technologies?

### 1. Uber H3 (Hexagonal Hierarchical Spatial Index)
We use H3 Resolution 9 for spatial indexing because:
- **Uniformity**: Hexagons have uniform processing steps to neighbors (unlike squares which have edge vs corner neighbors).
- **Bucketing**: It allows us to "bucket" raw GPS coordinates into discrete cells effectively.
- **Efficiency**: Integers are faster to process and store than raw lat/lng floats for density calculations.

### 2. Apache Kafka
Kafka is chosen for the transport layer to decouple the high-throughput ingestion from processing:
- **Buffering**: Handles backpressure if the processor slows down.
- **Scale**: Partitions allow us to horizontally scale the consumers (though in this demo we use a single topic partition for simplicity).

### 3. Redis
Redis is used for state storage:
- **Speed**: In-memory operations are critical for updating counters 10,000+ times per second.
- **Atomicity**: `HINCRBY` ensures thread-safe updates without complex locking in the application code.

## Getting Started

### Prerequisites
- Docker & Docker Compose
- Go 1.22+

### Quick Start

1. **Start Infrastructure**:
   ```bash
   docker-compose up -d
   ```
   Wait for Kafka and Redis to be healthy.

2. **Start the Ingestor**:
   Run this in a separate terminal. It will wait for messages.
   ```bash
   go run ingestor/main.go
   ```

3. **Start the API**:
   Run this in a separate terminal.
   ```bash
   go run api/main.go
   ```

4. **Start the Simulator**:
   This will begin emitting 10,000 pings/second.
   ```bash
   go run simulator/main.go
   ```

### Verification
- **Logs**: Watch the Ingestor terminal. You should see "Heartbeat" logs indicating ~10,000 pings/sec processed.
- **API**: Query the density map:
  ```bash
  curl http://localhost:8080/density
  ```

## Engineering Patterns
- **Worker Pool**: The Ingestor uses a worker pool pattern to handle message processing concurrently.
- **Domain-Driven**: Code is separated into `simulator`, `ingestor`, and `api` directories.
