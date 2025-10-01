package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
)

// HealthChecker interface for components that can report health status
type HealthChecker interface {
	Health() map[string]bool
	GetStats() (map[string]interface{}, error)
}

// HealthServer provides health check endpoints for Kubernetes
type HealthServer struct {
	checker HealthChecker
	port    int
	logger  *logrus.Logger
	server  *http.Server
}

// NewHealthServer creates a new health check server
func NewHealthServer(checker HealthChecker, port int) *HealthServer {
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)

	return &HealthServer{
		checker: checker,
		port:    port,
		logger:  logger,
	}
}

// Start starts the health check server
func (hs *HealthServer) Start() error {
	mux := http.NewServeMux()

	// Health check endpoint (for Kubernetes liveness probe)
	mux.HandleFunc("/health", hs.healthHandler)
	
	// Readiness check endpoint (for Kubernetes readiness probe)
	mux.HandleFunc("/ready", hs.readinessHandler)
	
	// Stats endpoint (for monitoring and debugging)
	mux.HandleFunc("/stats", hs.statsHandler)
	
	// Metrics endpoint (for Prometheus-style metrics)
	mux.HandleFunc("/metrics", hs.metricsHandler)

	hs.server = &http.Server{
		Addr:         fmt.Sprintf(":%d", hs.port),
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	hs.logger.WithField("port", hs.port).Info("🏥 Starting health server")
	return hs.server.ListenAndServe()
}

// Stop stops the health check server
func (hs *HealthServer) Stop() error {
	if hs.server != nil {
		return hs.server.Close()
	}
	return nil
}

// healthHandler handles the /health endpoint
func (hs *HealthServer) healthHandler(w http.ResponseWriter, r *http.Request) {
	health := hs.checker.Health()
	
	// Determine overall health status
	allHealthy := true
	for _, healthy := range health {
		if !healthy {
			allHealthy = false
			break
		}
	}

	response := map[string]interface{}{
		"status":    getStatusString(allHealthy),
		"timestamp": time.Now().UTC(),
		"checks":    health,
	}

	// Set appropriate HTTP status code
	statusCode := http.StatusOK
	if !allHealthy {
		statusCode = http.StatusServiceUnavailable
	}

	hs.writeJSONResponse(w, response, statusCode)
}

// readinessHandler handles the /ready endpoint
func (hs *HealthServer) readinessHandler(w http.ResponseWriter, r *http.Request) {
	health := hs.checker.Health()
	
	// For readiness, we might have different criteria than health
	// For now, use the same logic
	allReady := true
	for component, healthy := range health {
		// SFTP and database must be ready, but metrics API is optional
		if component != "metrics_api" && !healthy {
			allReady = false
			break
		}
	}

	response := map[string]interface{}{
		"status":    getStatusString(allReady),
		"timestamp": time.Now().UTC(),
		"checks":    health,
	}

	statusCode := http.StatusOK
	if !allReady {
		statusCode = http.StatusServiceUnavailable
	}

	hs.writeJSONResponse(w, response, statusCode)
}

// statsHandler handles the /stats endpoint
func (hs *HealthServer) statsHandler(w http.ResponseWriter, r *http.Request) {
	stats, err := hs.checker.GetStats()
	if err != nil {
		hs.logger.WithError(err).Error("Failed to get stats")
		http.Error(w, "Failed to get stats", http.StatusInternalServerError)
		return
	}

	health := hs.checker.Health()
	
	response := map[string]interface{}{
		"timestamp": time.Now().UTC(),
		"health":    health,
		"stats":     stats,
	}

	hs.writeJSONResponse(w, response, http.StatusOK)
}

// metricsHandler handles the /metrics endpoint (Prometheus-style)
func (hs *HealthServer) metricsHandler(w http.ResponseWriter, r *http.Request) {
	health := hs.checker.Health()
	stats, err := hs.checker.GetStats()
	if err != nil {
		hs.logger.WithError(err).Error("Failed to get stats for metrics")
		http.Error(w, "Failed to get metrics", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	
	// Write health metrics
	for component, healthy := range health {
		value := 0
		if healthy {
			value = 1
		}
		fmt.Fprintf(w, "file_importer_health{component=\"%s\"} %d\n", component, value)
	}

	// Write stats metrics
	if isProcessing, ok := stats["is_processing"].(bool); ok {
		value := 0
		if isProcessing {
			value = 1
		}
		fmt.Fprintf(w, "file_importer_processing %d\n", value)
	}

	if importCount, ok := stats["zzimport2_count"].(int); ok {
		fmt.Fprintf(w, "file_importer_import_records %d\n", importCount)
	}

	if memberCount, ok := stats["zzmember_base_count"].(int); ok {
		fmt.Fprintf(w, "file_importer_member_records %d\n", memberCount)
	}

	// Add timestamp
	fmt.Fprintf(w, "file_importer_last_check %d\n", time.Now().Unix())
}

// writeJSONResponse writes a JSON response
func (hs *HealthServer) writeJSONResponse(w http.ResponseWriter, data interface{}, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		hs.logger.WithError(err).Error("Failed to encode JSON response")
	}
}

// getStatusString returns a human-readable status string
func getStatusString(healthy bool) string {
	if healthy {
		return "healthy"
	}
	return "unhealthy"
}
