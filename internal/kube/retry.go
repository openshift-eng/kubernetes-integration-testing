package kube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
)

// StartupBackoff bounds a single API operation (~40s), long enough to ride
// out the API server, etcd and DNS settling while the cluster comes up.
var StartupBackoff = wait.Backoff{
	Duration: 500 * time.Millisecond,
	Factor:   1.6,
	Jitter:   0.2,
	Cap:      5 * time.Second,
	Steps:    11,
}

// Retry runs an idempotent API operation until it succeeds or the backoff is
// exhausted.
func Retry(ctx context.Context, log *slog.Logger, backoff wait.Backoff, op string, fn func(context.Context) error) error {
	var lastErr error

	err := wait.ExponentialBackoffWithContext(ctx, backoff, func(ctx context.Context) (bool, error) {
		if err := fn(ctx); err != nil {
			lastErr = err
			log.Warn("API call failed, retrying", "op", op, "error", err)
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		return errors.Join(lastErr, err)
	}
	return nil
}

// RetryValue is Retry for operations that return a value.
func RetryValue[T any](ctx context.Context, log *slog.Logger, backoff wait.Backoff, op string, fn func(context.Context) (T, error)) (T, error) {
	var out T
	err := Retry(ctx, log, backoff, op, func(ctx context.Context) error {
		var err error
		out, err = fn(ctx)
		return err
	})
	return out, err
}

// CreateIfAbsent creates obj unless it already exists, retrying transient API
// failures. It reports whether it created the object, so callers decide what
// to do when it was already there.
func CreateIfAbsent(ctx context.Context, c client.Client, log *slog.Logger, backoff wait.Backoff, obj client.Object) (bool, error) {
	created := false

	err := Retry(ctx, log, backoff, "create "+describe(c.Scheme(), obj), func(ctx context.Context) error {
		switch err := c.Create(ctx, obj); {
		case err == nil:
			created = true
		case apierrors.IsAlreadyExists(err):
			created = false
		default:
			return err
		}
		return nil
	})
	return created, err
}

// describe names an object for logs. Objects built in code carry no TypeMeta,
// so the kind comes from the scheme.
func describe(scheme *runtime.Scheme, obj client.Object) string {
	kind := obj.GetObjectKind().GroupVersionKind().Kind
	if kind == "" {
		if gvk, err := apiutil.GVKForObject(obj, scheme); err == nil {
			kind = gvk.Kind
		} else {
			kind = fmt.Sprintf("%T", obj)
		}
	}
	return kind + " " + obj.GetName()
}
