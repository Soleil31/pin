package apierror

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type APIError struct {
	Status int
	Code   int
	Msg    string
	Body   string
}

func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}

	msg := e.Msg
	if msg == "" {
		msg = "unknown error"
	}

	if e.Code != 0 {
		return fmt.Sprintf("pinterest api error: status=%d code=%d msg=%s", e.Status, e.Code, msg)
	}
	return fmt.Sprintf("pinterest api error: status=%d msg=%s", e.Status, msg)
}

type apiErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func Parse(status int, body []byte) error {
	var apiErr apiErrorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil {
		msg := strings.TrimSpace(apiErr.Message)
		if msg != "" || apiErr.Code != 0 {
			return &APIError{
				Status: status,
				Code:   apiErr.Code,
				Msg:    msg,
				Body:   string(body),
			}
		}
	}
	return &APIError{
		Status: status,
		Msg:    "unknown error",
		Body:   string(body),
	}
}

// IsRestrictedFeatureError checks if the error is due to a restricted Pinterest feature.
func IsRestrictedFeatureError(err error) bool {
	if err == nil {
		return false
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		return false
	}
	return apiErr.Status == 401 && strings.Contains(apiErr.Msg, "restricted feature")
}

// IsPinEditRestrictedError checks if the error is specifically about pin_edit restriction.
func IsPinEditRestrictedError(err error) bool {
	if err == nil {
		return false
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		return false
	}
	return apiErr.Status == 401 && strings.Contains(apiErr.Msg, "pin_edit")
}

// IsPermissionDeniedError checks if the error is a 403 permission denied error.
func IsPermissionDeniedError(err error) bool {
	if err == nil {
		return false
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		return false
	}
	return apiErr.Status == 403
}
