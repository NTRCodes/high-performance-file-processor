package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/NTRCodes/high-performance-file-processor/internal/config"
	"github.com/NTRCodes/high-performance-file-processor/internal/database"
	"github.com/NTRCodes/high-performance-file-processor/internal/metrics"
	"github.com/NTRCodes/high-performance-file-processor/internal/s3"
	"github.com/NTRCodes/high-performance-file-processor/internal/sftp"
	"github.com/NTRCodes/high-performance-file-processor/internal/stamper"

	"github.com/sirupsen/logrus"
)

// sftpClientIface defines the SFTP operations used by the importer.
type sftpClientIface interface {
	ListFiles() ([]os.FileInfo, error)
	DownloadFile(remoteFile, localPath string) error
	RemoveFile(filename string) error
	Reconnect() error
	Health() error
	Close() error
}

// s3ClientIface defines the S3 operations used by the importer.
type s3ClientIface interface {
	UploadFile(localPath, s3Key string) error
	Health() error
}

// dbClientIface defines the database operations used by the importer.
type dbClientIface interface {
	ImportCopy(filePath string) error
	BatchImportUpsert(batchSize int) error
	GetImportStats() (map[string]interface{}, error)
	Health() error
	Close() error
}

// metricsClientIface defines the metrics operations used by the importer.
type metricsClientIface interface {
	SendBatchMetrics(batchID string, totalFiles, processedFiles int, startTime time.Time, success bool, errorMsg string) error
	SendFileMetrics(batchJobID int, filename string, stageTimes map[string]float64, success bool, errorMsg string) error
	Health() error
}

// Importer handles the main file import operations
type Importer struct {
	config        *config.Config
	logger        *logrus.Logger
	sftpClient    sftpClientIface
	s3Client      s3ClientIface
	dbClient      dbClientIface
	metricsClient metricsClientIface
	stamper       *stamper.Stamper
	mu            sync.RWMutex
	isProcessing  bool
}

// New creates a new file importer
func New(cfg *config.Config) (*Importer, error) {
	// Initialize logger
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.JSONFormatter{})

	// Initialize SFTP client
	sftpConfig := &sftp.Config{
		Host:     cfg.SFTPHost,
		User:     cfg.SFTPUser,
		KeyPath:  cfg.SFTPKeyPath,
		TestDir:  cfg.SFTPTestDir,
		Timeout:  30 * time.Second,
	}
	sftpClient, err := sftp.New(sftpConfig, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize SFTP client: %w", err)
	}

	// Initialize S3 client
	s3Config := &s3.Config{
		Endpoint:        cfg.S3Endpoint,
		AccessKeyID:     cfg.S3AccessKeyID,
		SecretAccessKey: cfg.S3SecretAccessKey,
		BucketName:      cfg.S3BucketName,
		Region:          cfg.S3Region,
	}
	s3Client, err := s3.New(s3Config, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize S3 client: %w", err)
	}

	// Initialize database client
	dbClient, err := database.New(cfg.DatabaseURL, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database client: %w", err)
	}

	// Initialize metrics client
	metricsClient := metrics.New(cfg.MetricsAPIEndpoint, cfg.MetricsAPIKey, logger)

	// Initialize stamper
	stamperClient := stamper.New(logger)

	// Create output directories
	if err := os.MkdirAll(cfg.OutfilesDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create outfiles directory: %w", err)
	}

	logger.Info("✅ File importer initialized successfully")

	return &Importer{
		config:        cfg,
		logger:        logger,
		sftpClient:    sftpClient,
		s3Client:      s3Client,
		dbClient:      dbClient,
		metricsClient: metricsClient,
		stamper:       stamperClient,
	}, nil
}

// Close closes all client connections
func (i *Importer) Close() error {
	var errs []error

	if err := i.sftpClient.Close(); err != nil {
		errs = append(errs, err)
	}

	if err := i.dbClient.Close(); err != nil {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors closing clients: %v", errs)
	}

	return nil
}

// isSFTPConnectionError checks if an error is related to SFTP connection issues
func (i *Importer) isSFTPConnectionError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "connection lost") ||
		strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "no connection") ||
		strings.Contains(errStr, "connection closed")
}

// executeWithSFTPRetry executes an SFTP operation with automatic retry on connection failure
func (i *Importer) executeWithSFTPRetry(operation func() error) error {
	err := operation()
	if err != nil && i.isSFTPConnectionError(err) {
		i.logger.WithError(err).Warn("⚠️ SFTP connection error detected, attempting reconnection")

		if reconnectErr := i.sftpClient.Reconnect(); reconnectErr != nil {
			return fmt.Errorf("operation failed and SFTP reconnection failed: %w", reconnectErr)
		}

		// Retry the operation once after successful reconnection
		i.logger.Info("🔄 Retrying SFTP operation after reconnection")
		return operation()
	}
	return err
}

