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

func TestDemoMode(t *testing.T) {
	// Demo mode must load successfully without any required env vars
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("AWS_HOST")
	os.Unsetenv("AWS_USER")
	os.Unsetenv("AWS_KEY_PATH")
	os.Setenv("DEMO_MODE", "true")
	defer os.Unsetenv("DEMO_MODE")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Demo mode should not require external credentials, got error: %v", err)
	}
	if !cfg.DemoMode {
		t.Error("Expected DemoMode to be true")
	}
	if cfg.DemoDataDir == "" {
		t.Error("Expected DemoDataDir to have a default value")
	}
	if cfg.DemoOutputDir == "" {
		t.Error("Expected DemoOutputDir to have a default value")
	}
}
