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
	veoRecordInfoPath = "/api/v1/veo/record-info"
)

// VeoSuccessFlag represents the Veo task completion status.
type VeoSuccessFlag int

const (
	VeoSuccessFlagGenerating VeoSuccessFlag = 0
	VeoSuccessFlagSuccess    VeoSuccessFlag = 1
	VeoSuccessFlagFailed     VeoSuccessFlag = 2
	VeoSuccessFlagGenFailed  VeoSuccessFlag = 3
)

// VeoQueryResponse represents the response from Veo record-info endpoint.
type VeoQueryResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg,omitempty"`
	Data *VeoQueryData `json:"data,omitempty"`
}

// VeoQueryData contains the Veo task details.
type VeoQueryData struct {
	TaskID       string          `json:"taskId,omitempty"`
	SuccessFlag  VeoSuccessFlag  `json:"successFlag"`
	ErrorCode    *int            `json:"errorCode,omitempty"`
	ErrorMessage string          `json:"errorMessage,omitempty"`
	FallbackFlag bool            `json:"fallbackFlag,omitempty"`
	Response     *VeoQueryResult `json:"response,omitempty"`
}

// VeoQueryResult contains the video generation result.
type VeoQueryResult struct {
	TaskID     string   `json:"taskId,omitempty"`
	ResultURLs []string `json:"resultUrls,omitempty"`
	OriginURLs []string `json:"originUrls,omitempty"`
	Resolution string   `json:"resolution,omitempty"`
}

// IsCompleted returns true if the Veo task finished (success or failed).
func (d *VeoQueryData) IsCompleted() bool {
	return d.SuccessFlag == VeoSuccessFlagSuccess ||
		d.SuccessFlag == VeoSuccessFlagFailed ||
		d.SuccessFlag == VeoSuccessFlagGenFailed
}

// IsSuccess returns true if the Veo task completed successfully.
func (d *VeoQueryData) IsSuccess() bool {
	return d.SuccessFlag == VeoSuccessFlagSuccess
}

// IsFailed returns true if the Veo task failed.
func (d *VeoQueryData) IsFailed() bool {
	return d.SuccessFlag == VeoSuccessFlagFailed || d.SuccessFlag == VeoSuccessFlagGenFailed
}

// HasResult returns true if the Veo task has result URLs.
func (d *VeoQueryData) HasResult() bool {
	return d.Response != nil && len(d.Response.ResultURLs) > 0
}

// ToQueryTaskData converts VeoQueryData to the common QueryTaskData format
// so that the watchdog can process it uniformly.
func (d *VeoQueryData) ToQueryTaskData() *QueryTaskData {
	status := string(TaskStatusPending)
	switch {
	case d.IsSuccess():
		status = string(TaskStatusSuccess)
	case d.IsFailed():
		status = string(TaskStatusFailed)
	}

	qtd := &QueryTaskData{
		TaskId: d.TaskID,
		Status: status,
		Error:  d.ErrorMessage,
	}

	if d.Response != nil {
		qtd.ResultURLs = d.Response.ResultURLs
	}

	return qtd
}

// QueryVeoTask queries the status of a Veo task from KIE API.
func QueryVeoTask(ctx context.Context, token, taskID string) (*QueryTaskResponse, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("veo query: empty token")
	}

	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("veo query: empty task_id")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s%s?taskId=%s", queryTaskBaseURL, veoRecordInfoPath, taskID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("veo query: build request failed: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("veo query: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("veo query: read body failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("veo query: unexpected status %d: %s", resp.StatusCode, truncateBody(body))
	}

	var veoResp VeoQueryResponse
	if err := json.Unmarshal(body, &veoResp); err != nil {
		return nil, fmt.Errorf("veo query: unmarshal failed: %w", err)
	}

	if veoResp.Code != 200 {
		msg := veoResp.Msg
		return nil, fmt.Errorf("veo query: service error code=%d: %s", veoResp.Code, msg)
	}

	if veoResp.Data == nil {
		return &QueryTaskResponse{Code: veoResp.Code, Msg: veoResp.Msg}, nil
	}

	// Convert to common format for watchdog compatibility
	return &QueryTaskResponse{
		Code: veoResp.Code,
		Msg:  veoResp.Msg,
		Data: veoResp.Data.ToQueryTaskData(),
	}, nil
}
