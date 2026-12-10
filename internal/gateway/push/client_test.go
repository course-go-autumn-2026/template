package push

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"go.opentelemetry.io/otel/trace/noop"
)

func TestClientRequestPosition(t *testing.T) {
	tripID := uuid.NewV7()
	driverID := uuid.NewV7()
	var got pushRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/push" {
			t.Errorf("request = %s %s, want POST /api/v1/push", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type = %q, want application/json", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(server.Close)

	client := New(server.URL, time.Second, noop.NewTracerProvider())
	t.Cleanup(client.Close)

	if err := client.RequestPosition(context.Background(), driverID, tripID); err != nil {
		t.Fatalf("RequestPosition: %v", err)
	}

	if got.RequestID == "" {
		t.Error("request_id is empty")
	}
	if got.RecipientID != driverID.String() {
		t.Errorf("recipient_id = %q, want %q", got.RecipientID, driverID)
	}
	if got.Kind != "REQUEST_POSITION" {
		t.Errorf("kind = %q, want REQUEST_POSITION", got.Kind)
	}
	if got.Data["trip_id"] != tripID.String() {
		t.Errorf("trip_id = %q, want %q", got.Data["trip_id"], tripID)
	}
}

func TestClientCloseClosesIdleConnections(t *testing.T) {
	closed := make(chan struct{}, 1)

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed || state == http.StateHijacked {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	server.Start()
	t.Cleanup(server.Close)

	client := New(server.URL, time.Second, noop.NewTracerProvider())
	t.Cleanup(client.Close)

	if err := client.RequestPosition(context.Background(), uuid.NewV7(), uuid.NewV7()); err != nil {
		t.Fatalf("RequestPosition: %v", err)
	}

	client.Close()

	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not close idle connections")
	}
}

func TestClientStatusCodeErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		check      func(*testing.T, *StatusError)
	}{
		{
			name:       "client error",
			statusCode: http.StatusBadRequest,
			check: func(t *testing.T, err *StatusError) {
				if !err.IsClientError() || err.IsServerError() {
					t.Errorf("client error classification is wrong: %+v", err)
				}
			},
		},
		{
			name:       "server error",
			statusCode: http.StatusServiceUnavailable,
			check: func(t *testing.T, err *StatusError) {
				if err.IsClientError() || !err.IsServerError() {
					t.Errorf("server error classification is wrong: %+v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "push failed", tt.statusCode)
			}))
			t.Cleanup(server.Close)

			client := New(server.URL, time.Second, noop.NewTracerProvider())
			t.Cleanup(client.Close)

			err := client.RequestPosition(context.Background(), uuid.NewV7(), uuid.NewV7())
			var statusErr *StatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("error = %v, want *StatusError", err)
			}
			if statusErr.StatusCode != tt.statusCode {
				t.Errorf("status = %d, want %d", statusErr.StatusCode, tt.statusCode)
			}
			tt.check(t, statusErr)
		})
	}
}

func TestClientTransportError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close()

	client := New(url, time.Second, noop.NewTracerProvider())
	t.Cleanup(client.Close)

	err := client.RequestPosition(context.Background(), uuid.NewV7(), uuid.NewV7())
	if !errors.Is(err, ErrTransport) {
		t.Fatalf("RequestPosition error = %v, want ErrTransport", err)
	}
}

func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	client := New(server.URL, 50*time.Millisecond, noop.NewTracerProvider())
	t.Cleanup(client.Close)

	err := client.RequestPosition(context.Background(), uuid.NewV7(), uuid.NewV7())
	if !errors.Is(err, ErrTransport) {
		t.Fatalf("RequestPosition error = %v, want ErrTransport", err)
	}

	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("RequestPosition error = %v, want timeout", err)
	}
}
