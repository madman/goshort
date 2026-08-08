# Project Rules & Guidelines — GoShort

## 1. Educational & Learning-First Mindset
- This is a learning-focused project to practice system design concepts and hands-on Go implementations.
- Prioritize deep understanding, technical exploration, and clean architecture over fast delivery or production-readiness.

## 2. Documentation and Code Language
- All code comments, docstrings, technical documentation, architectural decision records (ADRs), and commit messages MUST be written in **English**.

## 3. Go Version
- Target **Go 1.26** for code implementation, using modern standard idioms and features.

## 4. Frameworks, Tools & External Dependencies
- **Standard Library First**: Maximize the use of the Go Standard Library (`net/http`, `log/slog`, `crypto/rand`, `context`, `sync`, `testing`, etc.) for core logic.
- **Dependency Injection & Lifecycle**: Use **`uber.fx`** (`go.uber.org/fx`) for dependency injection (DI) and application lifecycle management.
- **API Spec & Code Generation**: Use **OpenAPI 3** for defining HTTP endpoints and **`ogen`** (`github.com/ogen-go/ogen`) for generating Go HTTP server handlers, models, and request validation.
- **Allowed Infrastructure Drivers**: External drivers are restricted to essential infrastructure client drivers (e.g., MongoDB, Redis, Kafka, Postgres). Custom solutions are preferred for straightforward in-house logic (e.g., Base62 encoding).
- **Hybrid Infrastructure Approach**: External infrastructure services (MongoDB, Redis, Kafka, Postgres) are executed via Docker (`docker-compose`), while the application (`goshort`) is run locally on the host machine for development, debugging, and fast iteration.

## 5. Architectural & Implementation Principles
- **Decoupled Architecture**: Keep domain logic independent of infrastructure drivers (MongoDB, Redis, Postgres, Kafka). Use interface abstractions and dependency injection via constructors and `uber.fx` modules.
- **Resilience & System Priorities**: 
  - Priority hierarchy: `Redirect > URL Info Reading > URL Creation > Statistics Processing`.
  - The redirect request path MUST NEVER be blocked by synchronous statistics writes or external service slowness.
  - Implement explicit timeouts, bounded queues, and circuit breakers. Never wait indefinitely for external dependencies.
- **Go Concurrency & Context**:
  - Always pass `context.Context` through call chains with cancellation propagation.
  - Ensure zero goroutine leaks, use bounded worker pools, and implement proper panic recovery at the HTTP handler boundary.
  - Support **Graceful Shutdown** via `uber.fx` lifecycle hooks.
- **Domain Errors & API Consistency**:
  - Define structured domain errors and map them to HTTP status codes with a consistent JSON error format (`{"error": {"code": "...", "message": "...", "request_id": "..."}}`).
- **Clean Constructors & Parameter Structs (`fx.In`)**:
  - Avoid functions, constructors, and lifecycle functions with 5 or more parameters. When a function or constructor requires 5 or more parameters or dependencies, encapsulate them into a parameter struct using `uber.fx`'s `fx.In` (e.g. `type ServiceParams struct { fx.In ... }`).
- **Structured Logging**:
  - Use `log/slog` for structured logging with fields like `timestamp`, `level`, `service`, `request_id`, `operation`, `duration`, and `error`. Avoid logging sensitive parameters or excessive PII.

## 6. Testing & Quality Standards
- Write unit tests for domain logic, Base62 encoding, collisions, and validation without opening network sockets or database/cache driver connections.
- Any tests opening sockets or using driver clients (MongoDB, Redis, Kafka, Postgres, miniredis) MUST be classified as Integration Tests, protected by `//go:build integration` tags, and run only when `-tags=integration` is specified.
- Run tests with race detection (`go test -race`) and use `go vet`.

## 7. Small & Controlled Incremental Steps
- Work in small, isolated, controlled iterations matching the phased roadmap (MVP -> Caching -> Statistics -> Reliability -> Observability -> Performance).
- Each step should be verified and thoroughly tested before proceeding to the next.
