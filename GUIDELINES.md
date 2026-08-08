# GoShort — Project Guidelines

## Core Principles

1. **Learning & System Design Focus (Educational Project)**
   - The primary objective of this project is learning, hands-on practice with system design, and exploring Go implementations.
   - Priority is given to understanding architecture, patterns, and trade-offs rather than delivering a rush-to-production product.

2. **Language Standard for Code & Documentation**
   - All source code comments, package documentation, design documents, and git commits must be written in **English**.

3. **Language Version**
   - Target version: **Go 1.26**.

4. **Frameworks, Tools & Dependencies**
   - **Standard Library First**: Maximize use of the Go standard library (`net/http`, `log/slog`, `crypto/rand`, `context`, `sync`, `testing`).
   - **Dependency Injection & Lifecycle**: Use **`uber.fx`** (`go.uber.org/fx`) for Dependency Injection (DI) and application lifecycle management.
   - **API Specification & Generation**: Define HTTP API endpoints using **OpenAPI 3** specifications, and use **`ogen`** (`github.com/ogen-go/ogen`) for type-safe code generation of server boilerplate, schemas, and request validation.
   - **Custom Logic Preference**: Prefer custom implementations for straightforward in-house components (e.g. Base62 encoding, domain logic) instead of third-party utility packages. Third-party drivers are restricted to databases and queues (MongoDB, Redis, Kafka, Postgres).
   - **Hybrid Infrastructure Approach**: External infrastructure services (MongoDB, Redis, Kafka, Postgres) run in Docker containers via `docker-compose`, while the application (`goshort`) runs locally on the host machine for rapid development and debugging.

5. **Architectural & Design Guidelines**
   - **Clean Architecture & Decoupling**: Domain logic must remain isolated from database or messaging infrastructures. Use constructor-based Dependency Injection wired via `uber.fx`.
   - **System Resilience & Degradation**:
     - System priority: `Redirect > URL Info Reading > URL Creation > Statistics Processing`.
     - Redirect path must **never** synchronously wait for statistics processing or slow external systems.
     - Enforce timeouts on all external calls (MongoDB, Redis, Kafka) and handle partial failures gracefully.
   - **Go Idioms & Concurrency**:
     - Pass `context.Context` everywhere with proper cancellation handling.
     - Prevent goroutine leaks using bounded worker pools/channels.
     - Implement Graceful Shutdown (via `uber.fx` lifecycle hooks) and HTTP panic recovery.
   - **Domain Errors & API Standard**:
     - Define distinct domain errors mapped to standard HTTP statuses.
     - Use a uniform JSON error payload format (`{"error": {"code": "...", "message": "...", "request_id": "..."}}`).
   - **Structured Logging**:
     - Standardized structured logs via `log/slog` (with fields like `request_id`, `service`, `operation`, `duration`, `error`).

6. **Quality Assurance & Verification**
   - **Unit Tests**: Write fast unit tests for domain and business logic without opening network sockets or using database/cache drivers (`go test -race ./...` or `make test`).
   - **Integration Tests**: Any tests that open network sockets or interact with external database/cache drivers (including `go-redis`, `miniredis`, `mongo-driver`, `kafka`, etc.) MUST be classified as Integration Tests, placed in files with `//go:build integration` build tags, and named with the `*Integration` suffix or placed under integration build tags. Integration tests MUST NOT run together with standard unit tests; they require explicit `-tags=integration`.
   - **Test Execution**:
     - `make test` / `make test-unit`: Executes fast unit tests without compiling or running socket/driver integration test files.
     - `make test-integration`: Executes integration tests matching `-run Integration` or integration build tags (`go test -race -tags=integration ./...`).
     - `make test-all`: Executes all unit and integration tests (`go test -race -tags=integration ./...`).
   - Verify code with `go test -race` and `go vet`.

7. **Incremental & Controlled Iterations**
   - Development proceeds in small, well-defined, and controllable steps aligned with the project roadmap:
     - **Phase 1**: MVP (Core API, Base62, MongoDB, Redirect, Basic Tests & Docker)
     - **Phase 2**: Multi-level Caching (Local LRU, Redis, Negative Caching, Singleflight)
     - **Phase 3**: Statistics Pipeline (Kafka Producer/Worker, Aggregation, PostgreSQL)
     - **Phase 4**: Reliability & Fault Tolerance (Circuit Breakers, Outage Modes)
     - **Phase 5**: Observability (Structured Logs, Prometheus, Tracing)
     - **Phase 6**: Performance Tuning & Load Testing