// ProcessFiles processes all available files from SFTP
func (i *Importer) ProcessFiles(ctx context.Context) error {
	i.mu.Lock()
	if i.isProcessing {
		i.mu.Unlock()
		i.logger.Info("📋 Processing already in progress, skipping")
		return nil
	}
	i.isProcessing = true
	i.mu.Unlock()

	defer func() {
		i.mu.Lock()
		i.isProcessing = false
		i.mu.Unlock()
	}()

	startTime := time.Now()
	i.logger.Info("🔍 Starting file processing batch")

	// Get list of files from SFTP with retry
	var files []os.FileInfo
	err := i.executeWithSFTPRetry(func() error {
		var listErr error
		files, listErr = i.sftpClient.ListFiles()
		return listErr
	})
	if err != nil {
		return fmt.Errorf("failed to list SFTP files: %w", err)
	}

	if len(files) == 0 {
		i.logger.Info("ℹ️ No files to process")
		// Send metrics for empty batch
		i.metricsClient.SendBatchMetrics("empty-batch", 0, 0, startTime, true, "")
		return nil
	}

	// Sort files by modification time (oldest first)
	sort.Slice(files, func(i, j int) bool {
		return files[i].ModTime().Before(files[j].ModTime())
	})

	// Limit number of files to process
	maxFiles := i.config.MaxConcurrentFiles
	if len(files) > maxFiles {
		files = files[:maxFiles]
	}

	i.logger.WithFields(logrus.Fields{
		"total_files":   len(files),
		"max_concurrent": maxFiles,
	}).Info("📊 Files ready for processing")

	// Process files concurrently
	processedCount, err := i.processFilesConcurrently(ctx, files)

	// Send batch metrics
	success := err == nil
	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}

	batchID := fmt.Sprintf("batch-%s", startTime.Format("20060102-150405"))
	if metricsErr := i.metricsClient.SendBatchMetrics(batchID, len(files), processedCount, startTime, success, errorMsg); metricsErr != nil {
		i.logger.WithError(metricsErr).Warn("⚠️ Failed to send batch metrics")
	}

	duration := time.Since(startTime)

	// Calculate performance metrics
	avgTimePerFile := 0.0
	if processedCount > 0 {
		avgTimePerFile = duration.Seconds() / float64(processedCount)
	}

	// Calculate estimated improvement (baseline was ~107 seconds per file)
	baselineTimePerFile := 107.0 // seconds
	improvementFactor := 0.0
	if avgTimePerFile > 0 {
		improvementFactor = baselineTimePerFile / avgTimePerFile
	}

	i.logger.WithFields(logrus.Fields{
		"processed":              processedCount,
		"total":                  len(files),
		"duration":               duration,
		"avg_time_per_file_sec":  avgTimePerFile,
		"baseline_time_per_file": baselineTimePerFile,
		"improvement_factor":     improvementFactor,
		"optimization_enabled":   "batch_upsert_and_copy",
		"success":   success,
	}).Info("🎉 File processing batch completed")

	return err
}

// processFilesConcurrently processes multiple files concurrently
func (i *Importer) processFilesConcurrently(ctx context.Context, files []os.FileInfo) (int, error) {
	// Create a semaphore to limit concurrent processing
	semaphore := make(chan struct{}, i.config.MaxConcurrentFiles)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var processedCount int
	var firstError error

	for _, file := range files {
		// Check context cancellation
		select {
		case <-ctx.Done():
			return processedCount, ctx.Err()
		default:
		}

		wg.Add(1)
		go func(filename string) {
			defer wg.Done()

			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			// Process the file
			if err := i.processFile(ctx, filename); err != nil {
				i.logger.WithError(err).WithField("file", filename).Error("❌ Failed to process file")
				
				mu.Lock()
				if firstError == nil {
					firstError = err
				}
				mu.Unlock()
			} else {
				mu.Lock()
				processedCount++
				mu.Unlock()
				
				i.logger.WithField("file", filename).Info("✅ File processed successfully")
			}
		}(file.Name())
	}

	// Wait for all goroutines to complete
	wg.Wait()

	return processedCount, firstError
}

