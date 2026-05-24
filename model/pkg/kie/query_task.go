package kie

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	queryTaskBaseURL = "https://api.kie.ai"
	queryTaskPath    = "/api/v1/jobs/recordInfo"
)

// TaskStatus represents the status of a KIE task.
type TaskStatus string

const (
	TaskStatusPending    TaskStatus = "pending"
	TaskStatusProcessing TaskStatus = "processing"
	TaskStatusSuccess    TaskStatus = "success"
	TaskStatusFailed     TaskStatus = "failed"
)

// QueryTaskResponse represents the response from KIE recordInfo endpoint.
type QueryTaskResponse struct {
	Code    int             `json:"code"`
	Msg     string          `json:"msg,omitempty"`
	Message string          `json:"message,omitempty"`
	Data    *QueryTaskData  `json:"data,omitempty"`
}

// QueryTaskData contains the task details.
type QueryTaskData struct {
	TaskID     string          `json:"task_id,omitempty"`
	TaskId     string          `json:"taskId,omitempty"`
	Status     string          `json:"status,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	ResultURL  string          `json:"resultUrl,omitempty"`
	ResultURLs []string        `json:"resultUrls,omitempty"`
	VideoURL   string          `json:"videoUrl,omitempty"`
	VideoURLs  []string        `json:"videoUrls,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  string          `json:"createdAt,omitempty"`
	UpdatedAt  string          `json:"updatedAt,omitempty"`
}

// GetTaskID returns task ID from either field.
func (d *QueryTaskData) GetTaskID() string {
	if d.TaskID != "" {
		return d.TaskID
	}
	return d.TaskId
}

// IsCompleted returns true if task finished (success or failed).
func (d *QueryTaskData) IsCompleted() bool {
	status := strings.ToLower(d.Status)
	return status == string(TaskStatusSuccess) || status == string(TaskStatusFailed)
}

// IsSuccess returns true if task completed successfully.
func (d *QueryTaskData) IsSuccess() bool {
	return strings.ToLower(d.Status) == string(TaskStatusSuccess)
}

// IsFailed returns true if task failed.
func (d *QueryTaskData) IsFailed() bool {
	return strings.ToLower(d.Status) == string(TaskStatusFailed)
}

// HasResult returns true if task has a result URL.
func (d *QueryTaskData) HasResult() bool {
	return d.ResultURL != "" || len(d.ResultURLs) > 0 || d.VideoURL != "" || len(d.VideoURLs) > 0 || len(d.Result) > 0
}

// ToResultJSON converts task data to JSON string for storage.
func (d *QueryTaskData) ToResultJSON() (string, error) {
	bytes, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// QueryTask queries the status of a task from KIE API.
func QueryTask(ctx context.Context, token, taskID string) (*QueryTaskResponse, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("kie query: empty token")
	}

	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("kie query: empty task_id")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s%s?taskId=%s", queryTaskBaseURL, queryTaskPath, taskID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("kie query: build request failed: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("kie query: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("kie query: read body failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kie query: unexpected status %d: %s", resp.StatusCode, truncateBody(body))
	}

	var result QueryTaskResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("kie query: unmarshal failed: %w", err)
	}

	if result.Code != 200 && result.Code != http.StatusOK {
		msg := result.Msg
		if msg == "" {
			msg = result.Message
		}
		return nil, fmt.Errorf("kie query: service error code=%d: %s", result.Code, msg)
	}

	return &result, nil
}
