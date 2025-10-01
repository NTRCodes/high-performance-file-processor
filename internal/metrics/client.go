package metrics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// Client handles metrics reporting to the Metrics API
type Client struct {
	apiEndpoint string
	apiKey      string
	httpClient  *http.Client
	logger      *logrus.Logger
}

// ImportMetrics represents metrics for file import operations
type ImportMetrics struct {
	Timestamp       time.Time `json:"timestamp"`
	FilesProcessed  int       `json:"files_processed"`
	FilesInQueue    int       `json:"files_in_queue"`
	ProcessingTime  float64   `json:"processing_time_seconds"`
	Success         bool      `json:"success"`
	ErrorMessage    string    `json:"error_message,omitempty"`
	ServiceName     string    `json:"service_name"`
	
	// Performance breakdown
	StageTimes map[string]float64 `json:"stage_times,omitempty"`
	
	// Value metrics
	ValueMetrics *ValueMetrics `json:"value_metrics,omitempty"`
}

// ValueMetrics represents the business value of the import operation
type ValueMetrics struct {
	FilesProcessed     int     `json:"files_processed"`
	CostPerFile        float64 `json:"cost_per_file"`
	SavingsPerFile     float64 `json:"savings_per_file"`
	TotalValue         float64 `json:"total_value"`
	ProcessingRate     float64 `json:"processing_rate_files_per_hour"`
	PerformanceGain    float64 `json:"performance_gain_vs_baseline"`
}

