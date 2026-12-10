package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"uuid"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

var ErrTransport = errors.New("push service transport error")

type StatusError struct {
	StatusCode int
	Body       string
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("push service returned HTTP %d", e.StatusCode)
	}

	return fmt.Sprintf("push service returned HTTP %d: %s", e.StatusCode, e.Body)
}

func (e *StatusError) IsClientError() bool {
	return e.StatusCode >= http.StatusBadRequest && e.StatusCode < http.StatusInternalServerError
}

func (e *StatusError) IsServerError() bool {
	return e.StatusCode >= http.StatusInternalServerError
}

type Client struct {
	httpClient    *http.Client
	baseTransport *http.Transport
	endpoint      string
}

func New(baseURL string, timeout time.Duration, tp trace.TracerProvider) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if timeout > 0 {
		transport.DialContext = (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext
		transport.TLSHandshakeTimeout = timeout
		transport.ResponseHeaderTimeout = timeout
	}

	return &Client{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: otelhttp.NewTransport(transport, otelhttp.WithTracerProvider(tp)),
		},
		baseTransport: transport,
		endpoint:      strings.TrimRight(baseURL, "/") + "/api/v1/push",
	}
}

func (c *Client) RequestPosition(ctx context.Context, recipientID, tripID uuid.UUID) error {
	body, err := json.Marshal(pushRequest{
		RequestID:   uuid.NewV7().String(),
		RecipientID: recipientID.String(),
		Kind:        "REQUEST_POSITION",
		Data: map[string]string{
			"trip_id": tripID.String(),
		},
	})
	if err != nil {
		return fmt.Errorf("marshal push request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build push request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTransport, err)
	}
	defer resp.Body.Close()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &StatusError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(responseBody))}
	}
	if readErr != nil {
		return fmt.Errorf("read push response: %w", readErr)
	}

	return nil
}

func (c *Client) Close() {
	c.baseTransport.CloseIdleConnections()
}

type pushRequest struct {
	RequestID   string            `json:"request_id"`
	RecipientID string            `json:"recipient_id"`
	Kind        string            `json:"kind"`
	Data        map[string]string `json:"data"`
}
