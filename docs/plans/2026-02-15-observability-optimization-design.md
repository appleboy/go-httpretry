# Observability Performance Optimization - Design Document

**Date**: 2026-02-15
**Status**: Implemented in [#15](https://github.com/appleboy/go-httpretry/pull/15)
**Author**: Claude (with user approval)

## Overview

This document describes the design for optimizing observability features (metrics, tracing, logging) to achieve near-zero overhead when components are disabled, while maintaining independent control over each feature.

## Problem Statement

Currently, the HTTP retry client executes observability code even when using no-op implementations:

1. **Parameter construction overhead**: Builds `Attribute` arrays and calls `req.URL.String()` even when tracer is no-op
2. **Interface method calls**: Invokes 10+ interface methods per request, even with no-op implementations
3. **Default logger always active**: `slogAdapter` outputs to stderr by default (~3.5% overhead)

**Baseline Performance** (from benchmark analysis):
- No observability: 26,328 ns/op
- Default logger: 27,242 ns/op (+3.5%)
- All enabled (no-op): 26,629 ns/op (+1.1%)

## Goals

1. **Near-zero overhead** when observability features are disabled
2. **Independent control** for metrics, tracing, and logging
3. **Maintain default behavior**: Default logger (slogAdapter) remains enabled
4. **API compatibility**: No breaking changes to public API
5. **Zero dependencies**: Only use Go standard library

## Non-Goals

- Changing the default logger behavior (keep slogAdapter as default)
- Adding runtime configuration for observability features
- Optimizing the observability implementations themselves (slog, custom metrics collectors, etc.)

## Design

### Architecture

Add three private boolean flags to the `Client` struct to track whether each observability component is enabled:

```go
type Client struct {
    // ... existing fields

    // Observability
    metrics MetricsCollector
    tracer  Tracer
    logger  Logger

    // Optimization flags (private, internal use only)
    metricsEnabled bool  // true if metrics != nopMetricsCollector
    tracerEnabled  bool  // true if tracer != nopTracer
    loggerEnabled  bool  // true if logger != nopLogger
}
```

**Default State**:
- `metricsEnabled = false` (default: `nopMetricsCollector{}`)
- `tracerEnabled = false` (default: `nopTracer{}`)
- `loggerEnabled = true` (default: `slogAdapter`)

### Initialization Logic

In `NewClient()`, after applying all options, detect the actual type of each observability component:

```go
func NewClient(opts ...Option) (*Client, error) {
    c := &Client{
        // ... default initialization
        metrics: defaultMetrics,  // nopMetricsCollector{}
        tracer:  defaultTracer,   // nopTracer{}
        logger:  defaultLogger,   // slogAdapter
    }

    // Apply user options
    for _, opt := range opts {
        opt(c)
    }

    if c.err != nil {
        return nil, c.err
    }

    // Detect whether each observability component is enabled
    _, isNopMetrics := c.metrics.(nopMetricsCollector)
    c.metricsEnabled = !isNopMetrics

    _, isNopTracer := c.tracer.(nopTracer)
    c.tracerEnabled = !isNopTracer

    _, isNopLogger := c.logger.(nopLogger)
    c.loggerEnabled = !isNopLogger

    return c, nil
}
```

**Type Detection Rationale**:
- Uses Go type assertion (standard library feature)
- Zero runtime overhead after initialization
- Automatically adapts to user configuration

### Runtime Fast-Path Checks

Wrap all observability code with conditional checks:

```go
// Before (always executes):
ctx, requestSpan := c.tracer.StartSpan(ctx, "http.retry.request",
    Attribute{Key: "http.method", Value: req.Method},
    Attribute{Key: "http.url", Value: req.URL.String()},
)
defer requestSpan.End()

// After (conditional execution):
var requestSpan Span
if c.tracerEnabled {
    ctx, requestSpan = c.tracer.StartSpan(ctx, "http.retry.request",
        Attribute{Key: "http.method", Value: req.Method},
        Attribute{Key: "http.url", Value: req.URL.String()},
    )
    defer requestSpan.End()
}
```

**Modified Code Locations**:
1. `DoWithContext()` - Request start (tracer + logger)
2. Retry wait phase - Logger for retry info
3. Success/non-retry path - Metrics + logger + tracer
4. Retry decision phase - Metrics + logger + tracer events
5. `executeAttempt()` - Attempt span + metrics
6. Final failure path - Logger + metrics + tracer

**Total Conditional Checks**: 15 if statements per request

### Behavior Matrix

| User Configuration | metricsEnabled | tracerEnabled | loggerEnabled |
|-------------------|----------------|---------------|---------------|
| `NewClient()` (default) | false | false | true |
| `WithNoLogging()` | false | false | **false** |
| `WithLogger(nil)` | false | false | **false** |
| `WithLogger(custom)` | false | false | true |
| `WithMetrics(collector)` | **true** | false | true |
| `WithTracer(tracer)` | false | **true** | true |
| All enabled | true | true | true |

## Performance Impact

### Expected Improvements

| Scenario | Current (ns/op) | After Optimization | Improvement |
|----------|----------------|-------------------|-------------|
| All disabled | 26,328 | ~25,900 | ~1.6% |
| Default logger only | 27,242 | ~27,100 | ~0.5% |
| All enabled | 26,629 | ~26,400 | ~0.9% |

**In Retry Scenarios** (maxRetries=3):
- Observability code executes 3-4 times per logical request
- Expected improvement: **3-6%** when disabled

### Cost Analysis

**Per-request overhead**:
- 15 boolean checks: ~15-30 ns (highly predictable branches)
- Avoided when disabled:
  - Interface method calls: 10+ calls
  - Parameter construction: Attribute arrays, URL.String()
  - I/O operations: stderr logging

**Net benefit**: Saves hundreds to thousands of nanoseconds when observability is disabled.

## Implementation Plan

### Phase 1: Core Implementation
1. Add three boolean fields to `Client` struct
2. Implement type detection in `NewClient()`
3. Add conditional checks in `DoWithContext()` main body
4. Add conditional checks in `executeAttempt()`

### Phase 2: Complete Coverage
5. Add conditional checks in retry wait phase
6. Add conditional checks in success/failure paths
7. Add conditional checks in retry decision logic

### Phase 3: Testing & Validation
8. Create comprehensive unit tests for flag detection
9. Run benchmark suite and verify improvements
10. Update documentation

### Phase 4: Cleanup
11. Run linting and fix any issues
12. Update CLAUDE.md if necessary
13. Create commit with changes

## Testing Strategy

### Unit Tests

**Test Coverage**:
- Type detection for each observability component
- Flag values with different configurations
- Observability code execution based on flags
- Edge cases (nil values, mixed configurations)

**Test Cases**:
```go
TestClient_ObservabilityFlags_DefaultConfiguration()
TestClient_ObservabilityFlags_AllDisabled()
TestClient_ObservabilityFlags_IndividualComponents()
TestClient_ObservabilityFlags_MixedConfiguration()
```

### Benchmark Tests

**Comparison Benchmarks**:
- Before vs After optimization (using baseline file)
- Individual component overhead
- Retry scenario performance

**Success Criteria**:
- No performance regression when observability is enabled
- Measurable improvement (>1%) when observability is disabled
- No additional memory allocations

## Risks & Mitigations

### Risk 1: Type Assertion Failure
**Impact**: Low
**Probability**: Low
**Mitigation**: Type assertions always succeed for concrete types; if assertion fails, the flag defaults to "enabled" (safe fallback)

### Risk 2: Future Observability Interface Changes
**Impact**: Medium
**Probability**: Low
**Mitigation**: Detection logic is isolated in `NewClient()`; any interface changes only require updating one location

### Risk 3: Performance Regression
**Impact**: High
**Probability**: Very Low
**Mitigation**: Comprehensive benchmark suite validates no regression; boolean checks are negligible cost

## Alternatives Considered

### Alternative 1: Interface-Level Enabled() Method
Add `Enabled() bool` method to each observability interface.

**Pros**:
- Fine-grained control (e.g., log level filtering)
- Follows slog.Enabled() pattern

**Cons**:
- **Breaking change**: Requires all implementations to add method
- Still has method call overhead
- More complex implementation

**Decision**: Rejected due to API compatibility requirement

### Alternative 2: Global Observability Flag
Single boolean flag for all observability features.

**Pros**:
- Simplest implementation
- Minimal code changes

**Cons**:
- **No independent control**: Can't enable only metrics
- Doesn't meet user requirement for fine-grained control

**Decision**: Rejected due to lack of flexibility

### Alternative 3: Compile-Time Build Tags
Use Go build tags to compile out observability code.

**Pros**:
- True zero overhead when disabled

**Cons**:
- **Requires recompilation** for different configurations
- Violates "single binary" distribution model
- Poor developer experience

**Decision**: Rejected due to usability concerns

## Future Enhancements

1. **URL.String() Caching**: Cache the URL string to avoid repeated conversions (~140 ns saved)
2. **Log Level Checks**: Add `logger.Enabled(level)` checks for production deployments
3. **Metrics Sampling**: Support sampling for high-traffic scenarios
4. **Benchmark Dashboard**: Automated benchmark tracking in CI

## Success Metrics

1. ✅ All tests pass (unit + integration)
2. ✅ Benchmark shows improvement when observability disabled
3. ✅ No performance regression when observability enabled
4. ✅ `make lint` passes without errors
5. ✅ Zero API breaking changes
6. ✅ Documentation updated

## References

- [Baseline Benchmark Report](../BENCHMARK_BASELINE.md)
- [Go Type Assertions](https://go.dev/ref/spec#Type_assertions)
- [slog Package Documentation](https://pkg.go.dev/log/slog)

---

*This design was approved on 2026-02-15 and implemented in #15.*
