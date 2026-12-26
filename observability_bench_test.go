package retry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// BenchmarkClient_Observability measures the overhead of observability features
// by comparing different configurations against a baseline with all features disabled.

// setupTestServer creates a simple test server for benchmarking
func setupTestServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

// BenchmarkBaseline_NoObservability measures performance with all observability disabled
func BenchmarkBaseline_NoObservability(b *testing.B) {
	server := setupTestServer()
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(0), // No retries for pure request overhead
		WithNoLogging(),
		WithMetrics(nil),
		WithTracer(nil),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkDefault_WithDefaultLogger measures performance with default slogAdapter logger
func BenchmarkDefault_WithDefaultLogger(b *testing.B) {
	server := setupTestServer()
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(0),
		// Using default logger (slogAdapter)
		WithMetrics(nil),
		WithTracer(nil),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkMetricsOnly measures performance with only metrics enabled
func BenchmarkMetricsOnly(b *testing.B) {
	server := setupTestServer()
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(0),
		WithNoLogging(),
		WithMetrics(nopMetricsCollector{}), // Using no-op for now
		WithTracer(nil),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkTracerOnly measures performance with only tracer enabled
func BenchmarkTracerOnly(b *testing.B) {
	server := setupTestServer()
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(0),
		WithNoLogging(),
		WithMetrics(nil),
		WithTracer(nopTracer{}),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkAllEnabled measures performance with all observability features enabled
func BenchmarkAllEnabled(b *testing.B) {
	server := setupTestServer()
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(0),
		// Default logger (slogAdapter) is enabled by default
		WithMetrics(nopMetricsCollector{}),
		WithTracer(nopTracer{}),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkWithRetries_NoObservability measures retry overhead without observability
func BenchmarkWithRetries_NoObservability(b *testing.B) {
	attemptCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attemptCount++
		if attemptCount%3 == 0 { // Succeed every 3rd attempt
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(3),
		WithInitialRetryDelay(1*time.Microsecond), // Minimal delay for benchmarking
		WithNoLogging(),
		WithMetrics(nil),
		WithTracer(nil),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkWithRetries_AllEnabled measures retry overhead with all observability enabled
func BenchmarkWithRetries_AllEnabled(b *testing.B) {
	attemptCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attemptCount++
		if attemptCount%3 == 0 {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithMaxRetries(3),
		WithInitialRetryDelay(1*time.Microsecond),
		// Default logger enabled
		WithMetrics(nopMetricsCollector{}),
		WithTracer(nopTracer{}),
	)
	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		resp, err := client.Get(ctx, server.URL)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// BenchmarkAttributeConstruction measures the cost of building Attribute arrays
// This helps quantify the overhead of parameter construction even when using no-op implementations.
func BenchmarkAttributeConstruction(b *testing.B) {
	method := "GET"
	url := "https://example.com/api/endpoint"
	maxRetries := 3

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate what happens in the hot path
		attrs := []Attribute{
			{Key: "http.method", Value: method},
			{Key: "http.url", Value: url},
			{Key: "retry.max_attempts", Value: maxRetries + 1},
		}
		_ = attrs
	}
}

// BenchmarkURLString measures the cost of req.URL.String() conversion
func BenchmarkURLString(b *testing.B) {
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/api/endpoint", nil)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = req.URL.String()
	}
}
