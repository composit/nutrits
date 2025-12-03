// Package jobs provides DynamoDB-based job storage for async processing.
package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

// Status represents the current state of a job.
type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusComplete   Status = "complete"
	StatusFailed     Status = "failed"
)

// Job represents an async processing job.
type Job struct {
	JobID       string          `json:"job_id"`
	UserID      int             `json:"user_id"`
	Status      Status          `json:"status"`
	JobType     string          `json:"job_type"`
	Input       json.RawMessage `json:"input,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       string          `json:"error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	ExpiresAt   int64           `json:"expires_at"` // Unix timestamp for TTL
}

// Store provides DynamoDB operations for jobs.
type Store struct {
	client    *dynamodb.Client
	tableName string
}

// NewStore creates a new jobs store.
func NewStore(client *dynamodb.Client) *Store {
	tableName := os.Getenv("JOBS_TABLE_NAME")
	if tableName == "" {
		tableName = "nutrits-jobs"
	}
	return &Store{
		client:    client,
		tableName: tableName,
	}
}

// Create creates a new job and returns its ID.
func (s *Store) Create(ctx context.Context, userID int, jobType string, input json.RawMessage) (*Job, error) {
	now := time.Now()
	job := &Job{
		JobID:     uuid.New().String(),
		UserID:    userID,
		Status:    StatusPending,
		JobType:   jobType,
		Input:     input,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour).Unix(), // TTL: 24 hours
	}

	item := map[string]types.AttributeValue{
		"job_id":     &types.AttributeValueMemberS{Value: job.JobID},
		"user_id":    &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", job.UserID)},
		"status":     &types.AttributeValueMemberS{Value: string(job.Status)},
		"job_type":   &types.AttributeValueMemberS{Value: job.JobType},
		"created_at": &types.AttributeValueMemberS{Value: job.CreatedAt.Format(time.RFC3339)},
		"updated_at": &types.AttributeValueMemberS{Value: job.UpdatedAt.Format(time.RFC3339)},
		"expires_at": &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", job.ExpiresAt)},
	}

	if len(input) > 0 {
		item["input"] = &types.AttributeValueMemberS{Value: string(input)}
	}

	_, err := s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.tableName),
		Item:      item,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	return job, nil
}

// Get retrieves a job by ID.
func (s *Store) Get(ctx context.Context, jobID string) (*Job, error) {
	result, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]types.AttributeValue{
			"job_id": &types.AttributeValueMemberS{Value: jobID},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	if result.Item == nil {
		return nil, nil // Job not found
	}

	return parseJob(result.Item)
}

// UpdateStatus updates a job's status.
func (s *Store) UpdateStatus(ctx context.Context, jobID string, status Status) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]types.AttributeValue{
			"job_id": &types.AttributeValueMemberS{Value: jobID},
		},
		UpdateExpression: aws.String("SET #status = :status, updated_at = :updated_at"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(status)},
			":updated_at": &types.AttributeValueMemberS{Value: time.Now().Format(time.RFC3339)},
		},
	})
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}
	return nil
}

// Complete marks a job as complete with the result.
func (s *Store) Complete(ctx context.Context, jobID string, result json.RawMessage) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]types.AttributeValue{
			"job_id": &types.AttributeValueMemberS{Value: jobID},
		},
		UpdateExpression: aws.String("SET #status = :status, #result = :result, updated_at = :updated_at"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#result": "result",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(StatusComplete)},
			":result":     &types.AttributeValueMemberS{Value: string(result)},
			":updated_at": &types.AttributeValueMemberS{Value: time.Now().Format(time.RFC3339)},
		},
	})
	if err != nil {
		return fmt.Errorf("failed to complete job: %w", err)
	}
	return nil
}

// Fail marks a job as failed with an error message.
func (s *Store) Fail(ctx context.Context, jobID string, errMsg string) error {
	_, err := s.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.tableName),
		Key: map[string]types.AttributeValue{
			"job_id": &types.AttributeValueMemberS{Value: jobID},
		},
		UpdateExpression: aws.String("SET #status = :status, #error = :error, updated_at = :updated_at"),
		ExpressionAttributeNames: map[string]string{
			"#status": "status",
			"#error":  "error",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":status":     &types.AttributeValueMemberS{Value: string(StatusFailed)},
			":error":      &types.AttributeValueMemberS{Value: errMsg},
			":updated_at": &types.AttributeValueMemberS{Value: time.Now().Format(time.RFC3339)},
		},
	})
	if err != nil {
		return fmt.Errorf("failed to mark job as failed: %w", err)
	}
	return nil
}

func parseJob(item map[string]types.AttributeValue) (*Job, error) {
	job := &Job{}

	if v, ok := item["job_id"].(*types.AttributeValueMemberS); ok {
		job.JobID = v.Value
	}
	if v, ok := item["user_id"].(*types.AttributeValueMemberN); ok {
		fmt.Sscanf(v.Value, "%d", &job.UserID)
	}
	if v, ok := item["status"].(*types.AttributeValueMemberS); ok {
		job.Status = Status(v.Value)
	}
	if v, ok := item["job_type"].(*types.AttributeValueMemberS); ok {
		job.JobType = v.Value
	}
	if v, ok := item["input"].(*types.AttributeValueMemberS); ok {
		job.Input = json.RawMessage(v.Value)
	}
	if v, ok := item["result"].(*types.AttributeValueMemberS); ok {
		job.Result = json.RawMessage(v.Value)
	}
	if v, ok := item["error"].(*types.AttributeValueMemberS); ok {
		job.Error = v.Value
	}
	if v, ok := item["created_at"].(*types.AttributeValueMemberS); ok {
		job.CreatedAt, _ = time.Parse(time.RFC3339, v.Value)
	}
	if v, ok := item["updated_at"].(*types.AttributeValueMemberS); ok {
		job.UpdatedAt, _ = time.Parse(time.RFC3339, v.Value)
	}
	if v, ok := item["expires_at"].(*types.AttributeValueMemberN); ok {
		fmt.Sscanf(v.Value, "%d", &job.ExpiresAt)
	}

	return job, nil
}
