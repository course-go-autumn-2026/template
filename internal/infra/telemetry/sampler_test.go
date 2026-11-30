package telemetry

import (
	"context"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const ratioSampler = "traceidratio"

var (
	lowTraceID  = trace.TraceID{}
	highTraceID = trace.TraceID{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
)

func TestNewSampler(t *testing.T) {
	sampledParent := parentContext(true)
	unsampledParent := parentContext(false)
	noParent := context.Background()

	tests := []struct {
		name    string
		sampler string
		args    string
		parent  context.Context
		traceID trace.TraceID
		want    sdktrace.SamplingDecision
		wantErr bool
	}{
		{name: "default is parentbased_always_on", sampler: "", parent: noParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "default follows unsampled parent", sampler: "", parent: unsampledParent, traceID: highTraceID, want: sdktrace.Drop},
		{name: "always_on ignores unsampled parent", sampler: "ALWAYS_ON", parent: unsampledParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "always_off ignores sampled parent", sampler: "always_off", parent: sampledParent, traceID: lowTraceID, want: sdktrace.Drop},
		{name: "parentbased_always_on without parent", sampler: "parentbased_always_on", parent: noParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "parentbased_always_on follows unsampled parent", sampler: "parentbased_always_on", parent: unsampledParent, traceID: highTraceID, want: sdktrace.Drop},
		{name: "parentbased_always_off follows sampled parent", sampler: "parentbased_always_off", parent: sampledParent, traceID: lowTraceID, want: sdktrace.RecordAndSample},
		{name: "parentbased_always_off without parent", sampler: "parentbased_always_off", parent: noParent, traceID: lowTraceID, want: sdktrace.Drop},
		{name: "traceidratio 1 always samples", sampler: ratioSampler, args: "1", parent: noParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "traceidratio 0 never samples", sampler: ratioSampler, args: "0", parent: noParent, traceID: lowTraceID, want: sdktrace.Drop},
		{name: "traceidratio 0.5 low trace id", sampler: ratioSampler, args: "0.5", parent: noParent, traceID: lowTraceID, want: sdktrace.RecordAndSample},
		{name: "traceidratio 0.5 high trace id", sampler: ratioSampler, args: "0.5", parent: noParent, traceID: highTraceID, want: sdktrace.Drop},
		{name: "traceidratio >1 clamps to 1", sampler: ratioSampler, args: "42", parent: noParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "traceidratio <0 clamps to 0", sampler: ratioSampler, args: "-1", parent: noParent, traceID: lowTraceID, want: sdktrace.Drop},
		{name: "traceidratio invalid defaults to 1", sampler: ratioSampler, args: "abc", parent: noParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "parentbased_traceidratio follows sampled parent", sampler: "parentbased_traceidratio", args: "0", parent: sampledParent, traceID: highTraceID, want: sdktrace.RecordAndSample},
		{name: "parentbased_traceidratio without parent", sampler: "parentbased_traceidratio", args: "0", parent: noParent, traceID: lowTraceID, want: sdktrace.Drop},
		{name: "unknown sampler", sampler: "custom_sampler", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sampler, err := NewSampler(tt.sampler, tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewSampler(%q, %q) error = %v, wantErr = %t", tt.sampler, tt.args, err, tt.wantErr)
			}
			if err != nil {
				return
			}

			result := sampler.ShouldSample(sdktrace.SamplingParameters{
				ParentContext: tt.parent,
				TraceID:       tt.traceID,
				Name:          "test",
			})
			if result.Decision != tt.want {
				t.Errorf("NewSampler(%q, %q) decision = %v, want %v",
					tt.sampler, tt.args, result.Decision, tt.want)
			}
		})
	}
}

func parentContext(sampled bool) context.Context {
	flags := trace.TraceFlags(0)
	if sampled {
		flags = trace.FlagsSampled
	}

	spanContext := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1},
		SpanID:     trace.SpanID{1},
		TraceFlags: flags,
		Remote:     true,
	})

	return trace.ContextWithSpanContext(context.Background(), spanContext)
}
