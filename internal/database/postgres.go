package database

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

// Client represents a PostgreSQL database client with connection pooling
type Client struct {
	db          *sql.DB
	logger      *logrus.Logger
	databaseURL string
}

// New creates a new database client with connection pooling
func New(databaseURL string, logger *logrus.Logger) (*Client, error) {
	logger.Info("🔄 Establishing database connection...")

	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Start with conservative connection pool settings for initial deployment
	db.SetMaxOpenConns(10)                 // Conservative for initial testing
	db.SetMaxIdleConns(5)                  // Conservative idle connections
	db.SetConnMaxLifetime(5 * time.Minute) // Standard lifetime
	db.SetConnMaxIdleTime(1 * time.Minute) // Standard idle time

	// Test the connection with shorter timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	logger.Info("🔄 Testing database connection...")
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		logger.WithError(err).Error("❌ Database ping failed")
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	logger.Info("✅ Database connection established with connection pooling")

	return &Client{
		db:          db,
		logger:      logger,
		databaseURL: databaseURL,
	}, nil
}

// Close closes the database connection
func (c *Client) Close() error {
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

// reconnectWithRetry attempts to reconnect to the database with exponential backoff
func (c *Client) reconnectWithRetry(maxRetries int) error {
	c.logger.Warn("🔄 Database connection lost, attempting to reconnect...")

	for attempt := 1; attempt <= maxRetries; attempt++ {
		c.logger.WithField("attempt", attempt).Info("🔄 Reconnection attempt")

		// Close existing connection if it exists
		if c.db != nil {
			c.db.Close()
		}

		// Create new connection
		db, err := sql.Open("postgres", c.databaseURL)
		if err != nil {
			c.logger.WithError(err).WithField("attempt", attempt).Warn("❌ Failed to open database connection")
		} else {
			// Configure connection pool
			db.SetMaxOpenConns(10)
			db.SetMaxIdleConns(5)
			db.SetConnMaxLifetime(5 * time.Minute)
			db.SetConnMaxIdleTime(1 * time.Minute)

			// Test the connection
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := db.PingContext(ctx); err == nil {
				cancel()
				c.db = db
				c.logger.Info("✅ Database reconnection successful")
				return nil
			}
			cancel()
			db.Close()
			c.logger.WithError(err).WithField("attempt", attempt).Warn("❌ Database ping failed")
		}

		// Exponential backoff: 2^attempt seconds, max 60 seconds
		waitTime := time.Duration(1<<uint(attempt-1)) * time.Second
		if waitTime > 60*time.Second {
			waitTime = 60 * time.Second
		}

		if attempt < maxRetries {
			c.logger.WithField("wait_seconds", waitTime.Seconds()).Info("⏳ Waiting before retry")
			time.Sleep(waitTime)
		}
	}

	return fmt.Errorf("failed to reconnect after %d attempts", maxRetries)
}

// executeWithRetry executes a database operation with automatic retry on connection failure
func (c *Client) executeWithRetry(operation func() error) error {
	err := operation()
	if err != nil && isConnectionError(err) {
		c.logger.WithError(err).Warn("⚠️ Database connection error detected, attempting reconnection")

		if reconnectErr := c.reconnectWithRetry(3); reconnectErr != nil {
			return fmt.Errorf("operation failed and reconnection failed: %w", reconnectErr)
		}

		// Retry the operation once after successful reconnection
		c.logger.Info("🔄 Retrying operation after reconnection")
		return operation()
	}
	return err
}

// isConnectionError checks if an error is related to connection issues
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "connection lost") ||
		strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "no connection") ||
		strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "connection closed")
}

// Health checks if the database connection is healthy
func (c *Client) Health() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	return c.db.PingContext(ctx)
}

// ImportCopy performs a PostgreSQL COPY operation to import CSV data to zzimport2 table
// This replicates the exact Python functionality: COPY zzimport2 FROM stdin DELIMITER ',' CSV;
func (c *Client) ImportCopy(filePath string) error {
	return c.executeWithRetry(func() error {
		return c.importCopyInternal(filePath)
	})
}