// processFile processes a single file through the complete pipeline
func (i *Importer) processFile(ctx context.Context, filename string) error {
	stageTimes := make(map[string]float64)
	
	i.logger.WithField("file", filename).Info("🔄 Processing file")

	// Stage 1: Download from SFTP with retry
	stageStart := time.Now()
	localPath := filepath.Join(i.config.TempDir, filename)
	err := i.executeWithSFTPRetry(func() error {
		return i.sftpClient.DownloadFile(filename, localPath)
	})
	if err != nil {
		return fmt.Errorf("SFTP download failed: %w", err)
	}
	defer os.Remove(localPath) // Clean up temp file
	stageTimes["sftp_download"] = time.Since(stageStart).Seconds()

	// Stage 2: Stamp the file
	stageStart = time.Now()
	stampedPath, err := i.stamper.StampFile(localPath, i.config.OutfilesDir)
	if err != nil {
		return fmt.Errorf("file stamping failed: %w", err)
	}
	defer os.Remove(stampedPath) // Clean up stamped file
	stageTimes["file_stamping"] = time.Since(stageStart).Seconds()

	// Stage 3: Upload to S3
	stageStart = time.Now()
	s3Key := fmt.Sprintf("import/%s", filename)
	if err := i.s3Client.UploadFile(stampedPath, s3Key); err != nil {
		return fmt.Errorf("S3 upload failed: %w", err)
	}
	stageTimes["s3_upload"] = time.Since(stageStart).Seconds()

	// Stage 4: Import to database using optimized COPY
	stageStart = time.Now()
	if err := i.dbClient.ImportCopy(stampedPath); err != nil {
		return fmt.Errorf("database import failed: %w", err)
	}
	stageTimes["database_import"] = time.Since(stageStart).Seconds()

	// Stage 5: Optimized batch upsert operation (replaces slow stored procedure)
	stageStart = time.Now()
	batchSize := 1000 // Configurable batch size for optimal performance
	if err := i.dbClient.BatchImportUpsert(batchSize); err != nil {
		return fmt.Errorf("optimized database upsert failed: %w", err)
	}
	stageTimes["database_upsert"] = time.Since(stageStart).Seconds()

	// Stage 6: Remove from SFTP with retry
	stageStart = time.Now()
	err = i.executeWithSFTPRetry(func() error {
		return i.sftpClient.RemoveFile(filename)
	})
	if err != nil {
		i.logger.WithError(err).WithField("file", filename).Warn("⚠️ Failed to remove file from SFTP")
		// Don't fail the entire operation for this
	}
	stageTimes["sftp_cleanup"] = time.Since(stageStart).Seconds()

	// Calculate total processing time and log performance metrics
	totalTime := 0.0
	for _, duration := range stageTimes {
		totalTime += duration
	}

	// Log detailed performance breakdown
	i.logger.WithFields(logrus.Fields{
		"file":                filename,
		"total_time_seconds":  totalTime,
		"sftp_download_sec":   stageTimes["sftp_download"],
		"file_stamping_sec":   stageTimes["file_stamping"],
		"s3_upload_sec":       stageTimes["s3_upload"],
		"database_import_sec": stageTimes["database_import"],
		"database_upsert_sec": stageTimes["database_upsert"],
		"sftp_cleanup_sec":    stageTimes["sftp_cleanup"],
		"optimization":        "batch_upsert_enabled",
	}).Info("📊 File processing performance metrics")

	// Send individual file metrics
	// Use batch job ID 1 for individual file processing (not a batch operation)
	if err := i.metricsClient.SendFileMetrics(1, filename, stageTimes, true, ""); err != nil {
		i.logger.WithError(err).Warn("⚠️ Failed to send file metrics")
	}

	return nil
}

// Health returns the health status of all components
func (i *Importer) Health() map[string]bool {
	health := make(map[string]bool)

	// Check SFTP health
	health["sftp"] = i.sftpClient.Health() == nil

	// Check S3 health
	health["s3"] = i.s3Client.Health() == nil

	// Check database health
	health["database"] = i.dbClient.Health() == nil

	// Check metrics API health
	health["metrics_api"] = i.metricsClient.Health() == nil

	return health
}

// GetStats returns current statistics
func (i *Importer) GetStats() (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Get database stats
	dbStats, err := i.dbClient.GetImportStats()
	if err != nil {
		return nil, fmt.Errorf("failed to get database stats: %w", err)
	}

	for key, value := range dbStats {
		stats[key] = value
	}

	// Add processing status
	i.mu.RLock()
	stats["is_processing"] = i.isProcessing
	i.mu.RUnlock()

	return stats, nil
}
