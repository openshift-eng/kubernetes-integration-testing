package kube

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/util/wait"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func fastBackoff(steps int) wait.Backoff {
	return wait.Backoff{Duration: time.Millisecond, Factor: 1, Steps: steps}
}

func TestRetrySucceedsOnFirstAttempt(t *testing.T) {
	attempts := 0
	err := Retry(context.Background(), testLogger(), fastBackoff(5), "op", func(context.Context) error {
		attempts++
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 1, attempts)
}

func TestRetryRecoversFromTransientFailures(t *testing.T) {
	attempts := 0
	err := Retry(context.Background(), testLogger(), fastBackoff(5), "op", func(context.Context) error {
		attempts++
		if attempts < 3 {
			return errors.New("Internal error occurred: error resolving resource")
		}
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 3, attempts)
}

func TestRetryGivesUpAndReportsLastError(t *testing.T) {
	lastErr := errors.New("api server unreachable")

	attempts := 0
	err := Retry(context.Background(), testLogger(), fastBackoff(3), "op", func(context.Context) error {
		attempts++
		return lastErr
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, lastErr)
	assert.Equal(t, 3, attempts)
}

func TestRetryStopsOnContextCancellation(t *testing.T) {
	backoff := wait.Backoff{Duration: 50 * time.Millisecond, Factor: 1, Steps: 100}

	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	err := Retry(ctx, testLogger(), backoff, "op", func(context.Context) error {
		attempts++
		if attempts == 2 {
			cancel()
		}
		return errors.New("boom")
	})

	require.Error(t, err)
	assert.Less(t, attempts, 100, "should stop well before exhausting the budget")
}

func TestRetryValueReturnsTheValueOnceItSucceeds(t *testing.T) {
	attempts := 0
	got, err := RetryValue(context.Background(), testLogger(), fastBackoff(5), "op", func(context.Context) (string, error) {
		attempts++
		if attempts < 3 {
			return "", errors.New("transient")
		}
		return "payload", nil
	})

	require.NoError(t, err)
	assert.Equal(t, "payload", got)
	assert.Equal(t, 3, attempts)
}

func TestRetryValueReturnsZeroValueOnFailure(t *testing.T) {
	got, err := RetryValue(context.Background(), testLogger(), fastBackoff(2), "op", func(context.Context) (*string, error) {
		return nil, errors.New("api server unreachable")
	})

	require.Error(t, err)
	assert.Nil(t, got)
}

// Guards the coupling with the launcher: it stops waiting after 2m.
func TestStartupBackoffFitsControllerHealthTimeout(t *testing.T) {
	const controllerHealthTimeout = 2 * time.Minute

	var worstCase time.Duration
	step := StartupBackoff.Duration
	for i := 0; i < StartupBackoff.Steps; i++ {
		capped := min(step, StartupBackoff.Cap)
		worstCase += time.Duration(float64(capped) * (1 + StartupBackoff.Jitter))
		step = time.Duration(float64(step) * StartupBackoff.Factor)
	}

	assert.Less(t, worstCase, controllerHealthTimeout,
		"per-operation retry budget (%s) must stay below the launcher health timeout (%s)", worstCase, controllerHealthTimeout)
}
