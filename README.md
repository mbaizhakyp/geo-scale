# GeoScale

Explore how simulated shopper traffic moves through Birmingham, Alabama. GeoScale turns a stream of coordinates into a map of recent activity, from the citywide pattern down to a single hexagon.

**[Run locally](#run-locally) · [Follow a ping](#follow-a-ping) · [Inspect the API](#inspect-the-api)**

![GeoScale dashboard showing simulated activity across Birmingham in the tilted map view](docs/birmingham.png)

## Explore the map

Imagine planning store staffing around a rush near Brookwood. Is activity concentrated in a few parking areas or spread across the surrounding streets?

- **For retail analysts** — zoom toward a retail hub, keep **View: 3D** selected, and hover over adjacent cells. The color scale reaches red at 50 pings. Use the tooltip to compare cells above that limit.
- **For engineers** — compare the map with the API response, then stop the simulator. After queued messages drain, watch the counters return to zero as the time window moves forward.

![Close-up of elevated H3 cells around the UAB campus](docs/uab.png)

Both screenshots use the dashboard with a fixed sample of four simulator ticks (40,000 pings across 2,711 cells). All movement is synthetic. The simulator models weighted retail destinations, residential zones, simplified roads and parking grids.

### What the numbers mean

| Dashboard label | Calculation |
| --- | --- |
| Total Shoppers | Sum of all pings in the current second and the previous three seconds |
| Max Density | Largest ping count in any one cell |
| Active Cells | Number of H3 cells in the response |

**A shopper can appear more than once.** If one shopper stays in the same cell for four ticks, they can add four to its count. The simulator targets one ping per second from each of 10,000 shoppers. That is the configured input rate, and actual throughput depends on the machine and queue backlog.

## Follow a ping

```mermaid
flowchart TD
    S[Go simulator] -->|JSON coordinates| K[Kafka · loc-pings-v2]
    K --> W[Go ingestor · 50 workers]
    W -->|H3 resolution 9| R[(Redis · one hash per second)]
    A[Go API] -->|Read four buckets| R
    R -->|Counts by cell| A
    D[Next.js dashboard] -->|GET /density every second| A
    A -->|Merged counts| D
    D --> M[deck.gl hexagons over Mapbox]
```

1. The [simulator](simulator/main.go) advances each shopper once per tick and sends a batch to Kafka.
2. The [ingestor](ingestor/main.go) converts latitude and longitude to an H3 cell. It increments that field in `density:<unix-second>` and sets a ten-second expiry on the hash.
3. The [API](api/main.go) pipelines four Redis reads and sums matching cells. The ten-second expiry controls cleanup. Only four buckets contribute to the display.
4. The [dashboard](frontend/src/app/dashboard/page.tsx) polls once a second. The [map layer](frontend/src/components/Map.tsx) uses count for color and, in 3D, height.

### Why a peak disappears

For a single cell, suppose five successive seconds contain 8, 3, 0, 2 and 1 pings. The first four sum to **13**. A second later, the oldest 8 drop out and the newest 1 enters, leaving **6**.

```mermaid
sequenceDiagram
    participant UI as Dashboard
    participant API as Go API
    participant DB as Redis
    UI->>API: GET /density at t
    API->>DB: Read t-3 through t
    DB-->>API: 8, 3, 0, 2
    API-->>UI: Cell count 13
    UI->>API: GET /density at t+1
    API->>DB: Read t-2 through t+1
    DB-->>API: 3, 0, 2, 1
    API-->>UI: Cell count 6
```

Buckets use **processing time**. A delayed ping contributes when a worker handles it. The consumer uses `FetchMessage` without explicitly committing offsets, so restarting it can replay earlier messages. Treat the map as a streaming demo, especially after a restart.

## Run locally

Install Docker with Compose, Go 1.25.1 or later with a C compiler for H3, and Node.js 22 with npm. Use a WebGL-capable browser and a public Mapbox token. Keep this demo on a trusted development machine. The services have no application authentication.

### 1. Start the infrastructure

From the repository root, start ZooKeeper, Kafka and Redis. Wait for Kafka to finish starting before creating the topic.

```sh
docker compose up -d
docker compose ps
docker compose exec kafka kafka-topics --bootstrap-server 127.0.0.1:9092 \
  --create --if-not-exists --topic loc-pings-v2 --partitions 1 --replication-factor 1
go mod download
```

### 2. Start the Go processes

Use three terminals at the repository root. Leave each process running.

| Terminal | Command | What to look for |
| --- | --- | --- |
| 1 | `go run ./ingestor` | Waiting for messages, then a heartbeat every ten seconds |
| 2 | `go run ./api` | HTTP server listening on port 8080 |
| 3 | `go run ./simulator` | Batch log every five ticks |

### 3. Open the dashboard

Create `frontend/.env.local` with the following line, replacing the placeholder with your public token. The browser receives this value. Keep secret tokens out of this file.

```dotenv
NEXT_PUBLIC_MAPBOX_ACCESS_TOKEN=your_public_mapbox_token
```

Start Next.js in a fourth terminal.

```sh
cd frontend
npm ci
npm run dev
```

Open **[localhost:3000/dashboard](http://localhost:3000/dashboard)**. The root page still shows the Next.js starter.

The **View: 3D** button toggles an overhead view. If the overlay disappears in 2D, switch back to 3D and compare the counters with the API.

## Inspect the API

```sh
curl -fsS http://localhost:8080/density
```

A local run returned these entries among others.

```json
{
  "8944e820187ffff": 1,
  "8944e820583ffff": 1,
  "8944e8209c7ffff": 1
}
```

Each key is an H3 cell identifier and each value counts pings. The API omits individual IDs and coordinates.

| Symptom | First check |
| --- | --- |
| Empty object `{}` | Check the simulator and ingestor logs. Verify that Kafka has the `loc-pings-v2` topic. |
| API connection fails | Run `docker compose exec redis redis-cli ping` and look for `PONG`. Restart the API if it exited before Redis was ready. |
| Counters update but streets are missing | Check the Mapbox token, restart Next.js after editing the environment file and confirm that WebGL works. |

Stop the four foreground processes with Ctrl+C, then run `docker compose down` at the repository root.
