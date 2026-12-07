package health

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestReadiness_AllOK(t *testing.T) {
	h := New(time.Second)
	h.AddCheck("db", func(context.Context) error { return nil })
	h.SetRunning("pubsub:orders")

	r := h.Readiness(context.Background())
	if !r.Healthy() {
		t.Fatalf("expected healthy, got %+v", r)
	}
	if r.Checks["db"].Status != StatusOK || r.Checks["pubsub:orders"].Status != StatusOK {
		t.Fatalf("unexpected checks: %+v", r.Checks)
	}
}

func TestReadiness_FailingDependency(t *testing.T) {
	h := New(time.Second)
	h.AddCheck("db", func(context.Context) error { return nil })
	h.AddCheck("redis", func(context.Context) error { return errors.New("connection refused") })

	r := h.Readiness(context.Background())
	if r.Healthy() {
		t.Fatal("expected unhealthy when a dependency fails")
	}
	if got := r.Checks["redis"]; got.Status != StatusFail || got.Error != "connection refused" {
		t.Fatalf("unexpected redis result: %+v", got)
	}
	if r.Checks["db"].Status != StatusOK {
		t.Fatalf("db should still be ok: %+v", r.Checks["db"])
	}
}

func TestReadiness_HangingDependencyTimesOut(t *testing.T) {
	h := New(50 * time.Millisecond)
	h.AddCheck("mongodb", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})

	start := time.Now()
	r := h.Readiness(context.Background())
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("readiness took %v, the check timeout was not applied", elapsed)
	}
	if r.Healthy() {
		t.Fatal("expected unhealthy when a dependency times out")
	}
}

func TestReadiness_FailsWhileShuttingDown(t *testing.T) {
	h := New(time.Second)
	h.SetRunning("queue-worker")
	h.SetShuttingDown()

	if r := h.Readiness(context.Background()); r.Healthy() {
		t.Fatalf("expected unhealthy while shutting down, got %+v", r)
	}
	if r := h.Liveness(); !r.Healthy() {
		t.Fatalf("liveness must not fail just because of shutdown, got %+v", r)
	}
}

func TestLiveness_StoppedComponent(t *testing.T) {
	h := New(time.Second)
	h.AddCheck("db", func(context.Context) error { return errors.New("down") })
	h.SetRunning("pubsub:orders")

	if r := h.Liveness(); !r.Healthy() {
		t.Fatalf("liveness must ignore dependencies, got %+v", r)
	}

	h.SetStopped("pubsub:orders", errors.New("subscription not found"))
	r := h.Liveness()
	if r.Healthy() {
		t.Fatal("expected unhealthy after a component stopped")
	}
	if got := r.Checks["pubsub:orders"].Error; got != "subscription not found" {
		t.Fatalf("unexpected error: %q", got)
	}
}
