package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestRecordOperationDurationAttributes(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	histogram, err := newOperationDuration(mp)
	if err != nil {
		t.Fatalf("newOperationDuration: %v", err)
	}

	ctx := context.Background()

	recordOperationDuration(ctx, histogram, "SELECT count(*) FROM trips", nil, time.Millisecond)
	recordOperationDuration(ctx, histogram, "SELECT * FROM trips", errors.New("boom"), time.Millisecond)

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &metrics); err != nil {
		t.Fatalf("collect: %v", err)
	}

	points := durationDataPoints(t, metrics)
	if len(points) != 2 {
		t.Fatalf("data points = %d, want 2", len(points))
	}

	success := findPointByErrorType(points, "")
	if success == nil {
		t.Fatal("success data point not found")
	}
	assertAttribute(t, success.Attributes, "db.operation.name", "SELECT")
	assertAttribute(t, success.Attributes, "db.collection.name", tripsTable)

	failure := findPointWithErrorType(points)
	if failure == nil {
		t.Fatal("error data point not found")
	}
	assertAttribute(t, failure.Attributes, "db.operation.name", "SELECT")
	assertAttribute(t, failure.Attributes, "db.collection.name", tripsTable)
}

func durationDataPoints(t *testing.T, metrics metricdata.ResourceMetrics) []metricdata.HistogramDataPoint[float64] {
	t.Helper()

	for _, scope := range metrics.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != dbOperationDuration {
				continue
			}

			histogram, ok := metric.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("metric data = %T, want Histogram", metric.Data)
			}

			return histogram.DataPoints
		}
	}

	t.Fatalf("%s was not recorded", dbOperationDuration)

	return nil
}

func findPointByErrorType(points []metricdata.HistogramDataPoint[float64], want string) *metricdata.HistogramDataPoint[float64] {
	for i := range points {
		if value, ok := points[i].Attributes.Value(attribute.Key("error.type")); ok && value.AsString() == want {
			return &points[i]
		}
	}

	return nil
}

func findPointWithErrorType(points []metricdata.HistogramDataPoint[float64]) *metricdata.HistogramDataPoint[float64] {
	for i := range points {
		if value, ok := points[i].Attributes.Value(attribute.Key("error.type")); ok && value.AsString() != "" {
			return &points[i]
		}
	}

	return nil
}

func assertAttribute(t *testing.T, attrs attribute.Set, key, want string) {
	t.Helper()

	value, ok := attrs.Value(attribute.Key(key))
	if !ok {
		t.Fatalf("attribute %q not found", key)
	}
	if value.AsString() != want {
		t.Errorf("attribute %q = %q, want %q", key, value.AsString(), want)
	}
}