// New creates a new metrics client
func New(apiEndpoint, apiKey string, logger *logrus.Logger) *Client {
	// Normalize the API endpoint to ensure it doesn't end with a slash
	apiEndpoint = strings.TrimSuffix(apiEndpoint, "/")

	return &Client{
		apiEndpoint: apiEndpoint,
		apiKey:      apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendMetrics sends metrics to the Metrics API
func (c *Client) SendMetrics(metrics *ImportMetrics) error {
	if c.apiEndpoint == "" {
		c.logger.Warn("⚠️ No metrics API endpoint configured, skipping metrics submission")
		return nil
	}

	// Add service name if not set
	if metrics.ServiceName == "" {
		metrics.ServiceName = "file-importer-go"
	}

	// Calculate value metrics
	if metrics.ValueMetrics == nil {
		metrics.ValueMetrics = c.calculateValueMetrics(metrics)
	}

	c.logger.WithFields(logrus.Fields{
		"files_processed": metrics.FilesProcessed,
		"processing_time": metrics.ProcessingTime,
		"success":         metrics.Success,
	}).Info("📊 Sending metrics to API")

	// Marshal metrics to JSON
	jsonData, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("failed to marshal metrics: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", c.apiEndpoint+"/metrics/performance", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send metrics: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("metrics API returned status %d", resp.StatusCode)
	}

	c.logger.WithField("status", resp.StatusCode).Info("✅ Metrics sent successfully")
	return nil
}

// calculateValueMetrics calculates the business value metrics
func (c *Client) calculateValueMetrics(metrics *ImportMetrics) *ValueMetrics {
	// Based on the baseline data from the Python version
	const (
		costPerFileManual    = 3.50  // Cost of manual processing per file
		costPerFileAutomated = 1.65  // Cost of automated processing per file
		baselineTimePerFile  = 109.86 // Baseline processing time in seconds
	)

	savingsPerFile := costPerFileManual - costPerFileAutomated
	totalValue := float64(metrics.FilesProcessed) * savingsPerFile

	// Calculate processing rate (files per hour)
	var processingRate float64
	if metrics.ProcessingTime > 0 {
		processingRate = float64(metrics.FilesProcessed) / (metrics.ProcessingTime / 3600)
	}

	// Calculate performance gain vs baseline
	var performanceGain float64
	if metrics.FilesProcessed > 0 && metrics.ProcessingTime > 0 {
		currentTimePerFile := metrics.ProcessingTime / float64(metrics.FilesProcessed)
		performanceGain = baselineTimePerFile / currentTimePerFile
	}

	return &ValueMetrics{
		FilesProcessed:     metrics.FilesProcessed,
		CostPerFile:        costPerFileAutomated,
		SavingsPerFile:     savingsPerFile,
		TotalValue:         totalValue,
		ProcessingRate:     processingRate,
		PerformanceGain:    performanceGain,
	}
}

// SendBatchMetrics sends metrics for a batch processing operation
func (c *Client) SendBatchMetrics(batchID string, totalFiles, processedFiles int, startTime time.Time, success bool, errorMsg string) error {
	metrics := &ImportMetrics{
		Timestamp:      startTime,
		FilesProcessed: processedFiles,
		FilesInQueue:   totalFiles,
		ProcessingTime: time.Since(startTime).Seconds(),
		Success:        success,
		ErrorMessage:   errorMsg,
		ServiceName:    "file-importer-go-batch",
	}

	return c.SendMetrics(metrics)
}

// CreateBatchJob creates a new batch job and returns the ID
func (c *Client) CreateBatchJob(jobName, toolUsed string, fileSizeMB *float64) (int, error) {
	if c.apiEndpoint == "" {
		c.logger.Warn("⚠️ No metrics API endpoint configured, skipping batch job creation")
		return 1, nil // Return default ID when no endpoint configured
	}

	batchJobReq := &BatchJobRequest{
		JobName:           jobName,
		ToolUsed:          toolUsed,
		CompletedAt:       nil, // Will be set when job completes
		TotalRecords:      nil, // Will be updated as we process
		SuccessfulRecords: nil, // Will be updated as we process
		FailedRecords:     0,   // Start with 0 failures
		Status:            "in_progress",
		FileSizeMB:        fileSizeMB,
	}

	c.logger.WithFields(logrus.Fields{
		"job_name":  jobName,
		"tool_used": toolUsed,
	}).Info("📊 Creating batch job")

	// Marshal request to JSON
	jsonData, err := json.Marshal(batchJobReq)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal batch job request: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", c.apiEndpoint+"/metrics/batch-jobs", bytes.NewBuffer(jsonData))
	if err != nil {
		return 0, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to create batch job: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("batch job API returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var response BatchJobResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return 0, fmt.Errorf("failed to decode batch job response: %w", err)
	}

	c.logger.WithField("batch_job_id", response.ID).Info("✅ Batch job created successfully")
	return response.ID, nil
}

// PerformanceMetrics represents the format expected by the performance API
type PerformanceMetrics struct {
	BatchJobID  int     `json:"batch_job_id"`
	MetricType  string  `json:"metric_type"`
	MetricValue float64 `json:"metric_value"`
	Unit        string  `json:"unit"`
}

// BatchJobRequest represents the request to create a batch job
type BatchJobRequest struct {
	JobName           string     `json:"job_name"`
	ToolUsed          string     `json:"tool_used"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	TotalRecords      *int       `json:"total_records,omitempty"`
	SuccessfulRecords *int       `json:"successful_records,omitempty"`
	FailedRecords     int        `json:"failed_records"`
	Status            string     `json:"status"`
	FileSizeMB        *float64   `json:"file_size_mb,omitempty"`
}

// BatchJobResponse represents the response from creating a batch job
type BatchJobResponse struct {
	ID int `json:"id"`
}

// SendFileMetrics sends metrics for individual file processing
func (c *Client) SendFileMetrics(batchJobID int, filename string, stageTimes map[string]float64, success bool, errorMsg string) error {
	var totalTime float64
	for _, duration := range stageTimes {
		totalTime += duration
	}

	// Convert to the format expected by the performance API
	performanceMetrics := &PerformanceMetrics{
		BatchJobID:  batchJobID,           // Use the provided batch job ID
		MetricType:  "file_processing",    // Metric type for file processing
		MetricValue: totalTime,            // Total processing time in seconds
		Unit:        "seconds",            // Unit for execution time
	}

	return c.sendPerformanceMetrics(performanceMetrics)
}

// sendPerformanceMetrics sends performance metrics in the format expected by the API
func (c *Client) sendPerformanceMetrics(metrics *PerformanceMetrics) error {
	if c.apiEndpoint == "" {
		c.logger.Warn("⚠️ No metrics API endpoint configured, skipping metrics submission")
		return nil
	}

	c.logger.WithFields(logrus.Fields{
		"batch_job_id":  metrics.BatchJobID,
		"metric_type":   metrics.MetricType,
		"metric_value":  metrics.MetricValue,
		"unit":          metrics.Unit,
		"api_endpoint":  c.apiEndpoint + "/metrics/performance",
		"has_api_key":   c.apiKey != "",
	}).Info("📊 Sending performance metrics to API")



	// Marshal metrics to JSON
	jsonData, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("failed to marshal performance metrics: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", c.apiEndpoint+"/metrics/performance", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send performance metrics: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Read response body for more details
		body, _ := io.ReadAll(resp.Body)
		c.logger.WithFields(logrus.Fields{
			"status":       resp.StatusCode,
			"body":         string(body),
			"api_endpoint": c.apiEndpoint + "/metrics/performance",
			"has_api_key":  c.apiKey != "",
		}).Warn("⚠️ Performance metrics API returned non-success status")

		// Handle specific error cases gracefully
		switch resp.StatusCode {
		case 401:
			c.logger.Warn("🔐 Metrics API authentication failed - check API key")
			return nil // Don't fail file processing for auth issues
		case 405:
			c.logger.Warn("🚫 Metrics API method not allowed - endpoint may be incorrect")
			return nil // Don't fail file processing for method issues
		case 500:
			c.logger.Warn("📊 Metrics API has database issues, but file processing continues")
			return nil // Don't fail file processing for server issues
		default:
			c.logger.WithField("status", resp.StatusCode).Warn("⚠️ Metrics API returned unexpected status")
			return nil // Don't fail file processing for any metrics issues
		}
	}

	c.logger.WithField("status", resp.StatusCode).Info("✅ Performance metrics sent successfully")
	return nil
}

// TestConnection tests the metrics API connection with a simple request
func (c *Client) TestConnection() error {
	if c.apiEndpoint == "" {
		c.logger.Info("📊 No metrics API endpoint configured")
		return nil
	}

	c.logger.WithFields(logrus.Fields{
		"endpoint":    c.apiEndpoint + "/metrics/performance",
		"has_api_key": c.apiKey != "",
	}).Info("🔍 Testing metrics API connection")

	// First create a test batch job
	batchJobID, err := c.CreateBatchJob("connection-test", "file-importer-go-test", nil)
	if err != nil {
		c.logger.WithError(err).Warn("⚠️ Failed to create test batch job")
		return err
	}

	// Create a simple test request
	testMetrics := &PerformanceMetrics{
		BatchJobID:  batchJobID,
		MetricType:  "connection_test",
		MetricValue: 1.0,
		Unit:        "seconds",
	}

	// Try to send the test metrics
	err = c.sendPerformanceMetrics(testMetrics)
	if err != nil {
		c.logger.WithError(err).Warn("⚠️ Metrics API connection test failed")
		return err
	}

	c.logger.Info("✅ Metrics API connection test successful")
	return nil
}

// Health checks if the metrics API is accessible
func (c *Client) Health() error {
	if c.apiEndpoint == "" {
		return nil // No endpoint configured, consider healthy
	}

	req, err := http.NewRequest("GET", c.apiEndpoint+"/health", nil)
	if err != nil {
		return fmt.Errorf("failed to create health check request: %w", err)
	}

	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("metrics API health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("metrics API health check returned status %d", resp.StatusCode)
	}

	return nil
}