// importCopyInternal performs the actual import copy operation
func (c *Client) importCopyInternal(filePath string) error {
	startTime := time.Now()
	c.logger.WithField("file", filePath).Info("🔄 Starting database COPY operation")

	// Open the file
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", filePath, err)
	}
	defer file.Close()

	// Check file size to determine appropriate timeout
	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}

	// Calculate timeout based on file size
	// For large files (>100MB): 1 minute per 5MB, minimum 5 minutes, max 60 minutes
	// For small files (<100MB): 1 minute per 10MB, minimum 2 minutes, max 30 minutes
	fileSizeMB := float64(fileInfo.Size()) / (1024 * 1024)
	var timeoutMinutes int

	if fileSizeMB > 100 {
		// Large files need more time - 1 min per 5MB
		timeoutMinutes = int(fileSizeMB/5) + 5
		if timeoutMinutes > 60 {
			timeoutMinutes = 60
		}
	} else {
		// Small files - 1 min per 10MB
		timeoutMinutes = int(fileSizeMB/10) + 2
		if timeoutMinutes > 30 {
			timeoutMinutes = 30
		}
	}

	c.logger.WithFields(logrus.Fields{
		"file_size_mb":     fileSizeMB,
		"timeout_minutes":  timeoutMinutes,
	}).Info("📏 Calculated timeout for file size")

	// Use a context with dynamic timeout based on file size
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMinutes)*time.Minute)
	defer cancel()

	// Begin transaction with context
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Track transaction state to avoid double rollback/commit errors
	committed := false
	defer func() {
		if !committed {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				c.logger.WithError(rollbackErr).Debug("Transaction already closed or rolled back")
			}
		}
	}()

	// Execute batch inserts directly (simpler and more reliable than COPY)
	if err := c.executeCopyFromFile(tx, filePath); err != nil {
		return fmt.Errorf("batch insert operation failed: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	committed = true

	duration := time.Since(startTime)
	c.logger.WithFields(logrus.Fields{
		"file":     filePath,
		"duration": duration,
	}).Info("✅ Database COPY operation completed")

	return nil
}

// executeCopyFromFile performs the actual COPY operation using a simpler approach
func (c *Client) executeCopyFromFile(tx *sql.Tx, filePath string) error {
	// Read the file content
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Count lines for logging
	scanner := bufio.NewScanner(file)
	lineCount := 0

	// Reset file pointer
	file.Seek(0, 0)

	// Use batch INSERT approach which is much faster than the stored procedure
	// This provides excellent performance while being more reliable than raw COPY
	batchSize := 1000
	batch := make([]string, 0, batchSize)

	scanner = bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		batch = append(batch, line)
		lineCount++

		// Process batch when it's full
		if len(batch) >= batchSize {
			if err := c.insertBatch(tx, batch); err != nil {
				return fmt.Errorf("failed to insert batch: %w", err)
			}
			batch = batch[:0] // Reset batch
		}
	}

	// Process remaining records
	if len(batch) > 0 {
		if err := c.insertBatch(tx, batch); err != nil {
			return fmt.Errorf("failed to insert final batch: %w", err)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading file: %w", err)
	}

	c.logger.WithField("lines", lineCount).Info("📊 COPY operation processed records")
	return nil
}

// ImportUpsert executes the import_upsert2 stored procedure
// This is the main performance bottleneck we're trying to optimize
func (c *Client) ImportUpsert() error {
	startTime := time.Now()
	c.logger.Info("🔄 Starting database upsert operation")

	// Use a longer timeout for upsert operations (up to 30 minutes for large datasets)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Track transaction state
	committed := false
	defer func() {
		if !committed {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				c.logger.WithError(rollbackErr).Debug("Transaction already closed or rolled back")
			}
		}
	}()

	// Execute the stored procedure
	_, err = tx.ExecContext(ctx, "CALL import_upsert2()")
	if err != nil {
		return fmt.Errorf("failed to execute import_upsert2: %w", err)
	}

	// Commit the transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit upsert transaction: %w", err)
	}
	committed = true

	duration := time.Since(startTime)
	c.logger.WithField("duration", duration).Info("✅ Database upsert operation completed")

	return nil
}

// BatchImportUpsert performs optimized batch upsert operations
// This replaces the slow import_upsert2() stored procedure with direct SQL operations
func (c *Client) BatchImportUpsert(batchSize int) error {
	return c.executeWithRetry(func() error {
		return c.batchImportUpsertInternal(batchSize)
	})
}

