// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"log/slog"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/mr_mattr/nutrits/server/internal/jobs"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// JobsHandler handles job status operations.
type JobsHandler struct {
	jobsStore *jobs.Store
}

// NewJobsHandler creates a new JobsHandler.
func NewJobsHandler(jobsStore *jobs.Store) *JobsHandler {
	return &JobsHandler{
		jobsStore: jobsStore,
	}
}

// GetJobStatus retrieves the status of a job.
func (h *JobsHandler) GetJobStatus(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract job ID from path: /jobs/{jobId}
	jobID := request.PathParameters["jobId"]
	if jobID == "" {
		// Fallback: try to extract from path
		parts := strings.Split(request.Path, "/")
		if len(parts) >= 3 {
			jobID = parts[2]
		}
	}

	if jobID == "" {
		logger.Warn("Missing job ID in request")
		return errorResponse(StatusBadRequest, "Job ID is required"), nil
	}

	userID := middleware.GetUserID(ctx)
	logger.Info("Fetching job status", "job_id", jobID, "user_id", userID)

	job, err := h.jobsStore.Get(ctx, jobID)
	if err != nil {
		logger.Error("Failed to get job", "error", err, "job_id", jobID)
		return errorResponse(StatusInternalError, "Failed to get job status"), nil
	}

	if job == nil {
		logger.Warn("Job not found", "job_id", jobID)
		return errorResponse(StatusNotFound, "Job not found"), nil
	}

	// Verify job belongs to user
	if job.UserID != userID {
		logger.Warn("Job does not belong to user", "job_id", jobID, "job_user_id", job.UserID, "request_user_id", userID)
		return errorResponse(StatusNotFound, "Job not found"), nil
	}

	response := map[string]any{
		"job_id":     job.JobID,
		"status":     job.Status,
		"job_type":   job.JobType,
		"created_at": job.CreatedAt,
		"updated_at": job.UpdatedAt,
	}

	if job.Status == jobs.StatusComplete && len(job.Result) > 0 {
		response["result"] = job.Result
	}

	if job.Status == jobs.StatusFailed && job.Error != "" {
		response["error"] = job.Error
	}

	logger.Info("Job status retrieved", "job_id", jobID, "status", job.Status)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(response),
	}, nil
}
