package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all configuration for the file importer
type Config struct {
	// Database configuration
	DatabaseURL string

	// SFTP configuration
	SFTPHost     string
	SFTPUser     string
	SFTPKeyPath  string
	SFTPTestDir  string

	// S3/DigitalOcean Spaces configuration
	S3Endpoint        string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3BucketName      string
	S3Region          string

	// Metrics API configuration
	MetricsAPIEndpoint string
	MetricsAPIKey      string

	// Processing configuration
	ProcessingIntervalMinutes int
	MaxConcurrentFiles        int
	ProcessingTimeoutMinutes  int

	// Server configuration
	HealthPort int

	// File paths
	TempDir     string
	OutfilesDir string

	// Demo mode - runs without any external services using synthetic local data
	DemoMode      bool
	DemoDataDir   string
	DemoOutputDir string
}

// Load reads configuration from environment variables
func Load() (*Config, error) {
	cfg := &Config{
		// Database
		DatabaseURL: getEnvOrDefault("DATABASE_URL", ""),

		// SFTP
		SFTPHost:    getEnvOrDefault("AWS_HOST", ""),
		SFTPUser:    getEnvOrDefault("AWS_USER", ""),
		SFTPKeyPath: getEnvOrDefault("AWS_KEY_PATH", ""),
		SFTPTestDir: getEnvOrDefault("SFTP_TEST_DIR", "test"),

		// S3/DigitalOcean Spaces
		S3Endpoint:        getEnvOrDefault("S3_ENDPOINT", ""),
		S3AccessKeyID:     getEnvOrDefault("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey: getEnvOrDefault("S3_SECRET_ACCESS_KEY", ""),
		S3BucketName:      getEnvOrDefault("S3_BUCKET_NAME", "srce-devspace"),
		S3Region:          getEnvOrDefault("S3_REGION", "us-east-1"),

		// Metrics API
		MetricsAPIEndpoint: getEnvOrDefault("METRICS_API_ENDPOINT", "http://24.144.84.159/"),
		MetricsAPIKey:      getEnvOrDefault("METRICS_API_KEY", ""),

		// Processing
		ProcessingIntervalMinutes: getEnvAsIntOrDefault("PROCESSING_INTERVAL_MINUTES", 5),
		MaxConcurrentFiles:        getEnvAsIntOrDefault("MAX_CONCURRENT_FILES", 5),
		ProcessingTimeoutMinutes:  getEnvAsIntOrDefault("PROCESSING_TIMEOUT_MINUTES", 4),

		// Server
		HealthPort: getEnvAsIntOrDefault("HEALTH_PORT", 8080),

		// File paths
		TempDir:     getEnvOrDefault("TEMP_DIR", os.TempDir()),
		OutfilesDir: getEnvOrDefault("OUTFILES_DIR", "outfiles"),

		// Demo mode
		DemoMode:      getEnvOrDefault("DEMO_MODE", "") == "true" || getEnvOrDefault("DEMO_MODE", "") == "1",
		DemoDataDir:   getEnvOrDefault("DEMO_DATA_DIR", "demo-data"),
		DemoOutputDir: getEnvOrDefault("DEMO_OUTPUT_DIR", "demo-output"),
	}

	// Validate required configuration
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return cfg, nil
}

// validate checks that all required configuration is present
func (c *Config) validate() error {
	// Demo mode requires no external services
	if c.DemoMode {
		return nil
	}

	required := map[string]string{
		"DATABASE_URL": c.DatabaseURL,
		"AWS_HOST":     c.SFTPHost,
		"AWS_USER":     c.SFTPUser,
		"AWS_KEY_PATH": c.SFTPKeyPath,
	}

	for key, value := range required {
		if value == "" {
			return fmt.Errorf("required environment variable %s is not set", key)
		}
	}

	return nil
}

// getEnvOrDefault returns the environment variable value or a default
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsIntOrDefault returns the environment variable as an integer or a default
func getEnvAsIntOrDefault(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
