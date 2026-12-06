package logging

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestWithSpanAddsTheTraceAndSpanIDOfAValidSpan(t *testing.T) {
	t.Parallel()

	// arrange
	core, logs := observer.New(zap.DebugLevel)
	traceID := trace.TraceID{0x0a, 0xf7, 0x65, 0x19, 0x16, 0xcd, 0x43, 0xdd, 0x84, 0x48, 0xeb, 0x21, 0x1c, 0x80, 0x31, 0x9c}
	spanID := trace.SpanID{0xb7, 0xad, 0x6b, 0x71, 0x69, 0x20, 0x33, 0x31}
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	}))

	// act
	WithSpan(ctx, zap.New(core).Sugar()).Info("hello")

	// assert
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, map[string]any{
		"trace_id": "0af7651916cd43dd8448eb211c80319c",
		"span_id":  "b7ad6b7169203331",
	}, logs.All()[0].ContextMap())
}

func TestWithSpanLeavesTheLoggerAloneWithoutASpan(t *testing.T) {
	t.Parallel()

	// arrange
	core, logs := observer.New(zap.DebugLevel)

	// act
	WithSpan(context.Background(), zap.New(core).Sugar()).Info("hello")

	// assert
	require.Equal(t, 1, logs.Len())
	assert.Empty(t, logs.All()[0].ContextMap())
}
