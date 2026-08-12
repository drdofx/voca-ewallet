package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

const (
	defaultEnvironment             = "development"
	defaultHTTPAddress             = ":8080"
	defaultReadTimeout             = 10 * time.Second
	defaultWriteTimeout            = 10 * time.Second
	defaultIdleTimeout             = 60 * time.Second
	defaultShutdownTimeout         = 10 * time.Second
	defaultDatabaseMaxOpen         = 25
	defaultDatabaseMaxIdle         = 10
	defaultDatabaseConnMaxLifetime = 5 * time.Minute
	defaultMySQLPort               = 3306
	defaultTransactionTimeout      = 5 * time.Second
	defaultLogLevel                = "info"
)

type Config struct {
	Environment             string
	HTTPAddress             string
	ReadTimeout             time.Duration
	WriteTimeout            time.Duration
	IdleTimeout             time.Duration
	ShutdownTimeout         time.Duration
	DatabaseDSN             string
	DatabaseMaxOpen         int
	DatabaseMaxIdle         int
	DatabaseConnMaxLifetime time.Duration
	TransactionTimeout      time.Duration
	LogLevel                string
}

func Load() (Config, error) {
	var failures []error
	databaseName := requiredString("MYSQL_DATABASE", &failures)
	databaseUser := requiredString("MYSQL_USER", &failures)
	databasePassword := requiredString("MYSQL_PASSWORD", &failures)
	databaseHost := requiredString("MYSQL_HOST", &failures)
	databasePort := optionalPort("MYSQL_PORT", defaultMySQLPort, &failures)

	configuration := Config{
		Environment:             optionalString("APP_ENV", defaultEnvironment),
		HTTPAddress:             optionalString("HTTP_ADDRESS", defaultHTTPAddress),
		ReadTimeout:             optionalDuration("HTTP_READ_TIMEOUT", defaultReadTimeout, &failures),
		WriteTimeout:            optionalDuration("HTTP_WRITE_TIMEOUT", defaultWriteTimeout, &failures),
		IdleTimeout:             optionalDuration("HTTP_IDLE_TIMEOUT", defaultIdleTimeout, &failures),
		ShutdownTimeout:         optionalDuration("HTTP_SHUTDOWN_TIMEOUT", defaultShutdownTimeout, &failures),
		DatabaseDSN:             FormatMySQLDSN(databaseUser, databasePassword, databaseHost, databasePort, databaseName),
		DatabaseMaxOpen:         optionalPositiveInt("DATABASE_MAX_OPEN", defaultDatabaseMaxOpen, &failures),
		DatabaseMaxIdle:         optionalPositiveInt("DATABASE_MAX_IDLE", defaultDatabaseMaxIdle, &failures),
		DatabaseConnMaxLifetime: optionalDuration("DATABASE_CONN_MAX_LIFETIME", defaultDatabaseConnMaxLifetime, &failures),
		TransactionTimeout:      optionalDuration("TRANSACTION_TIMEOUT", defaultTransactionTimeout, &failures),
		LogLevel:                optionalString("LOG_LEVEL", defaultLogLevel),
	}

	if !validEnvironment(configuration.Environment) {
		failures = append(failures, fmt.Errorf("APP_ENV must be development, test, or production"))
	}

	if len(failures) > 0 {
		return Config{}, errors.Join(failures...)
	}

	return configuration, nil
}

func FormatMySQLDSN(user, password, host string, port int, database string) string {
	driverConfig := mysqldriver.NewConfig()
	driverConfig.User = user
	driverConfig.Passwd = password
	driverConfig.Net = "tcp"
	driverConfig.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	driverConfig.DBName = database
	driverConfig.ParseTime = true
	_ = driverConfig.Apply(mysqldriver.Charset("utf8mb4", "utf8mb4_0900_ai_ci"))
	return driverConfig.FormatDSN()
}

func optionalString(name, fallback string) string {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return fallback
	}

	return value
}

func requiredString(name string, failures *[]error) string {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		*failures = append(*failures, fmt.Errorf("%s is required", name))
	}

	return value
}

func optionalDuration(name string, fallback time.Duration, failures *[]error) time.Duration {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return fallback
	}

	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		*failures = append(*failures, fmt.Errorf("%s must be a positive duration", name))
		return fallback
	}

	return duration
}

func optionalPositiveInt(name string, fallback int, failures *[]error) int {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		*failures = append(*failures, fmt.Errorf("%s must be a positive integer", name))
		return fallback
	}

	return parsed
}

func optionalPort(name string, fallback int, failures *[]error) int {
	port := optionalPositiveInt(name, fallback, failures)
	if port > 65535 {
		*failures = append(*failures, fmt.Errorf("%s must be between 1 and 65535", name))
		return fallback
	}
	return port
}

func validEnvironment(environment string) bool {
	switch environment {
	case "development", "test", "production":
		return true
	default:
		return false
	}
}
