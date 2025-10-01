package s3

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/aws/aws-sdk-go/service/s3/s3manager"
	"github.com/sirupsen/logrus"
)

// Client represents an S3-compatible client for DigitalOcean Spaces
type Client struct {
	s3Client   *s3.S3
	uploader   *s3manager.Uploader
	downloader *s3manager.Downloader
	config     *Config
	logger     *logrus.Logger
}

// Config holds S3/DigitalOcean Spaces configuration
type Config struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	BucketName      string
	Region          string
}

// New creates a new S3-compatible client for DigitalOcean Spaces
func New(config *Config, logger *logrus.Logger) (*Client, error) {
	// Configure AWS session for DigitalOcean Spaces
	sess, err := session.NewSession(&aws.Config{
		Endpoint:         aws.String(config.Endpoint),
		Region:           aws.String(config.Region),
		Credentials:      credentials.NewStaticCredentials(config.AccessKeyID, config.SecretAccessKey, ""),
		S3ForcePathStyle: aws.Bool(true), // Required for DigitalOcean Spaces
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create AWS session: %w", err)
	}

	s3Client := s3.New(sess)
	uploader := s3manager.NewUploader(sess)
	downloader := s3manager.NewDownloader(sess)

	client := &Client{
		s3Client:   s3Client,
		uploader:   uploader,
		downloader: downloader,
		config:     config,
		logger:     logger,
	}

	// Test the connection
	if err := client.Health(); err != nil {
		return nil, fmt.Errorf("S3 health check failed: %w", err)
	}

	logger.WithField("bucket", config.BucketName).Info("✅ S3/DigitalOcean Spaces connection established")
	return client, nil
}

// Health checks if the S3 connection is healthy
func (c *Client) Health() error {
	// Try to list objects in the bucket (limit to 1 for efficiency)
	input := &s3.ListObjectsV2Input{
		Bucket:  aws.String(c.config.BucketName),
		MaxKeys: aws.Int64(1),
	}

	_, err := c.s3Client.ListObjectsV2(input)
	if err != nil {
		return fmt.Errorf("S3 health check failed: %w", err)
	}

	return nil
}

// UploadFile uploads a file to S3/DigitalOcean Spaces
func (c *Client) UploadFile(localPath, s3Key string) error {
	startTime := time.Now()

	c.logger.WithFields(logrus.Fields{
		"local": localPath,
		"s3Key": s3Key,
		"bucket": c.config.BucketName,
	}).Info("⬆️ Uploading file to S3")

	// Open the file
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", localPath, err)
	}
	defer file.Close()

	// Get file info for size
	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}

	// Upload the file
	result, err := c.uploader.Upload(&s3manager.UploadInput{
		Bucket: aws.String(c.config.BucketName),
		Key:    aws.String(s3Key),
		Body:   file,
	})
	if err != nil {
		return fmt.Errorf("failed to upload file: %w", err)
	}

	duration := time.Since(startTime)
	c.logger.WithFields(logrus.Fields{
		"s3Key":    s3Key,
		"location": result.Location,
		"size":     fileInfo.Size(),
		"duration": duration,
	}).Info("✅ File uploaded successfully")

	return nil
}

// DownloadFile downloads a file from S3/DigitalOcean Spaces
func (c *Client) DownloadFile(s3Key, localPath string) error {
	startTime := time.Now()

	c.logger.WithFields(logrus.Fields{
		"s3Key": s3Key,
		"local": localPath,
		"bucket": c.config.BucketName,
	}).Info("⬇️ Downloading file from S3")

	// Create the local file
	file, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("failed to create local file %s: %w", localPath, err)
	}
	defer file.Close()

	// Download the file
	bytesWritten, err := c.downloader.Download(file, &s3.GetObjectInput{
		Bucket: aws.String(c.config.BucketName),
		Key:    aws.String(s3Key),
	})
	if err != nil {
		return fmt.Errorf("failed to download file: %w", err)
	}

	duration := time.Since(startTime)
	c.logger.WithFields(logrus.Fields{
		"s3Key":    s3Key,
		"bytes":    bytesWritten,
		"duration": duration,
	}).Info("✅ File downloaded successfully")

	return nil
}

// RemoveFile removes a file from S3/DigitalOcean Spaces
func (c *Client) RemoveFile(s3Key string) error {
	c.logger.WithFields(logrus.Fields{
		"s3Key": s3Key,
		"bucket": c.config.BucketName,
	}).Info("🗑️ Removing file from S3")

	_, err := c.s3Client.DeleteObject(&s3.DeleteObjectInput{
		Bucket: aws.String(c.config.BucketName),
		Key:    aws.String(s3Key),
	})
	if err != nil {
		return fmt.Errorf("failed to remove file %s: %w", s3Key, err)
	}

	c.logger.WithField("s3Key", s3Key).Info("✅ File removed from S3")
	return nil
}

// ListFiles lists files in a specific S3 prefix/directory
func (c *Client) ListFiles(prefix string) ([]string, error) {
	c.logger.WithField("prefix", prefix).Info("📁 Listing S3 files")

	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(c.config.BucketName),
		Prefix: aws.String(prefix),
	}

	var files []string
	err := c.s3Client.ListObjectsV2Pages(input, func(page *s3.ListObjectsV2Output, lastPage bool) bool {
		for _, obj := range page.Contents {
			files = append(files, *obj.Key)
		}
		return !lastPage
	})

	if err != nil {
		return nil, fmt.Errorf("failed to list S3 files: %w", err)
	}

	c.logger.WithField("count", len(files)).Info("📊 Found files in S3")
	return files, nil
}

// MoveFile moves a file from one S3 location to another
func (c *Client) MoveFile(sourceKey, destKey string) error {
	c.logger.WithFields(logrus.Fields{
		"source": sourceKey,
		"dest":   destKey,
	}).Info("📦 Moving file in S3")

	// Copy the file to the new location
	_, err := c.s3Client.CopyObject(&s3.CopyObjectInput{
		Bucket:     aws.String(c.config.BucketName),
		CopySource: aws.String(filepath.Join(c.config.BucketName, sourceKey)),
		Key:        aws.String(destKey),
	})
	if err != nil {
		return fmt.Errorf("failed to copy file: %w", err)
	}

	// Remove the original file
	if err := c.RemoveFile(sourceKey); err != nil {
		return fmt.Errorf("failed to remove source file: %w", err)
	}

	c.logger.WithFields(logrus.Fields{
		"source": sourceKey,
		"dest":   destKey,
	}).Info("✅ File moved successfully")

	return nil
}
