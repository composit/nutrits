// Package storage wraps the AWS S3 client for meal image uploads and downloads.
package storage

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Presigner is the minimal subset of s3.PresignClient we depend on. Defined as an
// interface so tests can inject a fake.
type Presigner interface {
	PresignPutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error)
	PresignGetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error)
}

// PresignedRequest is a small DTO of the underlying SDK type so callers don't import the SDK.
type PresignedRequest struct {
	URL    string
	Method string
}

// ObjectGetter is the minimal subset of s3.Client we use for reading objects.
type ObjectGetter interface {
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// S3 wraps a presigner and object getter for one bucket.
type S3 struct {
	bucket    string
	presigner Presigner
	objects   ObjectGetter
}

// New constructs an S3 from the default AWS config plus the bucket name from env (MEAL_IMAGES_BUCKET).
// If S3_ENDPOINT_URL is set (local dev), it's used as the endpoint with path-style addressing.
func New(ctx context.Context, logger *slog.Logger) (*S3, error) {
	bucket := os.Getenv("MEAL_IMAGES_BUCKET")
	if bucket == "" {
		return nil, fmt.Errorf("MEAL_IMAGES_BUCKET not set")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}
	var optFns []func(*s3.Options)
	if endpoint := os.Getenv("S3_ENDPOINT_URL"); endpoint != "" {
		logger.Info("Using custom S3 endpoint for local dev", "endpoint", endpoint)
		optFns = append(optFns, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = true
		})
	}
	client := s3.NewFromConfig(cfg, optFns...)

	// Presigning uses a browser-facing endpoint when S3_PUBLIC_ENDPOINT_URL is set.
	// SigV4 signs the host, so the presigned URL host must match the host the browser
	// will actually hit. In local dev the api-server reaches minio as "minio:9000",
	// but the browser (on the host) reaches it as "localhost:9000". Server-side reads
	// (GetObject) keep using the internal endpoint via `client`.
	presignClient := client
	if pub := os.Getenv("S3_PUBLIC_ENDPOINT_URL"); pub != "" {
		logger.Info("Using public S3 endpoint for presigning", "endpoint", pub)
		presignClient = s3.NewFromConfig(cfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(pub)
			o.UsePathStyle = true
		})
	}
	presigner := sdkPresigner{p: s3.NewPresignClient(presignClient)}
	return &S3{bucket: bucket, presigner: presigner, objects: client}, nil
}

// NewWithPresigner constructs an S3 using injected dependencies — for tests.
func NewWithPresigner(bucket string, presigner Presigner) *S3 {
	return &S3{bucket: bucket, presigner: presigner}
}

// Bucket returns the bucket name.
func (s *S3) Bucket() string { return s.bucket }

// PresignPut returns a presigned PUT URL plus the headers the client must send.
func (s *S3) PresignPut(ctx context.Context, key, contentType string, contentLength int64, ttl time.Duration) (string, map[string]string, error) {
	in := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(contentLength),
	}
	req, err := s.presigner.PresignPutObject(ctx, in, func(opts *s3.PresignOptions) {
		opts.Expires = ttl
	})
	if err != nil {
		return "", nil, fmt.Errorf("presign put: %w", err)
	}
	headers := map[string]string{
		"Content-Type":   contentType,
		"Content-Length": fmt.Sprintf("%d", contentLength),
	}
	return req.URL, headers, nil
}

// PresignGet returns a presigned GET URL for downloading the object.
func (s *S3) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	in := &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}
	req, err := s.presigner.PresignGetObject(ctx, in, func(opts *s3.PresignOptions) {
		opts.Expires = ttl
	})
	if err != nil {
		return "", fmt.Errorf("presign get: %w", err)
	}
	return req.URL, nil
}

// GetObject reads and returns the full body bytes for the given key.
func (s *S3) GetObject(ctx context.Context, key string) ([]byte, string, error) {
	if s.objects == nil {
		return nil, "", fmt.Errorf("S3 client not initialized for object reads (test mode)")
	}
	out, err := s.objects.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, "", fmt.Errorf("get object: %w", err)
	}
	defer out.Body.Close()
	body, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read object body: %w", err)
	}
	contentType := http.DetectContentType(body)
	if out.ContentType != nil && *out.ContentType != "" {
		contentType = *out.ContentType
	}
	return body, contentType, nil
}

// sdkPresigner adapts the real SDK presign client to our Presigner interface.
type sdkPresigner struct {
	p *s3.PresignClient
}

func (s sdkPresigner) PresignPutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	req, err := s.p.PresignPutObject(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	return &PresignedRequest{URL: req.URL, Method: req.Method}, nil
}

func (s sdkPresigner) PresignGetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	req, err := s.p.PresignGetObject(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	return &PresignedRequest{URL: req.URL, Method: req.Method}, nil
}

// FakePresigner is an in-test implementation of Presigner.
type FakePresigner struct {
	LastKey           string
	LastContentType   string
	LastContentLength int64
}

func (f *FakePresigner) PresignPutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	f.LastKey = aws.ToString(in.Key)
	f.LastContentType = aws.ToString(in.ContentType)
	if in.ContentLength != nil {
		f.LastContentLength = *in.ContentLength
	}
	return &PresignedRequest{URL: "https://fake/" + aws.ToString(in.Key) + "?put", Method: "PUT"}, nil
}

func (f *FakePresigner) PresignGetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	return &PresignedRequest{URL: "https://fake/" + aws.ToString(in.Key) + "?get", Method: "GET"}, nil
}
