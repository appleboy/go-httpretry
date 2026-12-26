# Observability Performance Benchmark - Baseline Report

**Date**: 2026-02-15
**Platform**: Apple M3, darwin/arm64
**Go Version**: go1.24+

> **Historical record**: these numbers were measured before the fast-path checks
> were implemented in [#15](https://github.com/appleboy/go-httpretry/pull/15).
> They do not describe the current code. The "After Optimization" figures are
> estimates, not measurements.

## Executive Summary

This report establishes the performance baseline for observability features (metrics, tracing, logging) before implementing optimizations.

## Test Scenarios

1. **Baseline (No Observability)**: All observability disabled (`WithNoLogging()`, `WithMetrics(nil)`, `WithTracer(nil)`)
2. **Default Logger**: Default configuration with slogAdapter logging to stderr
3. **All Enabled (no-op)**: Metrics + Tracer + Default Logger (metrics and tracer using no-op implementations)

## Results: Single Request (No Retries)

| Scenario                        | ns/op  | vs Baseline | B/op  | allocs/op |
| ------------------------------- | ------ | ----------- | ----- | --------- |
| **Baseline (No Observability)** | 26,328 | -           | 5,593 | 70        |
| **Default Logger**              | 27,242 | +3.5%       | 5,592 | 70        |
| **All Enabled (no-op)**         | 26,629 | +1.1%       | 5,593 | 70        |

### Detailed Benchmark Output

```
BenchmarkBaseline_NoObservability-8    	   45,340	 26,328 ns/op	 5,593 B/op	 70 allocs/op
BenchmarkDefault_WithDefaultLogger-8   	   43,813	 27,242 ns/op	 5,592 B/op	 70 allocs/op
BenchmarkAllEnabled-8                  	   45,519	 26,629 ns/op	 5,593 B/op	 70 allocs/op
```

## Results: Parameter Construction Overhead

| Operation                        | ns/op | B/op | allocs/op |
| -------------------------------- | ----- | ---- | --------- |
| **Attribute Array Construction** | 0.26  | 0    | 0         |
| **req.URL.String()**             | 69    | 48   | 1         |

### Analysis

- **Attribute construction**: Essentially free (~0.26 ns), stack-allocated by compiler
- **URL.String() conversion**: ~69 ns per call, 1 allocation (48 bytes)
- Current code calls `req.URL.String()` **2 times** per request (~138 ns overhead)

## Key Findings

### 1. Current Overhead is Minimal

The current no-op implementations are **already very efficient**:

- No-op metrics: ~0% overhead
- No-op tracer: ~0% overhead
- Default logger: ~3.5% overhead

### 2. Logger is the Primary Cost

The default `slogAdapter` accounts for most of the observability overhead because:

- It outputs to stderr by default (I/O operation)
- Debug/Info/Warn logs are called on every request
- Users need to explicitly call `WithNoLogging()` to disable it

### 3. Memory Profile is Identical

All scenarios have:

- Same memory allocation: ~5,593 B/op
- Same allocation count: 70 allocs/op
- No additional heap allocations from observability code

## Optimization Opportunities

### High Priority

1. **Add fast-path checks**: Skip observability code when disabled
   - Current: Always constructs parameters and calls interface methods
   - Proposed: Check boolean flags before any observability work
   - Expected gain: 1-2% for no-op cases, significant when retrying

2. **Eliminate redundant URL.String() calls**: Cache the result
   - Current: Called 2x per request (lines 344, 352 in retry.go)
   - Proposed: Call once and reuse the string
   - Expected gain: ~70-140 ns per request (~0.3-0.5%)

### Medium Priority

3. **Logger level checks**: Only construct log args when level is enabled
   - Many production deployments use INFO or WARN level
   - Debug logs won't be output but args are still constructed
   - Expected gain: Variable, depends on log level configuration

## Recommendation

Based on this baseline analysis, I recommend implementing **Option 3: Per-Component Fast-Path Checks**:

```go
type Client struct {
    // ... existing fields
    metricsEnabled bool  // true if metrics != nopMetricsCollector
    tracerEnabled  bool  // true if tracer != nopTracer
    loggerEnabled  bool  // true if logger != nopLogger
}
```

**Rationale:**

- Provides independent control for each observability feature
- Minimal implementation complexity (3 boolean fields)
- Preserves default logger behavior while enabling zero-cost opt-out
- No API changes required

**Expected Performance Impact:**

| Scenario            | Current   | After Optimization | Improvement |
| ------------------- | --------- | ------------------ | ----------- |
| All disabled        | 26,328 ns | ~25,900 ns         | ~1.6%       |
| Default logger only | 27,242 ns | ~27,100 ns         | ~0.5%       |
| All enabled         | 26,629 ns | ~26,400 ns         | ~0.9%       |

**Note**: The optimization provides the most benefit in retry scenarios where observability code is executed multiple times per logical request (3-4x calls with default maxRetries=3).

## Next Steps

1. ✅ Establish baseline (this document)
2. ✅ Implement per-component fast-path optimization (#15)
3. ⏭️ Run post-optimization benchmarks
4. ⏭️ Calculate actual performance gains
5. ⏭️ Document findings in final report

---

_Generated on 2026-02-15 using go test -bench with 5 iterations per test_
