package sftp

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/sftp"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// Client represents an SFTP client with connection management
type Client struct {
	sshClient  *ssh.Client
	sftpClient *sftp.Client
	config     *Config
	logger     *logrus.Logger
}

// Config holds SFTP connection configuration
type Config struct {
	Host     string
	User     string
	KeyPath  string
	TestDir  string
	Timeout  time.Duration
}

// New creates a new SFTP client
func New(config *Config, logger *logrus.Logger) (*Client, error) {
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}

	client := &Client{
		config: config,
		logger: logger,
	}

	if err := client.connect(); err != nil {
		return nil, fmt.Errorf("failed to connect to SFTP: %w", err)
	}

	logger.WithField("host", config.Host).Info("✅ SFTP connection established")
	return client, nil
}

// connect establishes SSH and SFTP connections
func (c *Client) connect() error {
	// Read the private key
	key, err := os.ReadFile(c.config.KeyPath)
	if err != nil {
		return fmt.Errorf("failed to read private key: %w", err)
	}

	// Parse the private key
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %w", err)
	}

	// Configure SSH client
	sshConfig := &ssh.ClientConfig{
		User: c.config.User,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // Note: In production, use proper host key verification
		Timeout:         c.config.Timeout,
	}

	// Establish SSH connection
	sshClient, err := ssh.Dial("tcp", c.config.Host+":22", sshConfig)
	if err != nil {
		return fmt.Errorf("failed to connect via SSH: %w", err)
	}

	// Establish SFTP connection
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClient.Close()
		return fmt.Errorf("failed to create SFTP client: %w", err)
	}

	c.sshClient = sshClient
	c.sftpClient = sftpClient

	return nil
}

// Close closes the SFTP and SSH connections
func (c *Client) Close() error {
	var err error
	if c.sftpClient != nil {
		if closeErr := c.sftpClient.Close(); closeErr != nil {
			err = closeErr
		}
	}
	if c.sshClient != nil {
		if closeErr := c.sshClient.Close(); closeErr != nil {
			err = closeErr
		}
	}
	return err
}

// Health checks if the SFTP connection is healthy
func (c *Client) Health() error {
	if c.sftpClient == nil {
		return fmt.Errorf("SFTP client is not connected")
	}

	// Try to list the test directory
	_, err := c.sftpClient.ReadDir(c.config.TestDir)
	return err
}

// ListFiles returns a list of files in the test directory
func (c *Client) ListFiles() ([]os.FileInfo, error) {
	c.logger.WithField("directory", c.config.TestDir).Info("📁 Listing SFTP files")

	files, err := c.sftpClient.ReadDir(c.config.TestDir)
	if err != nil {
		return nil, fmt.Errorf("failed to list directory %s: %w", c.config.TestDir, err)
	}

	// Filter out directories, return only files
	var fileList []os.FileInfo
	for _, file := range files {
		if !file.IsDir() {
			fileList = append(fileList, file)
		}
	}

	c.logger.WithField("count", len(fileList)).Info("📊 Found files in SFTP directory")
	return fileList, nil
}

// DownloadFile downloads a file from SFTP to local filesystem
func (c *Client) DownloadFile(remoteFile, localPath string) error {
	startTime := time.Now()
	remotePath := filepath.Join(c.config.TestDir, remoteFile)

	c.logger.WithFields(logrus.Fields{
		"remote": remotePath,
		"local":  localPath,
	}).Info("⬇️ Downloading file from SFTP")

	// Open remote file
	remoteFileHandle, err := c.sftpClient.Open(remotePath)
	if err != nil {
		return fmt.Errorf("failed to open remote file %s: %w", remotePath, err)
	}
	defer remoteFileHandle.Close()

	// Create local file
	localFileHandle, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("failed to create local file %s: %w", localPath, err)
	}
	defer localFileHandle.Close()

	// Copy file content
	bytesWritten, err := io.Copy(localFileHandle, remoteFileHandle)
	if err != nil {
		return fmt.Errorf("failed to copy file content: %w", err)
	}

	duration := time.Since(startTime)
	c.logger.WithFields(logrus.Fields{
		"file":     remoteFile,
		"bytes":    bytesWritten,
		"duration": duration,
	}).Info("✅ File downloaded successfully")

	return nil
}

// RemoveFile removes a file from the SFTP server
func (c *Client) RemoveFile(filename string) error {
	remotePath := filepath.Join(c.config.TestDir, filename)

	c.logger.WithField("file", remotePath).Info("🗑️ Removing file from SFTP")

	err := c.sftpClient.Remove(remotePath)
	if err != nil {
		return fmt.Errorf("failed to remove file %s: %w", remotePath, err)
	}

	c.logger.WithField("file", filename).Info("✅ File removed from SFTP")
	return nil
}

// Reconnect attempts to reconnect to SFTP if the connection is lost
func (c *Client) Reconnect() error {
	c.logger.Warn("🔄 Attempting to reconnect to SFTP")

	// Close existing connections
	c.Close()

	// Establish new connections
	if err := c.connect(); err != nil {
		return fmt.Errorf("failed to reconnect: %w", err)
	}

	c.logger.Info("✅ SFTP reconnection successful")
	return nil
}
