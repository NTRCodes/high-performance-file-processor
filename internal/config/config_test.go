package config

import (
	"os"
	"testing"
)

func TestLoad(t *testing.T) {
	// Set required environment variables for testing
	os.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	os.Setenv("AWS_HOST", "test-host")
	os.Setenv("AWS_USER", "test-user")
	os.Setenv("AWS_KEY_PATH", "/test/key")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if cfg.DatabaseURL != "postgres://test:test@localhost:5432/test" {
		t.Errorf("Expected database URL to be set correctly")
	}

	if cfg.SFTPHost != "test-host" {
		t.Errorf("Expected SFTP host to be set correctly")
	}

	if cfg.ProcessingIntervalMinutes != 5 {
		t.Errorf("Expected default processing interval to be 5 minutes")
	}

	if cfg.MaxConcurrentFiles != 5 {
		t.Errorf("Expected default max concurrent files to be 5")
	}

	// Clean up
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("AWS_HOST")
	os.Unsetenv("AWS_USER")
	os.Unsetenv("AWS_KEY_PATH")
}

func TestValidation(t *testing.T) {
	// Test missing required config
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("AWS_HOST")
	os.Unsetenv("AWS_USER")
	os.Unsetenv("AWS_KEY_PATH")

	_, err := Load()
	if err == nil {
		t.Error("Expected validation error for missing required config")
	}
}
