package agent

import (
	"context"
	"fmt"
	"io"
	"syscall"
	"testing"
)

func TestDroppedConnectionsAreRetriedButRefusalsAreNot(t *testing.T) {
	for _, err := range []error{io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET, syscall.EPIPE} {
		wrapped := InterruptedTransport(fmt.Errorf("request fixture response: %w", err))
		if !IsTransient(wrapped) {
			t.Errorf("%v should be retried", err)
		}
		if got := DescribeFailure(wrapped); got == nil || got.Reason != "connection_interrupted" {
			t.Errorf("%v reason = %+v", err, got)
		}
	}
	for _, err := range []error{syscall.ECONNREFUSED, context.Canceled, context.DeadlineExceeded, fmt.Errorf("bad request")} {
		if IsTransient(InterruptedTransport(err)) {
			t.Errorf("%v must not be retried", err)
		}
	}
}
