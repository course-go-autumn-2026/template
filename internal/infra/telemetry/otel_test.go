package telemetry

import (
	"testing"
	"time"
)

func TestShutdownContextUsesConfiguredTimeout(t *testing.T) {
	const timeout = 2 * time.Second

	tel := &Telemetry{flushTimeout: timeout}

	shutdownCtx, cancelShutdown := tel.shutdownContext()
	defer cancelShutdown()

	if err := shutdownCtx.Err(); err != nil {
		t.Fatalf("shutdown context error = %v, want nil", err)
	}

	deadline, ok := shutdownCtx.Deadline()
	if !ok {
		t.Fatal("shutdown context has no deadline")
	}

	remaining := time.Until(deadline)
	if remaining <= 0 || remaining > timeout {
		t.Errorf("shutdown deadline in %v, want (0, %v]", remaining, timeout)
	}
}
