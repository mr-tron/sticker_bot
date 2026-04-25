package config

import (
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr         string
	DBKind           string
	DBDSN            string
	TelegramToken    string
	TelegramAPIBase  string
	TelegramFileBase string
	TelegramRPS      float64
	YDBInternalCA    bool
	YDBSAKeyFile     string
	LogLevel         slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:         getenv("HTTP_ADDR", ":8080"),
		DBKind:           strings.ToLower(getenv("DB_KIND", "ydb")),
		DBDSN:            os.Getenv("DB_DSN"),
		TelegramToken:    os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramAPIBase:  getenv("TELEGRAM_API_BASE", "https://api.telegram.org"),
		TelegramFileBase: getenv("TELEGRAM_FILE_BASE", "https://api.telegram.org/file"),
		TelegramRPS:      getenvFloat("TELEGRAM_RPS", 10),
		YDBInternalCA:    getenvBool("YDB_INTERNAL_CA", false),
		YDBSAKeyFile:     getenv("YDB_SERVICE_ACCOUNT_KEY_FILE", os.Getenv("YDB_SERVICE_ACCOUNT_KEY_HOST_PATH")),
		LogLevel:         parseLevel(getenv("LOG_LEVEL", "info")),
	}
	if cfg.TelegramToken == "" {
		return Config{}, errors.New("TELEGRAM_BOT_TOKEN is required")
	}
	if cfg.DBDSN == "" {
		return Config{}, errors.New("DB_DSN is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getenvFloat(key string, fallback float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func getenvBool(key string, fallback bool) bool {
	value := strings.ToLower(os.Getenv(key))
	switch value {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func parseLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
