# Go Localization Backend

A Go Fiber application for localization services with deterministic A/B experiment allocation and comprehensive load testing tools.

## Quick Start with Docker

### Start the server
```bash
make up
# or
make docker-up
```

### Stop the server
```bash
make down
# or
make docker-down
```

### View logs
```bash
make docker-logs
```

### Run locally (without Docker)
```bash
make run
```

## API Endpoints

- **GET** `/health` - Health check endpoint
- **POST** `/experiment` - Experiment endpoint (requires JSON body with `userId`)

### Health Check
```bash
curl http://localhost:3000/health
```

### Experiment Endpoint
```bash
curl -X POST http://localhost:3000/experiment \
  -H "Content-Type: application/json" \
  -d '{"userId": "550e8400-e29b-41d4-a716-446655440000"}'
```

**Request body:**
```json
{
  "userId": "550e8400-e29b-41d4-a716-446655440000"
}
```

**Response:**
```json
{
  "experimentId": "exp-001",
  "selectedPayloadName": "localization_dummy_3.json",
  "payload": "{ ... large JSON payload ... }"
}
```

## A/B Testing Design

### How allocation works

Each user is deterministically assigned to one of 6 payload cohorts using **FNV-1a hashing**:

1. All `.json` files in `payloads/` are loaded at startup and sorted alphabetically to ensure consistent ordering across restarts
2. When a request arrives, the `userId` is hashed with FNV-1a (a fast, non-cryptographic hash with good distribution)
3. The hash is taken modulo the number of payloads to select a cohort index
4. The corresponding pre-serialized response is returned immediately

This guarantees:
- **Determinism**: The same userId always maps to the same payload, regardless of when or how many times they request it
- **Even distribution**: FNV-1a produces a uniform hash distribution, resulting in approximately equal cohort sizes (~16.7% each for 6 payloads)
- **No external state**: No database or cache is needed; the assignment is purely computed from the userId

### Payload cohorts

| Cohort | Payload File | Size |
|--------|-------------|------|
| A | localization_dummy_3.json | 1.0 MB |
| B | localization_dummy_4.json | 1.0 MB |
| C | localization_example.json | 1.0 MB |
| D | localization_example_2.json | 938 KB |
| E | nested_large.json | 1.1 MB |
| F | small_payload.json | 262 B |

## Load Testing

### Allocation verification test
```bash
make load-test-allocation
```

This test generates 1000 random UUIDs and sends 5 requests per user to verify:
- Every user consistently receives the same payload (100% consistency)
- Distribution across payloads is approximately even

Results are written to `load_test_results.md`. See the latest results there.

### Performance load tests
```bash
# Normal load test (all fast clients)
make load-test-normal

# Saturation test (slow + fast clients mixed)
make load-test-saturation
```

### Custom load test
```bash
go run cmd/loadtest/main.go \
  -url http://localhost:3000 \
  -fast 20 \
  -slow 10 \
  -requests 100 \
  -slow-speed 1024 \
  -duration 60s
```

## Production Hardening

### The problem: slow-client connection hogging

In production, a significant portion of clients may be on slow network connections (2G/3G mobile, congested WiFi, high-latency regions). When the server sends a ~1MB JSON response, a slow client may take seconds to read the full body. During that entire time, the server goroutine and its associated TCP connection are occupied, waiting for the client's TCP receive window to open up.

With enough slow clients, this leads to **connection hogging**: the server's finite goroutine/connection pool is consumed by slow transfers, and fast clients experience elevated latency or outright connection failures -- even though the server's CPU is essentially idle.

This is the classic "slow loris" variant for response bodies rather than request headers.

### Mitigations implemented

**1. Write timeout (`WriteTimeout: 10s`)**

This is the most critical defense. Once 10 seconds have elapsed since the server began writing the response, the connection is forcibly closed. This caps how long any single slow client can occupy a goroutine, preventing indefinite hogging. The server reclaims the goroutine regardless of whether the client finished reading.

**2. Read timeout (`ReadTimeout: 5s`)**

Limits how long the server waits for the client to send the full request body, defending against slow-loris attacks on the request side.

**3. Idle timeout (`IdleTimeout: 30s`)**

Closes keep-alive connections that have been idle for too long, freeing resources from clients that connected but stopped communicating.

**4. Concurrency limit (`Concurrency: 256 * 1024`)**

Sets an upper bound on simultaneous connections the server will accept, preventing unbounded memory growth under extreme load.

**5. Gzip compression (`compress` middleware with `LevelBestSpeed`)**

Compresses the ~1MB JSON payloads before transmission. With typical JSON compression ratios of 10-20x, a 1MB payload becomes ~50-100KB. This dramatically reduces the time slow clients occupy connections: a client on a 128 KB/s link downloads a compressed response in <1s vs ~8s uncompressed.

`LevelBestSpeed` is chosen intentionally: it provides most of the size reduction with minimal CPU overhead, which matters at high request rates.

**6. Pre-serialized responses**

All 6 experiment responses are JSON-marshaled once at startup and cached as byte slices. The `/experiment` handler performs zero allocations for the response body -- it simply writes the pre-computed bytes. This eliminates per-request serialization overhead and reduces GC pressure under load.

### What these mitigations achieve together

- **Fast clients stay fast**: Even when the server is saturated with slow clients, `WriteTimeout` ensures goroutines are recycled, keeping queue depth low for fast clients
- **Graceful degradation**: Slow clients may have their connections dropped (they'll retry), but the server never enters a state where all resources are consumed by slow transfers
- **Reduced attack surface**: Timeouts on both read and write paths defend against various slowloris-style denial of service patterns
- **Lower bandwidth costs**: Compression reduces data transferred by ~90%, beneficial for both server egress and client data plans

### Further improvements for true production deployment

- **Reverse proxy / CDN**: Place nginx or a CDN in front to handle slow-client buffering (nginx reads the full response from the backend quickly, then trickles it to slow clients on its own connections)
- **HTTP/2 or HTTP/3**: Multiplexed connections reduce head-of-line blocking
- **Rate limiting per IP/user**: Prevent any single client from opening excessive connections
- **Circuit breakers**: Shed load when the server approaches capacity
- **Horizontal scaling**: Run multiple instances behind a load balancer; since allocation is stateless (hash-based), any instance can serve any user

## Project Structure

```
.
├── main.go                      # Server with A/B experiment handler
├── pkg/model/
│   ├── request.go               # Request type (userId)
│   └── response.go              # Response type (experimentId, payloadName, payload)
├── cmd/loadtest/
│   └── main.go                  # Load testing tool (normal, saturation, allocation modes)
├── payloads/                    # JSON payload files for experiment cohorts
├── load_test_results.md         # Generated allocation test results
├── Makefile                     # Build and run commands
├── Dockerfile                   # Docker image definition
├── docker-compose.yml           # Docker Compose configuration
├── go.mod                       # Go module file
└── go.sum                       # Go dependencies checksum
```