// batchImportUpsertInternal performs the actual batch import upsert operation
func (c *Client) batchImportUpsertInternal(batchSize int) error {
	startTime := time.Now()
	c.logger.WithField("batch_size", batchSize).Info("🚀 Starting optimized batch upsert operation")

	// Begin transaction
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Get the latest stamp from zzimport2 to process only the most recent data
	// Since stamp is stored as varchar, we need to scan it as string first
	var latestStampStr string
	err = tx.QueryRowContext(ctx, "SELECT MAX(stamp) FROM zzimport2").Scan(&latestStampStr)
	if err != nil {
		return fmt.Errorf("failed to get latest stamp: %w", err)
	}

	c.logger.WithField("latest_stamp", latestStampStr).Info("📊 Processing records with latest stamp")

	// Use the optimized upsert query that replicates the stored procedure logic
	// but with better performance through direct SQL execution
	// Handle empty date fields by converting them to NULL
	upsertSQL := `
		INSERT INTO zzmember_base (
			ssn, ubcid, first_name, middle_name, last_name,
			address_1, address_2, city, state, zip,
			phone1, phone2, email, local, prev_local,
			dues, status, class, craft, dob,
			ethnicity, paid_thru, gender, citizen,
			init_date, init_due_amt, init_pay_amt, ind_date,
			credit_bal, curr_bal, supp, clic,
			magazine, tax_sched, payroll_ded, emp_num,
			poll_dist, delegate, lang, party, veteran, stamp
		)
		SELECT DISTINCT
			ssn, ubcid, first_name, middle_name, last_name,
			address_1, address_2, city, state, zip,
			phone1, phone2, email,
			CASE
				WHEN local = '' THEN NULL
				WHEN local ~ '^[0-9]+$' THEN local::int
				ELSE NULL
			END,
			prev_local,
			dues, status, class, craft,
			CASE
				WHEN dob = '' THEN NULL
				WHEN dob ~ '^[0-9]{8}$' THEN dob::date
				ELSE NULL
			END,
			ethnicity,
			CASE
				WHEN paid_thru = '' THEN NULL
				WHEN paid_thru ~ '^[0-9]{8}$' THEN paid_thru::date
				ELSE NULL
			END,
			gender, citizen,
			CASE
				WHEN init_date = '' THEN NULL
				WHEN init_date ~ '^[0-9]{8}$' THEN init_date::date
				ELSE NULL
			END,
			CASE
				WHEN init_due_amt = '' THEN NULL
				WHEN init_due_amt ~ '^[0-9]+\.?[0-9]*$' THEN init_due_amt::money
				ELSE NULL
			END,
			CASE
				WHEN init_pay_amt = '' THEN NULL
				WHEN init_pay_amt ~ '^[0-9]+\.?[0-9]*$' THEN init_pay_amt::money
				ELSE NULL
			END,
			CASE
				WHEN ind_date = '' THEN NULL
				WHEN ind_date ~ '^[0-9]{8}$' THEN ind_date::date
				ELSE NULL
			END,
			CASE
				WHEN credit_bal = '' THEN NULL
				WHEN credit_bal ~ '^[0-9]+\.?[0-9]*$' THEN credit_bal::money
				ELSE NULL
			END,
			CASE
				WHEN curr_bal = '' THEN NULL
				WHEN curr_bal ~ '^[0-9]+\.?[0-9]*$' THEN curr_bal::money
				ELSE NULL
			END,
			supp, clic,
			magazine, tax_sched, payroll_ded, emp_num,
			poll_dist, delegate, lang, party, veteran, stamp::timestamp
		FROM zzimport2
		WHERE stamp = $1
		ON CONFLICT (ubcid) DO UPDATE SET
			ssn = EXCLUDED.ssn,
			first_name = EXCLUDED.first_name,
			middle_name = EXCLUDED.middle_name,
			last_name = EXCLUDED.last_name,
			address_1 = EXCLUDED.address_1,
			address_2 = EXCLUDED.address_2,
			city = EXCLUDED.city,
			state = EXCLUDED.state,
			zip = EXCLUDED.zip,
			phone1 = EXCLUDED.phone1,
			phone2 = EXCLUDED.phone2,
			email = EXCLUDED.email,
			local = EXCLUDED.local,
			prev_local = EXCLUDED.prev_local,
			dues = EXCLUDED.dues,
			status = EXCLUDED.status,
			class = EXCLUDED.class,
			craft = EXCLUDED.craft,
			dob = EXCLUDED.dob,
			ethnicity = EXCLUDED.ethnicity,
			paid_thru = EXCLUDED.paid_thru,
			gender = EXCLUDED.gender,
			citizen = EXCLUDED.citizen,
			init_date = EXCLUDED.init_date,
			init_due_amt = EXCLUDED.init_due_amt,
			init_pay_amt = EXCLUDED.init_pay_amt,
			ind_date = EXCLUDED.ind_date,
			credit_bal = EXCLUDED.credit_bal,
			curr_bal = EXCLUDED.curr_bal,
			supp = EXCLUDED.supp,
			clic = EXCLUDED.clic,
			magazine = EXCLUDED.magazine,
			tax_sched = EXCLUDED.tax_sched,
			payroll_ded = EXCLUDED.payroll_ded,
			emp_num = EXCLUDED.emp_num,
			poll_dist = EXCLUDED.poll_dist,
			delegate = EXCLUDED.delegate,
			lang = EXCLUDED.lang,
			party = EXCLUDED.party,
			veteran = EXCLUDED.veteran,
			stamp = EXCLUDED.stamp
	`

	// Execute the optimized upsert
	result, err := tx.ExecContext(ctx, upsertSQL, latestStampStr)
	if err != nil {
		return fmt.Errorf("failed to execute optimized upsert: %w", err)
	}

	// Get the number of affected rows
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		c.logger.Warn("Could not get rows affected count")
		rowsAffected = 0
	}

	// Commit the transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit upsert transaction: %w", err)
	}

	duration := time.Since(startTime)
	c.logger.WithFields(logrus.Fields{
		"duration":      duration,
		"rows_affected": rowsAffected,
		"latest_stamp":  latestStampStr,
	}).Info("✅ Optimized batch upsert operation completed")

	return nil
}

