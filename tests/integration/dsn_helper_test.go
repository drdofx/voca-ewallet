//go:build integration

package integration_test

import (
	"fmt"
	"os"
	"strconv"

	"github.com/drdofx/voca-ewallet/internal/platform/config"
)

func testDatabaseDSNFromEnv() (string, bool, error) {
	testDatabase := os.Getenv("MYSQL_TEST_DATABASE")
	if testDatabase == "" {
		return "", false, nil
	}

	user, err := requiredTestEnv("MYSQL_TEST_USER")
	if err != nil {
		return "", false, err
	}
	password, err := requiredTestEnv("MYSQL_TEST_PASSWORD")
	if err != nil {
		return "", false, err
	}
	host := os.Getenv("MYSQL_TEST_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	portValue := os.Getenv("MYSQL_TEST_PORT")
	if portValue == "" {
		portValue = "3307"
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return "", false, fmt.Errorf("MYSQL_TEST_PORT must be between 1 and 65535")
	}

	return config.FormatMySQLDSN(user, password, host, port, testDatabase), true, nil
}

func requiredTestEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}
