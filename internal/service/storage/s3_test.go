package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockS3Client struct {
	putInput         *s3.PutObjectInput
	putBody          []byte
	putErr           error
	getInput         *s3.GetObjectInput
	getBody          []byte
	getContentType   string
	getContentLength int64
	getErr           error
	deleteInput      *s3.DeleteObjectInput
	deleteErr        error
	headBucketErr    error
	createBucketIn   *s3.CreateBucketInput
	createErr        error
}

func (m *mockS3Client) PutObject(_ context.Context, params *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	m.putInput = params
	if params.Body != nil {
		b, _ := io.ReadAll(params.Body)
		m.putBody = b
	}
	if m.putErr != nil {
		return nil, m.putErr
	}
	return &s3.PutObjectOutput{}, nil
}

func (m *mockS3Client) GetObject(_ context.Context, params *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	m.getInput = params
	if m.getErr != nil {
		return nil, m.getErr
	}
	out := &s3.GetObjectOutput{
		Body: io.NopCloser(bytes.NewReader(m.getBody)),
	}
	if m.getContentType != "" {
		out.ContentType = aws.String(m.getContentType)
	}
	if m.getContentLength > 0 {
		out.ContentLength = aws.Int64(m.getContentLength)
	}
	return out, nil
}

func (m *mockS3Client) DeleteObject(_ context.Context, params *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	m.deleteInput = params
	if m.deleteErr != nil {
		return nil, m.deleteErr
	}
	return &s3.DeleteObjectOutput{}, nil
}

func (m *mockS3Client) HeadBucket(_ context.Context, _ *s3.HeadBucketInput, _ ...func(*s3.Options)) (*s3.HeadBucketOutput, error) {
	if m.headBucketErr != nil {
		return nil, m.headBucketErr
	}
	return &s3.HeadBucketOutput{}, nil
}

func (m *mockS3Client) CreateBucket(_ context.Context, params *s3.CreateBucketInput, _ ...func(*s3.Options)) (*s3.CreateBucketOutput, error) {
	m.createBucketIn = params
	if m.createErr != nil {
		return nil, m.createErr
	}
	return &s3.CreateBucketOutput{}, nil
}

func TestBuildEndpoint(t *testing.T) {
	tests := []struct {
		name     string
		scheme   string
		hostname string
		port     int
		expected string
	}{
		{
			name:     "seaweedfs host with port",
			scheme:   "http",
			hostname: "seaweedfs",
			port:     8333,
			expected: "http://seaweedfs:8333",
		},
		{
			name:     "https host without port",
			scheme:   "https",
			hostname: "s3.cheyenne.af.mil",
			port:     0,
			expected: "https://s3.cheyenne.af.mil",
		},
		{
			name:     "empty hostname",
			scheme:   "http",
			hostname: "",
			port:     8333,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, buildEndpoint(tt.scheme, tt.hostname, tt.port))
		})
	}
}

func TestCreateS3(t *testing.T) {
	tests := []struct {
		name           string
		cfg            *internal.Storage
		expectedBucket string
		expectedRegion string
		expectedURL    string
	}{
		{
			name:           "defaults when nil config",
			cfg:            nil,
			expectedBucket: defaultBucket,
			expectedRegion: defaultRegion,
			expectedURL:    "",
		},
		{
			name: "seaweedfs with credentials",
			cfg: &internal.Storage{
				Scheme:    "http",
				Hostname:  "seaweedfs",
				Port:      8333,
				AccessKey: "sg1-access",
				SecretKey: "sg1-secret",
				Region:    "eu-west-1",
				Bucket:    "sgc-receipts",
			},
			expectedBucket: "sgc-receipts",
			expectedRegion: "eu-west-1",
			expectedURL:    "http://seaweedfs:8333",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := CreateS3(tt.cfg, slog.New(slog.DiscardHandler))
			require.NotNil(t, store)
			assert.Equal(t, tt.expectedBucket, store.bucket)

			client, ok := store.client.(*s3.Client)
			require.True(t, ok)
			opts := client.Options()
			assert.Equal(t, tt.expectedRegion, opts.Region)
			assert.True(t, opts.UsePathStyle)
			assert.Equal(t, tt.expectedURL, aws.ToString(opts.BaseEndpoint))
		})
	}
}

