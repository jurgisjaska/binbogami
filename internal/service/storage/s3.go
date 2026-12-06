package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/jurgisjaska/binbogami/internal"
)

const (
	defaultScheme = "http"
	defaultRegion = "us-east-1"
	defaultBucket = "receipts"
)

type (
	// Storage defines object storage operations for uploaded files.
	Storage interface {
		Upload(ctx context.Context, key string, body io.Reader, contentType string) (string, error)
		Download(ctx context.Context, key string) ([]byte, error)
		Delete(ctx context.Context, key string) error
	}

	s3API interface {
		PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
		GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
		DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
		HeadBucket(ctx context.Context, params *s3.HeadBucketInput, optFns ...func(*s3.Options)) (*s3.HeadBucketOutput, error)
		CreateBucket(ctx context.Context, params *s3.CreateBucketInput, optFns ...func(*s3.Options)) (*s3.CreateBucketOutput, error)
	}

	// S3 implements Storage against an S3-compatible server such as SeaweedFS.
	S3 struct {
		client   s3API
		bucket   string
		auditlog *slog.Logger
	}
)

// EnsureBucket checks that the configured bucket exists and creates it if missing.
func (s *S3) EnsureBucket(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucket),
	})
	if err == nil {
		return nil
	}

	_, err = s.client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: aws.String(s.bucket),
	})
	if err != nil {
		var alreadyOwned *types.BucketAlreadyOwnedByYou
		var alreadyExists *types.BucketAlreadyExists
		if errors.As(err, &alreadyOwned) || errors.As(err, &alreadyExists) {
			return nil
		}

		s.auditlog.Error("storage ensure bucket error", "bucket", s.bucket, "error", err.Error())
		return err
	}

	s.auditlog.Info("storage bucket created", "bucket", s.bucket)
	return nil
}

// Upload stores the stream under key in the configured bucket and returns the stored key.
func (s *S3) Upload(ctx context.Context, key string, body io.Reader, contentType string) (string, error) {
	if key == "" {
		return "", errors.New("storage object key is required")
	}
	if body == nil {
		return "", errors.New("storage object body is required")
	}

	input := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
		Body:   body,
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}

	if _, err := s.client.PutObject(ctx, input); err != nil {
		s.auditlog.Error("storage upload error", "bucket", s.bucket, "key", key, "error", err.Error())
		return "", err
	}

	s.auditlog.Info("storage object uploaded", "bucket", s.bucket, "key", key, "content_type", contentType)
	return key, nil
}

// Download retrieves the object identified by key from the configured bucket.
func (s *S3) Download(ctx context.Context, key string) ([]byte, error) {
	if key == "" {
		return nil, errors.New("storage object key is required")
	}

	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		s.auditlog.Error("storage download error", "bucket", s.bucket, "key", key, "error", err.Error())
		return nil, err
	}
	defer func() { _ = out.Body.Close() }()

	data, err := io.ReadAll(out.Body)
	if err != nil {
		s.auditlog.Error("storage download read error", "bucket", s.bucket, "key", key, "error", err.Error())
		return nil, err
	}

	s.auditlog.Info("storage object downloaded", "bucket", s.bucket, "key", key, "bytes", len(data))
	return data, nil
}

// Delete removes the object identified by key from the configured bucket.
func (s *S3) Delete(ctx context.Context, key string) error {
	if key == "" {
		return errors.New("storage object key is required")
	}

	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		s.auditlog.Error("storage delete error", "bucket", s.bucket, "key", key, "error", err.Error())
		return err
	}

	s.auditlog.Info("storage object deleted", "bucket", s.bucket, "key", key)
	return nil
}

// CreateS3 creates a new S3-compatible Storage client configured for SeaweedFS.
func CreateS3(cfg *internal.Storage, auditlog *slog.Logger) *S3 {
	if auditlog == nil {
		auditlog = slog.Default()
	}

	scheme := defaultScheme
	region := defaultRegion
	bucket := defaultBucket
	var hostname string
	var port int
	var accessKey, secretKey string

	if cfg != nil {
		if cfg.Scheme != "" {
			scheme = cfg.Scheme
		}
		if cfg.Region != "" {
			region = cfg.Region
		}
		if cfg.Bucket != "" {
			bucket = cfg.Bucket
		}
		hostname = cfg.Hostname
		port = cfg.Port
		accessKey = cfg.AccessKey
		secretKey = cfg.SecretKey
	}

	var creds aws.CredentialsProvider = aws.AnonymousCredentials{}
	if accessKey != "" || secretKey != "" {
		creds = aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{
				AccessKeyID:     accessKey,
				SecretAccessKey: secretKey,
				Source:          "static",
			}, nil
		})
	}

	opts := s3.Options{
		Region:                     region,
		Credentials:                creds,
		UsePathStyle:               true,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}

	if endpoint := buildEndpoint(scheme, hostname, port); endpoint != "" {
		opts.BaseEndpoint = aws.String(endpoint)
	}

	return &S3{
		client:   s3.New(opts),
		bucket:   bucket,
		auditlog: auditlog,
	}
}

func buildEndpoint(scheme, hostname string, port int) string {
	if hostname == "" {
		return ""
	}
	if port > 0 {
		return fmt.Sprintf("%s://%s:%d", scheme, hostname, port)
	}

	return fmt.Sprintf("%s://%s", scheme, hostname)
}
