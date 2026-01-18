package logging

import (
	"fmt"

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