// GetImportStats returns statistics about the import tables
func (c *Client) GetImportStats() (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Get count of records in zzimport2
	var importCount int
	err := c.db.QueryRow("SELECT COUNT(*) FROM zzimport2").Scan(&importCount)
	if err != nil {
		return nil, fmt.Errorf("failed to get import count: %w", err)
	}
	stats["zzimport2_count"] = importCount

	// Get count of records in zzmember_base
	var memberCount int
	err = c.db.QueryRow("SELECT COUNT(*) FROM zzmember_base").Scan(&memberCount)
	if err != nil {
		return nil, fmt.Errorf("failed to get member count: %w", err)
	}
	stats["zzmember_base_count"] = memberCount

	// Get latest stamp from zzimport2
	var latestStamp time.Time
	err = c.db.QueryRow("SELECT MAX(stamp) FROM zzimport2").Scan(&latestStamp)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("failed to get latest stamp: %w", err)
	}
	stats["latest_import_stamp"] = latestStamp

	return stats, nil
}

// insertBatch inserts a batch of CSV lines into zzimport2 table using multi-row INSERT
func (c *Client) insertBatch(tx *sql.Tx, batch []string) error {
	if len(batch) == 0 {
		return nil
	}

	// Use multi-row INSERT for much better performance
	// Build VALUES clause with multiple rows
	currentTimeStr := time.Now().Format("2006-01-02 15:04:05.000000")

	var valueStrings []string
	var valueArgs []interface{}
	argPosition := 1

	for i, line := range batch {
		// Skip header row if it's the first line and contains "SSN" or "Local"
		if i == 0 && (strings.Contains(strings.ToUpper(line), "SSN") || strings.Contains(strings.ToUpper(line), "LOCAL")) {
			continue
		}

		fields := parseCSVLine(line)

		// Ensure we have exactly 44 fields (pad with empty strings if needed)
		for len(fields) < 44 {
			fields = append(fields, "")
		}
		if len(fields) > 44 {
			fields = fields[:44] // Truncate if too many
		}

		// Build placeholders for this row ($1, $2, ..., $45)
		var placeholders []string
		for j := 0; j < 45; j++ {
			placeholders = append(placeholders, fmt.Sprintf("$%d", argPosition))
			argPosition++
		}

		valueStrings = append(valueStrings, "("+strings.Join(placeholders, ", ")+")")

		// Add field values
		for _, field := range fields {
			valueArgs = append(valueArgs, field)
		}
		// Add timestamp
		valueArgs = append(valueArgs, currentTimeStr)
	}

	if len(valueStrings) == 0 {
		return nil // No rows to insert
	}

	// Build the complete INSERT statement
	insertSQL := `INSERT INTO zzimport2 (
		ssn, ubcid, first_name, middle_name, last_name,
		address_1, address_2, city, state, zip,
		phone1, phone2, email, local, prev_local,
		dues, dob, ethnicity, paid_thru, gender,
		citizen, init_date, init_due_amt, init_pay_amt, ind_date,
		credit_bal, curr_bal, supp, clic, skill_add_remove,
		skill_code, skill_date, magazine, tax_sched, payroll_ded,
		emp_num, poll_dist, delegate, lang, status,
		class, craft, party, veteran, stamp
	) VALUES ` + strings.Join(valueStrings, ", ")

	// Use context for the batch operation with longer timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Execute the multi-row insert
	_, err := tx.ExecContext(ctx, insertSQL, valueArgs...)
	if err != nil {
		return fmt.Errorf("failed to insert batch: %w", err)
	}

	return nil
}

// parseCSVLine parses a CSV line into individual fields
// This is a simple CSV parser - for production you might want to use encoding/csv
func parseCSVLine(line string) []interface{} {
	fields := strings.Split(line, ",")
	result := make([]interface{}, len(fields))
	for i, field := range fields {
		// Trim whitespace and quotes
		field = strings.TrimSpace(field)
		field = strings.Trim(field, "\"")
		result[i] = field
	}
	return result
}
