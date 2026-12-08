package config_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/oant25/go_course/internal/config"
)

func TestTelemetryResourceVersion(t *testing.T) {
	const base = "service.namespace=tripgo,deployment.environment=local"
	for _, tc := range []struct{ name, attributes, version string }{
		{"env от tripgoctl", base, "dev"},
		{"версия задана", base + ",service.version=2.1.0,team=rides", "2.1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validEnvironment(t)
			t.Setenv(resourceAttributesEnv, tc.attributes)
			cfg, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"service.namespace": "tripgo", "deployment.environment": "local", "service.version": tc.version}
			if tc.version != "dev" {
				want["team"] = "rides"
			}
			if !maps.Equal(cfg.Telemetry.ResourceAttributes, want) {
				t.Fatalf("атрибуты %v, ожидаются %v", cfg.Telemetry.ResourceAttributes, want)
			}
		})
	}
}

func TestTelemetryConfigurationValidation(t *testing.T) {
	validEnvironment(t)
	for _, tc := range []struct{ key, value string }{
		{exportEndpointEnv, "collector.invalid:4318"},
		{exportEndpointEnv, "http://user:secret_marker@collector.invalid:4318"},
		{"OTEL_EXPORTER_OTLP_PROTOCOL", "json"},
		{"OTEL_METRIC_EXPORT_TIMEOUT", "10001"},
		{exportTimeoutEnv, "1s"},
		{exportTimeoutEnv, "9223372036854775807"},
		{"OTEL_BSP_MAX_EXPORT_BATCH_SIZE", "2049"},
		{"OTEL_TRACES_SAMPLER", "invalid"},
		{resourceAttributesEnv, "service.namespace=tripgo"},
		{resourceAttributesEnv, "service.namespace=tripgo,deployment.environment=local,service.version="},
		{resourceAttributesEnv, "service.namespace=tripgo,deployment.environment=local,service.version=dev,service.version=other"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("validation=%v", err)
			}
			if strings.Contains(err.Error(), "secret_marker") {
				t.Fatal("endpoint credentials leaked")
			}
		})
	}
}

func TestRatioSamplerConfiguration(t *testing.T) {
	validEnvironment(t)
	t.Setenv("OTEL_TRACES_SAMPLER", "parentbased_traceidratio")
	for _, ratio := range []string{"", "NaN", "Inf", "-0.1", "1.1"} {
		t.Run("invalid "+ratio, func(t *testing.T) {
			t.Setenv("OTEL_TRACES_SAMPLER_ARG", ratio)
			if _, err := config.Load(); err == nil {
				t.Fatal("accepted invalid ratio")
			}
		})
	}
	for _, ratio := range []string{"0", "0.5", "1"} {
		t.Run("valid "+ratio, func(t *testing.T) {
			t.Setenv("OTEL_TRACES_SAMPLER_ARG", ratio)
			if _, err := config.Load(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