func TestS3EnsureBucket(t *testing.T) {
	tests := []struct {
		name             string
		headErr          error
		createErr        error
		expectCreateCall bool
		expectErr        bool
	}{
		{
			name:             "bucket already exists",
			headErr:          nil,
			expectCreateCall: false,
		},
		{
			name:             "creates missing bucket",
			headErr:          errors.New("not found"),
			expectCreateCall: true,
		},
		{
			name:             "ignores BucketAlreadyOwnedByYou race",
			headErr:          errors.New("not found"),
			createErr:        &types.BucketAlreadyOwnedByYou{},
			expectCreateCall: true,
		},
		{
			name:             "ignores BucketAlreadyExists race",
			headErr:          errors.New("not found"),
			createErr:        &types.BucketAlreadyExists{},
			expectCreateCall: true,
		},
		{
			name:             "returns error on create failure",
			headErr:          errors.New("not found"),
			createErr:        errors.New("access denied"),
			expectCreateCall: true,
			expectErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockS3Client{
				headBucketErr: tt.headErr,
				createErr:     tt.createErr,
			}
			store := &S3{
				client:   mock,
				bucket:   "receipts",
				auditlog: slog.New(slog.DiscardHandler),
			}

			err := store.EnsureBucket(t.Context())
			if tt.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			if tt.expectCreateCall {
				require.NotNil(t, mock.createBucketIn)
				assert.Equal(t, "receipts", aws.ToString(mock.createBucketIn.Bucket))
			} else {
				assert.Nil(t, mock.createBucketIn)
			}
		})
	}
}

func TestS3Upload(t *testing.T) {
	tests := []struct {
		name        string
		key         string
		body        io.Reader
		contentType string
		putErr      error
		expectErr   bool
	}{
		{
			name:        "uploads receipt image successfully",
			key:         "receipts/2026/12/sg1-expense.png",
			body:        bytes.NewReader([]byte("png-data")),
			contentType: "image/png",
		},
		{
			name:        "uploads receipt PDF successfully",
			key:         "receipts/2026/12/sg1-mission.pdf",
			body:        bytes.NewReader([]byte("%PDF-1.7")),
			contentType: "application/pdf",
		},
		{
			name:        "rejects empty key",
			key:         "",
			body:        bytes.NewReader([]byte("data")),
			contentType: "image/png",
			expectErr:   true,
		},
		{
			name:        "rejects nil body",
			key:         "receipts/2026/12/empty.png",
			body:        nil,
			contentType: "image/png",
			expectErr:   true,
		},
		{
			name:        "returns S3 put error",
			key:         "receipts/2026/12/fail.jpg",
			body:        bytes.NewReader([]byte("jpg-data")),
			contentType: "image/jpeg",
			putErr:      errors.New("seaweedfs unavailable"),
			expectErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockS3Client{putErr: tt.putErr}
			store := &S3{
				client:   mock,
				bucket:   "receipts",
				auditlog: slog.New(slog.DiscardHandler),
			}

			storedKey, err := store.Upload(t.Context(), tt.key, tt.body, tt.contentType)
			if tt.expectErr {
				require.Error(t, err)
				assert.Empty(t, storedKey)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.key, storedKey)
			require.NotNil(t, mock.putInput)
			assert.Equal(t, "receipts", aws.ToString(mock.putInput.Bucket))
			assert.Equal(t, tt.key, aws.ToString(mock.putInput.Key))
			assert.Equal(t, tt.contentType, aws.ToString(mock.putInput.ContentType))
			assert.NotEmpty(t, mock.putBody)
		})
	}
}

