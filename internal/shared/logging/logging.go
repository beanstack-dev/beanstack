package logging

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

var Logger *zap.SugaredLogger

type Option func(*zap.Config)

func Init(production bool, options ...Option) {
	var cfg zap.Config

	if production {
		cfg = zap.NewProductionConfig()
	} else {
		cfg = zap.NewDevelopmentConfig()
	}

	for _, option := range options {
		option(&cfg)
	}

	logger, err := cfg.Build()
	if err != nil {
		panic(fmt.Errorf("failed to initialize production logger: %w", err))
	}

	Logger = logger.Sugar()
}

type ContextKey string

func FromContext(ctx context.Context) *zap.SugaredLogger {
	value := ctx.Value(ContextKey("logger"))
	if value == nil {
		return Logger
	}

	return value.(*zap.SugaredLogger)
}

func WithLogger(ctx context.Context, logger *zap.SugaredLogger) context.Context {
	return context.WithValue(ctx, ContextKey("logger"), logger)
}

func WithSpan(ctx context.Context, logger *zap.SugaredLogger) *zap.SugaredLogger {
	spanContext := trace.SpanContextFromContext(ctx)
	if !spanContext.IsValid() {
		return logger
	}

	return logger.With("trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
}
