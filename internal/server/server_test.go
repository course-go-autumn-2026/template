package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	api "github.com/isOdin-l/HSE_GolangCourse.git/api/generated"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/config"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/infra/telemetry"
	"github.com/isOdin-l/HSE_GolangCourse.git/internal/server"
)

const (
	panicMessage   = "beda"
	validTripBody  = `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c","driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5","start_point":{"latitude":59.9398,"longitude":30.3146},"end_point":{"latitude":59.929,"longitude":30.3626},"price":1450}`
	requestFailed  = "request failed"
	panicRecovered = "panic recovered"
)

type panickingHandler struct {
	api.StrictServerInterface
}

func (panickingHandler) CreateTrip(context.Context, api.CreateTripRequestObject) (api.CreateTripResponseObject, error) {
	panic(panicMessage)
}

func (panickingHandler) StrictJSONBody(next http.Handler) http.Handler {
	return next
}

func (panickingHandler) InvalidRequest(w http.ResponseWriter, _ *http.Request, _ error) {
	w.WriteHeader(http.StatusBadRequest)
}

func (panickingHandler) InternalError(w http.ResponseWriter, _ *http.Request, _ error) {
	w.WriteHeader(http.StatusInternalServerError)
}

func TestMiddlewareChainRecordsPanic(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(telemetry.NewTracingHandler(
		slog.NewJSONHandler(&logBuf, nil),
		slog.String("service", "trip-service"),
	))

	spanRecorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder))

	metricReader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader))

	httpMetrics, err := telemetry.NewHTTPMetrics(mp.Meter("test"))
	if err != nil {
		t.Fatalf("init http metrics: %v", err)
	}

	srv := server.New(panickingHandler{}, config.ServerConfig{}, log, tp, mp, httpMetrics)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(validTripBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	var problem api.Problem
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != "internal_error" {
		t.Errorf("problem code = %q, want internal_error", problem.Code)
	}

	records := parseLogRecords(t, logBuf.String())
	if len(records) != 2 {
		t.Fatalf("log records = %d, want 2 (panic + request): %s", len(records), logBuf.String())
	}

	var panicRecord, requestRecord map[string]any
	for _, record := range records {
		switch record["msg"] {
		case panicRecovered:
			panicRecord = record
		case requestFailed:
			requestRecord = record
		}
	}
	if panicRecord == nil {
		t.Fatal("panic log record not found")
	}
	if requestRecord == nil {
		t.Fatal("request log record not found")
	}

	for name, record := range map[string]map[string]any{
		"panic":   panicRecord,
		"request": requestRecord,
	} {
		if record["trace_id"] == nil || record["span_id"] == nil {
			t.Errorf("%s record has no trace_id/span_id: %v", name, record)
		}
	}

	if requestRecord["level"] != "ERROR" {
		t.Errorf("request level = %v, want ERROR", requestRecord["level"])
	}
	if requestRecord["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("request status = %v, want %d", requestRecord["status"], http.StatusInternalServerError)
	}

	ended := spanRecorder.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	if ended[0].Status().Code != codes.Error {
		t.Errorf("span status = %v, want Error", ended[0].Status().Code)
	}

	var metrics metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &metrics); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	if !hasMetric(metrics, "http.server.request.duration") {
		t.Error("http.server.request.duration was not recorded")
	}
}

func parseLogRecords(t *testing.T, out string) []map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(out), "\n")
	records := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}

		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line is not JSON: %v (%s)", err, line)
		}
		records = append(records, record)
	}

	return records
}

func hasMetric(data metricdata.ResourceMetrics, name string) bool {
	for _, scope := range data.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name == name {
				return true
			}
		}
	}

	return false
}
