package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// S3Storage implements the Storage interface for S3-compatible storage backends.
// It supports both AWS S3 and MinIO through custom endpoint configuration.
type S3Storage struct {
	bucket   string
	prefix   string
	region   string
	endpoint string // for MinIO or other S3-compatible services
	client   *s3.Client
}

// NewS3Storage creates a new S3 storage backend instance.
// The endpoint parameter is optional and should be provided for MinIO or other S3-compatible services.
// For AWS S3, endpoint should be an empty string.
func NewS3Storage(bucket, prefix, region, endpoint string) *S3Storage {
	return &S3Storage{
		bucket:   bucket,
		prefix:   prefix,
		region:   region,
		endpoint: endpoint,
	}
}

// Init initializes the S3 storage backend by creating an AWS SDK client and verifying connectivity.
func (s *S3Storage) Init(ctx context.Context) error {
	// Load AWS configuration
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(s.region),
	)
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create S3 client with custom endpoint if provided (for MinIO)
	if s.endpoint != "" {
		s.client = s3.NewFromConfig(cfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(s.endpoint)
			o.UsePathStyle = true // Required for MinIO
		})
	} else {
		s.client = s3.NewFromConfig(cfg)
	}

	// Verify bucket exists by performing a HEAD operation
	_, err = s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucket),
	})
	if err != nil {
		return fmt.Errorf("failed to access bucket %s: %w", s.bucket, err)
	}

	return nil
}

// GetDataPath returns the S3 URI that DuckDB can use via the httpfs extension.
// For custom endpoints (MinIO), the path includes endpoint configuration parameters.
// Format: s3://bucket/prefix or s3://bucket/prefix?endpoint=...
func (s *S3Storage) GetDataPath() string {
	// Build base path
	path := fmt.Sprintf("s3://%s", s.bucket)

	// Add prefix if provided
	if s.prefix != "" {
		// Ensure prefix doesn't start with / but path separator is added
		prefix := strings.TrimPrefix(s.prefix, "/")
		path = fmt.Sprintf("%s/%s", path, prefix)
	}

	// For custom endpoints (MinIO), append endpoint as query parameter
	// DuckDB's httpfs extension can use this for configuration
	if s.endpoint != "" {
		// Note: DuckDB may require endpoint configuration via SET commands instead
		// This provides the base path, endpoint config should be set separately
		path = fmt.Sprintf("%s?endpoint=%s", path, s.endpoint)
	}

	return path
}

// Ping verifies connectivity to the S3 storage backend.
func (s *S3Storage) Ping(ctx context.Context) error {
	if s.client == nil {
		return fmt.Errorf("S3 client not initialized")
	}

	// Perform a lightweight HEAD operation to verify connectivity
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucket),
	})
	if err != nil {
		return fmt.Errorf("failed to ping S3 bucket %s: %w", s.bucket, err)
	}

	return nil
}

// Close cleans up any resources held by the S3 storage backend.
// For S3, there are no persistent connections to close, but this implements the Storage interface.
func (s *S3Storage) Close() error {
	// The AWS SDK v2 S3 client doesn't require explicit closure
	// Set client to nil to allow garbage collection
	s.client = nil
	return nil
}
