package logging

import (
	"fmt"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func New(environment, level string) (*zap.Logger, error) {
	var configuration zap.Config
	if environment == "development" {
		configuration = zap.NewDevelopmentConfig()
	} else {
		configuration = zap.NewProductionConfig()
	}

	var parsedLevel zapcore.Level
	if err := parsedLevel.Set(level); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}

	configuration.Level = zap.NewAtomicLevelAt(parsedLevel)
	return configuration.Build()
}
