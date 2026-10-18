package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/tokane888/router-manager-go/pkg/db"
	"github.com/tokane888/router-manager-go/pkg/logger"
	"github.com/tokane888/router-manager-go/services/batch/internal/infrastructure/dns"
	"github.com/tokane888/router-manager-go/services/batch/internal/infrastructure/firewall"
	"github.com/tokane888/router-manager-go/services/batch/internal/usecase"
)

// Config represents the application configuration
type Config struct {
	Env        string
	Logger     logger.Config
	Database   db.Config
	DNS        dns.DNSConfig
	NFTables   firewall.NFTablesManagerConfig
	Processing usecase.ProcessingConfig
}

// NewConfig loads configuration from environment variables and defaults
// Priority: environment variables > defaults
// 本番環境ではprocdのinitスクリプトから環境変数を渡す
func NewConfig(version string) (*Config, error) {
	// Determine environment from environment variable
	env := getEnv("ENV", "local")

	maxConcurrency, err := getIntEnv("MAX_CONCURRENCY", 10)
	if err != nil {
		return nil, err
	}

	dnsTimeout, err := getDurationEnv("DNS_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}

	dnsRetryAttempts, err := getIntEnv("DNS_RETRY_ATTEMPTS", 3)
	if err != nil {
		return nil, err
	}

	nftablesDryRun, err := getBoolEnv("NFTABLES_DRY_RUN", true)
	if err != nil {
		return nil, err
	}

	nftablesTimeout, err := getDurationEnv("NFTABLES_COMMAND_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	domainTimeout, err := getDurationEnv("DOMAIN_TIMEOUT", 30*time.Second)
	if err != nil {
		return nil, err
	}

	maxDNSIterations, err := getIntEnv("MAX_DNS_ITERATIONS", 5)
	if err != nil {
		return nil, err
	}

	dnsRetryInterval, err := getDurationEnv("DNS_RETRY_INTERVAL", 60*time.Second)
	if err != nil {
		return nil, err
	}

	ipExpiryDuration, err := getDurationEnv("IP_EXPIRY_DURATION", 24*time.Hour)
	if err != nil {
		return nil, err
	}

	// Load configuration from environment variables
	logLevel := getEnv("LOG_LEVEL", "info")
	logFormat := getEnv("LOG_FORMAT", "local")

	cfg := &Config{
		Env: env,
		Logger: logger.Config{
			Env:        env,
			AppVersion: version,
			Level:      logLevel,
			Format:     logFormat,
		},
		DNS: dns.DNSConfig{
			Timeout:       dnsTimeout,
			RetryAttempts: dnsRetryAttempts,
			Server:        getEnv("DNS_SERVER", "8.8.8.8"),
		},
		NFTables: firewall.NFTablesManagerConfig{
			DryRun:         nftablesDryRun,
			CommandTimeout: nftablesTimeout,
			Family:         getEnv("NFTABLES_FAMILY", "inet"),
			Table:          getEnv("NFTABLES_TABLE", "router_manager"),
			Chain:          getEnv("NFTABLES_CHAIN", "forward"),
			Set:            getEnv("NFTABLES_SET", "blocked_ipv4"),
		},
		Processing: usecase.ProcessingConfig{
			MaxConcurrency:   maxConcurrency,
			DomainTimeout:    domainTimeout,
			MaxDNSIterations: maxDNSIterations,
			DNSRetryInterval: dnsRetryInterval,
			IPExpiryDuration: ipExpiryDuration,
		},
		Database: db.Config{
			Path: getEnv("DB_PATH", "/etc/router-manager/router-manager.db"),
		},
	}

	// Validate configuration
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
	// Validate environment
	if cfg.Env != "local" && cfg.Env != "prod" {
		return fmt.Errorf("invalid environment: %s (must be 'local' or 'prod')", cfg.Env)
	}

	// Validate log level
	validLogLevels := map[string]bool{
		"debug": true, "info": true, "warn": true, "error": true,
	}
	if !validLogLevels[cfg.Logger.Level] {
		return fmt.Errorf("invalid log level: %s (must be debug, info, warn, or error)", cfg.Logger.Level)
	}

	// Validate log format
	if cfg.Logger.Format != "local" && cfg.Logger.Format != "cloud" {
		return fmt.Errorf("invalid log format: %s (must be 'local' or 'cloud')", cfg.Logger.Format)
	}

	// Validate processing configuration
	if cfg.Processing.MaxConcurrency <= 0 {
		return fmt.Errorf("max concurrency must be positive, got: %d", cfg.Processing.MaxConcurrency)
	}
	if cfg.Processing.MaxConcurrency > 100 {
		return fmt.Errorf("max concurrency too high: %d (maximum: 100)", cfg.Processing.MaxConcurrency)
	}

	// Validate DNS configuration
	if cfg.DNS.Timeout <= 0 {
		return fmt.Errorf("DNS timeout must be positive, got: %v", cfg.DNS.Timeout)
	}
	if cfg.DNS.RetryAttempts < 0 {
		return fmt.Errorf("DNS retry attempts cannot be negative, got: %d", cfg.DNS.RetryAttempts)
	}
	if cfg.DNS.RetryAttempts > 10 {
		return fmt.Errorf("DNS retry attempts too high: %d (maximum: 10)", cfg.DNS.RetryAttempts)
	}

	// Validate nftables configuration
	if cfg.NFTables.CommandTimeout <= 0 {
		return fmt.Errorf("nftables command timeout must be positive, got: %v", cfg.NFTables.CommandTimeout)
	}
	// ipv4_addr型のsetを使用するため、ip/inetのみ対応
	if cfg.NFTables.Family != "ip" && cfg.NFTables.Family != "inet" {
		return fmt.Errorf("invalid nftables family: %s (must be 'ip' or 'inet')", cfg.NFTables.Family)
	}
	if cfg.NFTables.Table == "" {
		return errors.New("nftables table cannot be empty")
	}
	if cfg.NFTables.Chain == "" {
		return errors.New("nftables chain cannot be empty")
	}
	if cfg.NFTables.Set == "" {
		return errors.New("nftables set cannot be empty")
	}

	// Validate database configuration
	if cfg.Database.Path == "" {
		return errors.New("database path cannot be empty")
	}

	// Validate domain timeout
	if cfg.Processing.DomainTimeout <= 0 {
		return fmt.Errorf("domain timeout must be positive, got: %v", cfg.Processing.DomainTimeout)
	}

	// Validate DNS retry interval
	if cfg.Processing.DNSRetryInterval <= 0 {
		return fmt.Errorf("DNS retry interval must be positive, got: %v", cfg.Processing.DNSRetryInterval)
	}

	// Validate IP expiry duration
	if cfg.Processing.IPExpiryDuration <= 0 {
		return fmt.Errorf("IP expiry duration must be positive, got: %v", cfg.Processing.IPExpiryDuration)
	}

	return nil
}
