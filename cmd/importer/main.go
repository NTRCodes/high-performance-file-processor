package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/NTRCodes/high-performance-file-processor/internal/config"
	"github.com/NTRCodes/high-performance-file-processor/internal/importer"
	"github.com/NTRCodes/high-performance-file-processor/internal/server"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Initialize the file importer — demo mode requires no external services
	var fileImporter *importer.Importer
	if cfg.DemoMode {
		log.Println("DEMO MODE enabled — no SFTP, database, S3, or Metrics API required")
		log.Printf("  Input:  %s  (synthetic CSV files will be generated on first run)", cfg.DemoDataDir)
		log.Printf("  Output: %s  (stamped files and simulated S3 uploads land here)", cfg.DemoOutputDir)
		fileImporter, err = importer.NewDemo(cfg)
	} else {
		fileImporter, err = importer.New(cfg)
	}
	if err != nil {
		log.Fatalf("Failed to initialize importer: %v", err)
	}
	defer fileImporter.Close()

	// Start health check server for Kubernetes
	healthServer := server.NewHealthServer(fileImporter, cfg.HealthPort)
	go func() {
		log.Printf("🏥 Health server starting on port %d", cfg.HealthPort)
		if err := healthServer.Start(); err != nil {
			log.Printf("Health server error: %v", err)
		}
	}()

	// Set up graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("🛑 Shutdown signal received")
		cancel()
	}()

	// Main processing loop
	ticker := time.NewTicker(time.Duration(cfg.ProcessingIntervalMinutes) * time.Minute)
	defer ticker.Stop()

	log.Println("🚀 File importer started")
	log.Printf("📊 Processing interval: %d minutes", cfg.ProcessingIntervalMinutes)
	log.Printf("🎯 Max concurrent files: %d", cfg.MaxConcurrentFiles)

	// Run initial processing
	if err := fileImporter.ProcessFiles(ctx); err != nil {
		log.Printf("❌ Initial processing error: %v", err)
	}

	// Continue with scheduled processing
	for {
		select {
		case <-ctx.Done():
			log.Println("👋 Shutting down gracefully...")
			return
		case <-ticker.C:
			if err := fileImporter.ProcessFiles(ctx); err != nil {
				log.Printf("❌ Processing error: %v", err)
			}
		}
	}
}
