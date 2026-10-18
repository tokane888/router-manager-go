package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/tokane888/router-manager-go/pkg/logger"
	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/dnsmasq"
	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/reservation"
	"github.com/tokane888/router-manager-go/services/api/internal/usecase"
)

// Config 環境変数を読み取り、各struct向けのConfigを保持
type Config struct {
	Env            string
	Port           int
	Logger         logger.Config
	Dnsmasq        dnsmasq.Config
	Reservation    reservation.Config
	SSHReservation usecase.SSHReservationConfig
}

// NewConfig loads environment variables into Config
// 本番環境ではprocdのinitスクリプトから環境変数を渡す
func NewConfig(version string) (*Config, error) {
	env := getEnv("ENV", "local")

	port, err := getIntEnv("API_PORT", 8000)
	if err != nil {
		return nil, err
	}

	dryRun, err := getBoolEnv("DNSMASQ_DRY_RUN", true)
	if err != nil {
		return nil, err
	}

	restartTimeout, err := getDurationEnv("DNSMASQ_RESTART_TIMEOUT", 30*time.Second)
	if err != nil {
		return nil, err
	}

	tz := getEnv("TIMEZONE", "Asia/Tokyo")
	location, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid value for environment variable TIMEZONE: %q: %w", tz, err)
	}

	cfg := &Config{
		Env:  env,
		Port: port,
		Logger: logger.Config{
			Env:        env,
			AppVersion: version,
			Level:      getEnv("LOG_LEVEL", "info"),
			Format:     getEnv("LOG_FORMAT", "local"),
		},
		Dnsmasq: dnsmasq.Config{
			BlocklistFile:  getEnv("DNSMASQ_BLOCKLIST_FILE", "/etc/router-manager/dnsmasq.blocklist.conf"),
			InitScript:     getEnv("DNSMASQ_INIT_SCRIPT", "/etc/init.d/dnsmasq"),
			DryRun:         dryRun,
			RestartTimeout: restartTimeout,
		},
		Reservation: reservation.Config{
			FilePath: getEnv("SSH_BOOT_RESERVATION_FILE", "/var/lib/router-manager/ssh_boot_reservation"),
		},
		SSHReservation: usecase.SSHReservationConfig{
			Location: location,
		},
	}

	if err := validateConfig(cfg); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getIntEnv(key string, fallback int) (int, error) {
	if s, exists := os.LookupEnv(key); exists {
		i, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("invalid value for environment variable %s: %q (expected integer): %w", key, s, err)
		}
		return i, nil
	}
	return fallback, nil
}

func getBoolEnv(key string, fallback bool) (bool, error) {
	if s, exists := os.LookupEnv(key); exists {
		b, err := strconv.ParseBool(s)
		if err != nil {
			return false, fmt.Errorf("invalid value for environment variable %s: %q (expected boolean): %w", key, s, err)
		}
		return b, nil
	}
	return fallback, nil
}

func getDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	if s, exists := os.LookupEnv(key); exists {
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("invalid value for environment variable %s: %q (expected duration): %w", key, s, err)
		}
		return d, nil
	}
	return fallback, nil
}

// validateConfig validates the configuration values
func validateConfig(cfg *Config) error {
	if cfg.Env != "local" && cfg.Env != "prod" {
		return fmt.Errorf("invalid environment: %s (must be 'local' or 'prod')", cfg.Env)
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return fmt.Errorf("invalid port: %d (must be 1-65535)", cfg.Port)
	}
	if cfg.Dnsmasq.BlocklistFile == "" {
		return errors.New("dnsmasq blocklist file cannot be empty")
	}
	if cfg.Dnsmasq.InitScript == "" {
		return errors.New("dnsmasq init script cannot be empty")
	}
	if cfg.Dnsmasq.RestartTimeout <= 0 {
		return fmt.Errorf("dnsmasq restart timeout must be positive, got: %v", cfg.Dnsmasq.RestartTimeout)
	}
	if cfg.Reservation.FilePath == "" {
		return errors.New("ssh boot reservation file cannot be empty")
	}
	return nil
}
