package lib

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func IsProduction() bool {
	return os.Getenv("ENV") == "prod"
}

func GetServiceHostWithPort(svcName string) string {
	if !IsProduction() {
		return fmt.Sprintf("0.0.0.0:%s", os.Getenv(fmt.Sprintf("%s_SERVICE_PORT", strings.ToUpper(svcName))))
	}
	return "0.0.0.0:80"
}

func GetMigrationsDir() string {
	if dir := os.Getenv("MIGRATIONS_DIR"); dir != "" {
		return dir
	}
	return "../migrations"
}

func GetEnvInt(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return fallback
	}
	return value
}
