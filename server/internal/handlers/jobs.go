// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"net/http"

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
func (h *JobsHandler) GetJobStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	// Go 1.22+ path parameter extraction
	jobID := r.PathValue("jobId")
	if jobID == "" {
		logger.Warn("Missing job ID in request")
		Error(w, http.StatusBadRequest, "Job ID is required")
		return
	}

	userID := middleware.GetUserID(ctx)
	logger.Info("Fetching job status", "job_id", jobID, "user_id", userID)

	job, err := h.jobsStore.Get(ctx, jobID)
	if err != nil {
		logger.Error("Failed to get job", "error", err, "job_id", jobID)
		Error(w, http.StatusInternalServerError, "Failed to get job status")
		return
	}

	if job == nil {
		logger.Warn("Job not found", "job_id", jobID)
		Error(w, http.StatusNotFound, "Job not found")
		return
	}

	if job.UserID != userID {
		logger.Warn("Job does not belong to user", "job_id", jobID, "job_user_id", job.UserID, "request_user_id", userID)
		Error(w, http.StatusNotFound, "Job not found")
		return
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
	JSON(w, http.StatusOK, response)
}