func TestS3Delete(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		deleteErr error
		expectErr bool
	}{
		{
			name: "deletes object successfully",
			key:  "receipts/2026/12/sg1-expense.png",
		},
		{
			name:      "rejects empty key",
			key:       "",
			expectErr: true,
		},
		{
			name:      "returns S3 delete error",
			key:       "receipts/2026/12/sg1-expense.png",
			deleteErr: errors.New("delete failed"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockS3Client{deleteErr: tt.deleteErr}
			store := &S3{
				client:   mock,
				bucket:   "receipts",
				auditlog: slog.New(slog.DiscardHandler),
			}

			err := store.Delete(t.Context(), tt.key)
			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, mock.deleteInput)
			assert.Equal(t, "receipts", aws.ToString(mock.deleteInput.Bucket))
			assert.Equal(t, tt.key, aws.ToString(mock.deleteInput.Key))
		})
	}
}

func TestS3Download(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		getBody   []byte
		getErr    error
		expectErr bool
	}{
		{
			name:    "downloads object successfully",
			key:     "receipts/2026/12/sg1-expense.png",
			getBody: []byte("png-receipt-bytes"),
		},
		{
			name:      "rejects empty key",
			key:       "",
			expectErr: true,
		},
		{
			name:      "returns S3 get error",
			key:       "receipts/2026/12/missing.png",
			getErr:    errors.New("object not found"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockS3Client{getBody: tt.getBody, getErr: tt.getErr}
			store := &S3{
				client:   mock,
				bucket:   "receipts",
				auditlog: slog.New(slog.DiscardHandler),
			}

			data, err := store.Download(t.Context(), tt.key)
			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, data)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.getBody, data)
			require.NotNil(t, mock.getInput)
			assert.Equal(t, "receipts", aws.ToString(mock.getInput.Bucket))
			assert.Equal(t, tt.key, aws.ToString(mock.getInput.Key))
		})
	}
}

func TestS3Open(t *testing.T) {
	tests := []struct {
		name           string
		key            string
		getBody        []byte
		getContentType string
		getLength      int64
		getErr         error
		expectErr      bool
		expectNotFound bool
	}{
		{
			name:           "streams object body and metadata",
			key:            "receipts/2026/12/sg1-expense.png",
			getBody:        []byte("png-receipt-bytes"),
			getContentType: "image/png",
			getLength:      17,
		},
		{
			name:      "rejects empty key",
			key:       "",
			expectErr: true,
		},
		{
			name:           "maps NoSuchKey to ErrNotFound",
			key:            "receipts/2026/12/missing.png",
			getErr:         &types.NoSuchKey{},
			expectErr:      true,
			expectNotFound: true,
		},
		{
			name:           "maps NotFound to ErrNotFound",
			key:            "receipts/2026/12/missing.png",
			getErr:         &types.NotFound{},
			expectErr:      true,
			expectNotFound: true,
		},
		{
			name:           "maps smithy NoSuchKey API error to ErrNotFound",
			key:            "receipts/2026/12/missing.png",
			getErr:         &smithy.GenericAPIError{Code: "NoSuchKey", Message: "key does not exist"},
			expectErr:      true,
			expectNotFound: true,
		},
		{
			name:      "returns non-not-found S3 error directly",
			key:       "receipts/2026/12/outage.png",
			getErr:    errors.New("seaweedfs offline"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockS3Client{
				getBody:          tt.getBody,
				getContentType:   tt.getContentType,
				getContentLength: tt.getLength,
				getErr:           tt.getErr,
			}
			store := &S3{
				client:   mock,
				bucket:   "receipts",
				auditlog: slog.New(slog.DiscardHandler),
			}

			obj, err := store.Open(t.Context(), tt.key)
			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, obj)
				if tt.expectNotFound {
					assert.ErrorIs(t, err, ErrNotFound)
				} else {
					assert.NotErrorIs(t, err, ErrNotFound)
				}
				return
			}

			require.NoError(t, err)
			require.NotNil(t, obj)
			defer func() { _ = obj.Body.Close() }()

			body, readErr := io.ReadAll(obj.Body)
			require.NoError(t, readErr)
			assert.Equal(t, tt.getBody, body)
			assert.Equal(t, tt.getContentType, obj.ContentType)
			assert.Equal(t, tt.getLength, obj.ContentLength)
			require.NotNil(t, mock.getInput)
			assert.Equal(t, "receipts", aws.ToString(mock.getInput.Bucket))
			assert.Equal(t, tt.key, aws.ToString(mock.getInput.Key))
		})
	}
}
