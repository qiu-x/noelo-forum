// Package assert checks programmer assumptions, not user input or availability.
package assert

import (
	"context"
	"errors"
	"log/slog"
)

var ErrInvariant = errors.New("application invariant violated")

type failureKey struct{}

// Simulation scopes fail-fast behavior to one run, including all its child contexts.
func Simulation(ctx context.Context, fail func(string)) context.Context {
	return context.WithValue(ctx, failureKey{}, fail)
}

// Check returns false so callers can stop unsafe work without crashing the service.
func Check(ctx context.Context, ok bool, invariant string) bool {
	if ok {
		return true
	}
	if fail, simulation := ctx.Value(failureKey{}).(func(string)); simulation {
		fail(invariant)
	} else {
		slog.WarnContext(ctx, "assertion failed", slog.String("invariant", invariant))
	}
	return false
}
