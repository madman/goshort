package resilience

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// ErrCircuitOpen is returned when an operation is rejected because the circuit breaker is open.
var ErrCircuitOpen = errors.New("circuit breaker is open")

// State represents the state of the circuit breaker.
type State int

const (
	StateClosed State = iota
	StateHalfOpen
	StateOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "CLOSED"
	case StateHalfOpen:
		return "HALF-OPEN"
	case StateOpen:
		return "OPEN"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", s)
	}
}

// Config defines settings for the CircuitBreaker.
type Config struct {
	Name         string
	MaxFailures  uint32
	ResetTimeout time.Duration
	Logger       *slog.Logger
}

// CircuitBreaker manages execution resilience with fail-fast state machine logic.
type CircuitBreaker struct {
	mu           sync.Mutex
	name         string
	maxFailures  uint32
	resetTimeout time.Duration
	logger       *slog.Logger

	state           State
	failures        uint32
	lastStateChange time.Time
}

// NewCircuitBreaker creates a new CircuitBreaker instance.
func NewCircuitBreaker(cfg Config) *CircuitBreaker {
	if cfg.MaxFailures == 0 {
		cfg.MaxFailures = 3
	}
	if cfg.ResetTimeout == 0 {
		cfg.ResetTimeout = 5 * time.Second
	}
	if cfg.Name == "" {
		cfg.Name = "default"
	}
	return &CircuitBreaker{
		name:            cfg.Name,
		maxFailures:     cfg.MaxFailures,
		resetTimeout:    cfg.ResetTimeout,
		logger:          cfg.Logger,
		state:           StateClosed,
		failures:        0,
		lastStateChange: time.Now(),
	}
}

// State returns the current state of the circuit breaker.
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == StateOpen && time.Since(cb.lastStateChange) >= cb.resetTimeout {
		cb.changeState(StateHalfOpen)
	}
	return cb.state
}

// Execute executes the given function fn protected by the circuit breaker.
func (cb *CircuitBreaker) Execute(ctx context.Context, fn func(ctx context.Context) error) error {
	cb.mu.Lock()
	currentState := cb.state
	if currentState == StateOpen {
		if time.Since(cb.lastStateChange) >= cb.resetTimeout {
			cb.changeState(StateHalfOpen)
			currentState = StateHalfOpen
		} else {
			cb.mu.Unlock()
			return ErrCircuitOpen
		}
	}
	cb.mu.Unlock()

	err := fn(ctx)

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.onFailure()
		return err
	}

	cb.onSuccess()
	return nil
}

func (cb *CircuitBreaker) onSuccess() {
	if cb.state == StateHalfOpen {
		cb.changeState(StateClosed)
	}
	cb.failures = 0
}

func (cb *CircuitBreaker) onFailure() {
	cb.failures++
	if cb.state == StateHalfOpen || cb.failures >= cb.maxFailures {
		cb.changeState(StateOpen)
	}
}

func (cb *CircuitBreaker) changeState(newState State) {
	if cb.state == newState {
		return
	}
	oldState := cb.state
	cb.state = newState
	cb.lastStateChange = time.Now()

	if newState == StateClosed {
		cb.failures = 0
	}

	if cb.logger != nil {
		cb.logger.Warn("circuit breaker state changed",
			slog.String("name", cb.name),
			slog.String("from", oldState.String()),
			slog.String("to", newState.String()),
			slog.Uint64("consecutive_failures", uint64(cb.failures)),
		)
	}
}
