// Package health tracks whether the application can do its job: its dependencies
// (database, redis, ...) answer, its workers (pubsub subscribers, queue worker, ...)
// are running, and it is not shutting down.
package health

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	StatusOK   = "ok"
	StatusFail = "fail"
)

// CheckFunc reports whether a dependency is reachable. It must respect ctx.
type CheckFunc func(ctx context.Context) error

// Result is the outcome of one check or the state of one component.
type Result struct {
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
}

// Report is the response of a health endpoint.
type Report struct {
	Status string            `json:"status"`
	Checks map[string]Result `json:"checks,omitempty"`
}

// Healthy reports whether every check and component passed.
func (r Report) Healthy() bool {
	return r.Status == StatusOK
}

type namedCheck struct {
	name string
	fn   CheckFunc
}

// Registry holds the dependency checks and the state of the long-running components.
type Registry struct {
	timeout time.Duration

	mu         sync.RWMutex
	checks     []namedCheck
	components map[string]Result

	shuttingDown atomic.Bool
}

// New returns a Registry whose checks each get at most timeout to answer.
func New(timeout time.Duration) *Registry {
	return &Registry{
		timeout:    timeout,
		components: map[string]Result{},
	}
}

// AddCheck registers a dependency check that runs on every Readiness call.
func (r *Registry) AddCheck(name string, fn CheckFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks = append(r.checks, namedCheck{name: name, fn: fn})
}

// SetRunning marks a long-running component (e.g. "pubsub:<subscription>") as running.
func (r *Registry) SetRunning(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.components[name] = Result{Status: StatusOK}
}

// SetStopped marks a component as no longer running. err is the reason, if any.
func (r *Registry) SetStopped(name string, err error) {
	res := Result{Status: StatusFail, Error: "stopped"}
	if err != nil {
		res.Error = err.Error()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.components[name] = res
}

// SetShuttingDown makes Readiness fail from now on, so no new work is routed here.
func (r *Registry) SetShuttingDown() {
	r.shuttingDown.Store(true)
}

// Liveness reports whether every registered component is still running. It does not
// call any dependency: a database outage must not make Kubernetes restart every pod.
func (r *Registry) Liveness() Report {
	report := Report{Status: StatusOK, Checks: map[string]Result{}}

	r.mu.RLock()
	defer r.mu.RUnlock()
	for name, res := range r.components {
		report.Checks[name] = res
		if res.Status != StatusOK {
			report.Status = StatusFail
		}
	}

	return report
}

// Readiness reports the components (as Liveness does) plus every dependency check,
// run concurrently. It fails while the application is shutting down.
func (r *Registry) Readiness(ctx context.Context) Report {
	report := r.Liveness()

	if r.shuttingDown.Load() {
		report.Status = StatusFail
		report.Checks["shutdown"] = Result{Status: StatusFail, Error: "shutting down"}
	}

	r.mu.RLock()
	checks := make([]namedCheck, len(r.checks))
	copy(checks, r.checks)
	r.mu.RUnlock()

	results := make([]Result, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = r.run(ctx, c.fn)
		}()
	}
	wg.Wait()

	for i, c := range checks {
		report.Checks[c.name] = results[i]
		if results[i].Status != StatusOK {
			report.Status = StatusFail
		}
	}

	return report
}

func (r *Registry) run(ctx context.Context, fn CheckFunc) Result {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	start := time.Now()
	err := fn(ctx)
	res := Result{Status: StatusOK, LatencyMs: time.Since(start).Milliseconds()}
	if err != nil {
		res.Status = StatusFail
		res.Error = err.Error()
	}
	return res
}
