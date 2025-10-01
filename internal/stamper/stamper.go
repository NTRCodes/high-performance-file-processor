package stamper

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// Stamper handles file stamping operations
type Stamper struct {
	logger *logrus.Logger
}

// New creates a new file stamper
func New(logger *logrus.Logger) *Stamper {
	return &Stamper{
		logger: logger,
	}
}

// StampFile adds timestamp information to a CSV file based on its filename
// This replicates the Python stamper functionality
func (s *Stamper) StampFile(inputPath, outputDir string) (string, error) {
	startTime := time.Now()
	filename := filepath.Base(inputPath)

	s.logger.WithField("file", filename).Info("🏷️ Starting file stamping")

	// Extract timestamp from filename (format: YYYYMMDD_HHMMSS)
	timestamp, err := s.extractTimestampFromFilename(filename)
	if err != nil {
		return "", fmt.Errorf("failed to extract timestamp from filename %s: %w", filename, err)
	}

	// Create output directory if it doesn't exist
	stampedDir := filepath.Join(outputDir, "stamped")
	if err := os.MkdirAll(stampedDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create stamped directory: %w", err)
	}

	// Create output file path
	outputPath := filepath.Join(stampedDir, filename)

	// Open input file
	inputFile, err := os.Open(inputPath)
	if err != nil {
		return "", fmt.Errorf("failed to open input file: %w", err)
	}
	defer inputFile.Close()

	// Create output file
	outputFile, err := os.Create(outputPath)
	if err != nil {
		return "", fmt.Errorf("failed to create output file: %w", err)
	}
	defer outputFile.Close()

	// Process the file line by line
	scanner := bufio.NewScanner(inputFile)
	writer := bufio.NewWriter(outputFile)
	defer writer.Flush()

	lineCount := 0
	for scanner.Scan() {
		line := scanner.Text()
		
		// Add timestamp to each line (append as last column)
		stampedLine := fmt.Sprintf("%s,%s\n", line, timestamp.Format("2006-01-02 15:04:05"))
		
		if _, err := writer.WriteString(stampedLine); err != nil {
			return "", fmt.Errorf("failed to write stamped line: %w", err)
		}
		
		lineCount++
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("error reading input file: %w", err)
	}

	duration := time.Since(startTime)
	s.logger.WithFields(logrus.Fields{
		"file":      filename,
		"lines":     lineCount,
		"timestamp": timestamp,
		"duration":  duration,
		"output":    outputPath,
	}).Info("✅ File stamping completed")

	return outputPath, nil
}

// extractTimestampFromFilename extracts timestamp from filename
// Expected format: something_YYYYMMDD_HHMMSS.csv
func (s *Stamper) extractTimestampFromFilename(filename string) (time.Time, error) {
	// Remove file extension
	nameWithoutExt := strings.TrimSuffix(filename, filepath.Ext(filename))
	
	// Pattern to match YYYYMMDD_HHMMSS at the end of filename
	pattern := `(\d{8})_(\d{6})$`
	re := regexp.MustCompile(pattern)
	
	matches := re.FindStringSubmatch(nameWithoutExt)
	if len(matches) != 3 {
		// If no timestamp in filename, use current time
		s.logger.WithField("filename", filename).Warn("⚠️ No timestamp found in filename, using current time")
		return time.Now(), nil
	}
	
	dateStr := matches[1] // YYYYMMDD
	timeStr := matches[2] // HHMMSS
	
	// Parse the timestamp
	timestampStr := fmt.Sprintf("%s %s", dateStr, timeStr)
	timestamp, err := time.Parse("20060102 150405", timestampStr)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse timestamp %s: %w", timestampStr, err)
	}
	
	s.logger.WithFields(logrus.Fields{
		"filename":  filename,
		"timestamp": timestamp,
	}).Debug("📅 Extracted timestamp from filename")
	
	return timestamp, nil
}

// ValidateCSVFile performs basic validation on a CSV file
func (s *Stamper) ValidateCSVFile(filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file for validation: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineCount := 0
	var expectedColumns int

	for scanner.Scan() {
		line := scanner.Text()
		lineCount++

		// Skip empty lines
		if strings.TrimSpace(line) == "" {
			continue
		}

		// Count columns (split by comma)
		columns := strings.Split(line, ",")
		
		if lineCount == 1 {
			// First line sets the expected column count
			expectedColumns = len(columns)
			s.logger.WithField("columns", expectedColumns).Debug("📊 Expected column count set")
		} else {
			// Validate column count for subsequent lines
			if len(columns) != expectedColumns {
				return fmt.Errorf("line %d has %d columns, expected %d", lineCount, len(columns), expectedColumns)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading file during validation: %w", err)
	}

	if lineCount == 0 {
		return fmt.Errorf("file is empty")
	}

	s.logger.WithFields(logrus.Fields{
		"file":    filepath.Base(filePath),
		"lines":   lineCount,
		"columns": expectedColumns,
	}).Info("✅ CSV file validation passed")

	return nil
}

// GetFileInfo returns basic information about a file
func (s *Stamper) GetFileInfo(filePath string) (map[string]interface{}, error) {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to get file info: %w", err)
	}

	info := map[string]interface{}{
		"name":         fileInfo.Name(),
		"size":         fileInfo.Size(),
		"modified":     fileInfo.ModTime(),
		"is_directory": fileInfo.IsDir(),
	}

	return info, nil
}
