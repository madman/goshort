# GoShort — Resilient URL Shortener Service

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat&logo=go)](https://go.dev/)
[![OpenAPI](https://img.shields.io/badge/OpenAPI-3.0-6BA539?style=flat&logo=openapi-initiative)](https://openapis.org/)
[![Uber Fx](https://img.shields.io/badge/DI-uber.fx-000000?style=flat)](https://github.com/uber-go/fx)

**GoShort** is a high-performance, fault-tolerant URL shortener service built with Go 1.26. Designed with an educational and system-design-first mindset, GoShort demonstrates production-grade Go idioms, strict domain decoupling, contract-first API development, and resilience patterns.

---

## Key Features

- **Contract-First OpenAPI Development**: Built with [OpenAPI 3](file:///Users/yuriyprokopets/projects/goshort/api/openapi.yaml) and type-safe server handlers generated via [`ogen`](https://github.com/ogen-go/ogen).
- **Dependency Injection & Lifecycle Management**: Modular architecture powered by [`uber.fx`](https://github.com/uber-go/fx) for clean component wiring and graceful shutdown.
- **Base62 Short Code Engine**: Cryptographically secure, non-predictable 8-character Base62 code generator with collision prevention and scheme validation.
- **Resilience & Fault Tolerance**: Custom stateful Circuit Breaker for storage interactions preventing cascading failures and blocking calls.
- **Health Probes & Graceful Degradation**: 
  - `/livez` probe for Kubernetes process liveness check.
  - `/readyz` probe reporting system readiness (`UP`, `DEGRADED`, `DOWN`).
- **Structured JSON Logging**: Context-aware structured logging via `log/slog` with request ID tracing.
- **Hybrid Infrastructure Deployment**: Local Go development workflow paired with Dockerized background infrastructure (MongoDB wired for low memory footprint).

---

## Architecture Overview

```
                          ┌───────────────────────────┐
                          │   HTTP Client / Gateway   │
                          └─────────────┬─────────────┘
                                        │
                                        ▼
                          ┌───────────────────────────┐
                          │      net/http Server      │
                          │   (Panic Middleware &     │
                          │   ogen Generated Router)  │
                          └─────────────┬─────────────┘
                                        │
                                        ▼
                          ┌───────────────────────────┐
                          │  URL Service Handler      │
                          └──────┬─────────────┬──────┘
                                 │             │
                    ┌────────────┘             └────────────┐
                    ▼                                       ▼
     ┌──────────────────────────┐            ┌──────────────────────────┐
     │  Shortcode Generator     │            │    MongoDB Storage       │
     │  (Base62 / Crypto-Rand)  │            │    (Circuit Breaker)     │
     └──────────────────────────┘            └──────────────────────────┘
```

### Technical Design Choices

1. **Standard Library First**: Core primitives leverage Go stdlib (`net/http`, `log/slog`, `crypto/rand`, `context`, `sync`, `testing`).
2. **Decoupled Domain Logic**: Storage drivers (`MongoDB`) implement explicit domain interfaces (`url.Repository`). Domain models remain standard Go structures independent of external driver schemas.
3. **Resilience Priority**: Redirect request paths and short URL lookup MUST NEVER be blocked by statistics processing or external dependency slowness.

---

## Getting Started

### Prerequisites

- **Go**: Version 1.26 or higher
- **Docker & Docker Compose**: For launching background services
- **Make**: For command execution

### Installation & Setup

1. **Clone the repository**:
   ```bash
   git clone https://github.com/madman/goshort.git
   cd goshort
   ```

2. **Start Infrastructure Services**:
   Start MongoDB using Docker Compose:
   ```bash
   make docker-up
   ```

3. **Run the Application**:
   ```bash
   go run ./cmd/goshort
   ```
   The HTTP server will start listening on `http://localhost:8080`.

---

## Usage Examples

### 1. Create a Short URL

```bash
curl -X POST http://localhost:8080/api/v1/urls \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://github.com/uber-go/fx",
    "expires_at": "2026-12-31T23:59:59Z"
  }'
```

**Response (`201 Created`):**
```json
{
  "code": "aZ4m81Qx",
  "short_url": "http://localhost:8080/aZ4m81Qx",
  "target_url": "https://github.com/uber-go/fx",
  "created_at": "2026-08-07T12:00:00Z",
  "expires_at": "2026-12-31T23:59:59Z"
}
```

### 2. Redirect to Target URL

```bash
curl -i http://localhost:8080/aZ4m81Qx
```

**Response (`302 Found`):**
```http
HTTP/1.1 302 Found
Location: https://github.com/uber-go/fx
Cache-Control: no-store
```

### 3. Health Checks

- **Liveness Probe**:
  ```bash
  curl http://localhost:8080/livez
  ```
  `{"status":"UP"}`

- **Readiness Probe**:
  ```bash
  curl http://localhost:8080/readyz
  ```
  `{"status":"UP","components":{"mongodb":{"status":"UP","details":"MongoDB database connection is healthy"}}}`

---

## Configuration

GoShort is configured via environment variables with sensible defaults for local development:

| Environment Variable | Default Value | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | Port for the HTTP server |
| `BASE_URL` | `http://localhost:8080` | Public base URL prefix for generated short codes |
| `MONGO_URI` | `mongodb://root:example_password@localhost:27017` | MongoDB connection URI |
| `MONGO_DATABASE` | `goshort` | MongoDB database name |
| `MONGO_CONNECT_TIMEOUT` | `5s` | Connection timeout for MongoDB client initialization |
| `MONGO_SERVER_SELECTION_TIMEOUT` | `1s` | Server selection timeout for MongoDB driver operations |
| `MONGO_MAX_POOL_SIZE` | `100` | Maximum connection pool size for MongoDB |
| `MONGO_MIN_POOL_SIZE` | `5` | Minimum connection pool size for MongoDB |
| `MONGO_CB_MAX_FAILURES` | `3` | Consecutive failures before Circuit Breaker opens |
| `MONGO_CB_RESET_TIMEOUT` | `5s` | Circuit Breaker open-to-half-open reset timeout |

---

## Project Structure

```
goshort/
├── api/
│   └── openapi.yaml           # OpenAPI 3 specification
├── cmd/
│   └── goshort/
│       └── main.go            # Application entrypoint & FX wiring
├── internal/
│   ├── config/                # Environment-based configuration
│   ├── domain/                # Core domain models & errors
│   ├── httpapi/               # Ogen HTTP server implementation & middlewares
│   │   └── gen/               # Generated HTTP handlers and models
│   ├── resilience/            # Circuit Breaker implementation
│   ├── service/
│   │   └── url/               # Business logic & repository contracts
│   ├── shortcode/             # Base62 random short code generator
│   └── storage/
│       └── mongodb/           # MongoDB repository implementation
├── docker-compose.yml         # Local development infrastructure setup
├── Makefile                   # Developer task automation
└── README.md                  # Project documentation
```

---

## Development & Makefile Commands

A comprehensive `Makefile` is provided to streamline development, testing, and code generation:

```bash
make help               # Display Makefile targets

make test               # Run fast unit tests with race detector
make test-integration   # Run integration tests against live MongoDB
make test-all           # Run both unit and integration tests

make gen-api            # Re-generate HTTP server handlers & models from openapi.yaml
make vet                # Run static code analysis (go vet)
make fmt                # Format code files (go fmt)
make tidy               # Clean and sync go.mod / go.sum

make docker-up          # Start MongoDB container in background
make docker-down        # Stop MongoDB container
```

---

## License

This project is open-source and intended for educational and educational architecture demonstration purposes.
