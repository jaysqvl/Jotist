// Package execution carries an exact run identity across queue and processor
// boundaries without coupling either implementation to the other.
package execution

import (
	"context"
	"errors"
	"time"
)

// ErrServerStopping is the cancellation cause of runs that were still active
// when the server stopped. Nobody cancelled them, so they must stay resumable.
var ErrServerStopping = errors.New("the server is stopping")

// ServerStopping reports whether ctx ended because the server is stopping,
// rather than because someone cancelled the run or its deadline passed.
func ServerStopping(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), ErrServerStopping)
}

type Binding struct {
	JobID         string
	QueueItemID   string
	ExecutionID   string
	Deadline      time.Time
	BindExecution func(context.Context, string) error
}

type bindingKey struct{}

func WithBinding(ctx context.Context, binding Binding) context.Context {
	return context.WithValue(ctx, bindingKey{}, binding)
}

// A multi-track child must never inherit the parent's queue-item binding.
func ForJob(ctx context.Context, jobID string) (Binding, bool) {
	binding, ok := ctx.Value(bindingKey{}).(Binding)
	return binding, ok && binding.JobID == jobID
}

func RegisterExecution(ctx context.Context, jobID, executionID string) error {
	// A stopping server still registers the run it cuts off. Without that the
	// queue could not tell that the run is saved and can be resumed.
	if err := ctx.Err(); err != nil && !ServerStopping(ctx) {
		return err
	}
	if binding, ok := ForJob(ctx, jobID); ok && binding.BindExecution != nil {
		return binding.BindExecution(ctx, executionID)
	}
	return nil
}
