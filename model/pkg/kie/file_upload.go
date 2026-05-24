package kie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	fileUploadBaseURL    = "https://kieai.redpandaai.co"
	fileURLUploadPath    = "/api/file-url-upload"
	fileStreamUploadPath = "/api/file-stream-upload"

	defaultUploadPath = "uploads"
)

type fileURLUploadRequest struct {
	FileURL    string `json:"fileUrl"`
	UploadPath string `json:"uploadPath"`
	FileName   string `json:"fileName,omitempty"`
}

type fileUploadResponse struct {
	Success bool   `json:"success"`
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Data    struct {
		DownloadURL string `json:"downloadUrl"`
	} `json:"data"`
}

func UploadFileByStream(ctx context.Context, token string, source io.Reader, uploadPath, fileName string) (string, error) {
	return uploadFileByStream(ctx, token, source, uploadPath, fileName)
}

func MakePublicFileURL(ctx context.Context, token, sourceURL, uploadPath, objectKey string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("kie upload: empty token")
	}

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		return "", errors.New("kie upload: empty source url")
	}

	parsed, err := url.Parse(sourceURL)
	if err != nil {
		return "", fmt.Errorf("kie upload: invalid source url: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("kie upload: invalid source url scheme: %s", parsed.Scheme)
	}

	uploadPath = strings.Trim(strings.TrimSpace(uploadPath), "/")
	if uploadPath == "" {
		uploadPath = defaultUploadPath
	}

	fileName := fileNameFromObjectKey(objectKey)
	if fileName == "" {
		fileName = fileNameFromURL(parsed)
	}
	if fileName == "" {
		fileName = "file"
	}

	timeout := 2 * time.Minute
	if isLikelyLargeFileName(fileName) {
		timeout = 6 * time.Minute
	}

	uploadCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if uploadURL, err := uploadFileByURL(uploadCtx, token, sourceURL, uploadPath, fileName); err == nil {
		return uploadURL, nil
	}

	downloadCtx, downloadCancel := context.WithTimeout(ctx, timeout)
	defer downloadCancel()

	downloadReq, err := http.NewRequestWithContext(downloadCtx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return "", err
	}

	downloadResp, err := http.DefaultClient.Do(downloadReq)
	if err != nil {
		return "", err
	}
	defer downloadResp.Body.Close()

	if downloadResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(downloadResp.Body)
		return "", fmt.Errorf("kie upload: failed to download source file, status=%d: %s", downloadResp.StatusCode, truncateBody(body))
	}

	return uploadFileByStream(uploadCtx, token, downloadResp.Body, uploadPath, fileName)
}

func uploadFileByURL(ctx context.Context, token, sourceURL, uploadPath, fileName string) (string, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		return "", errors.New("kie upload: empty source url")
	}

	uploadPath = strings.Trim(strings.TrimSpace(uploadPath), "/")
	if uploadPath == "" {
		uploadPath = defaultUploadPath
	}

	reqBody := fileURLUploadRequest{
		FileURL:    sourceURL,
		UploadPath: uploadPath,
	}
	if strings.TrimSpace(fileName) != "" {
		reqBody.FileName = fileName
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fileUploadBaseURL+fileURLUploadPath, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", strings.TrimSpace(token)))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("kie upload: unexpected status %d: %s", resp.StatusCode, truncateBody(respBody))
	}

	var parsedResp fileUploadResponse
	if err := json.Unmarshal(respBody, &parsedResp); err != nil {
		return "", fmt.Errorf("kie upload: failed to parse response: %w: %s", err, truncateBody(respBody))
	}
	if !parsedResp.Success || parsedResp.Code != 200 || strings.TrimSpace(parsedResp.Data.DownloadURL) == "" {
		return "", fmt.Errorf("kie upload: failed, code=%d, msg=%s", parsedResp.Code, strings.TrimSpace(parsedResp.Msg))
	}

	return strings.TrimSpace(parsedResp.Data.DownloadURL), nil
}

func uploadFileByStream(ctx context.Context, token string, source io.Reader, uploadPath, fileName string) (string, error) {
	if source == nil {
		return "", errors.New("kie upload: nil source reader")
	}

	uploadPath = strings.Trim(strings.TrimSpace(uploadPath), "/")
	if uploadPath == "" {
		uploadPath = defaultUploadPath
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		fileName = "file"
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()

	errCh := make(chan error, 1)
	go func() {
		defer close(errCh)
		defer pw.Close()

		if err := mw.WriteField("uploadPath", uploadPath); err != nil {
			_ = pw.CloseWithError(err)
			errCh <- err
			return
		}
		if err := mw.WriteField("fileName", fileName); err != nil {
			_ = pw.CloseWithError(err)
			errCh <- err
			return
		}

		part, err := mw.CreateFormFile("file", fileName)
		if err != nil {
			_ = pw.CloseWithError(err)
			errCh <- err
			return
		}
		if _, err := io.Copy(part, source); err != nil {
			_ = pw.CloseWithError(err)
			errCh <- err
			return
		}

		if err := mw.Close(); err != nil {
			_ = pw.CloseWithError(err)
			errCh <- err
			return
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fileUploadBaseURL+fileStreamUploadPath, pr)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", strings.TrimSpace(token)))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		select {
		case writerErr := <-errCh:
			if writerErr != nil {
				return "", writerErr
			}
		default:
		}
		return "", fmt.Errorf("kie upload: unexpected status %d: %s", resp.StatusCode, truncateBody(respBody))
	}

	var parsedResp fileUploadResponse
	if err := json.Unmarshal(respBody, &parsedResp); err != nil {
		return "", fmt.Errorf("kie upload: failed to parse response: %w: %s", err, truncateBody(respBody))
	}
	if !parsedResp.Success || parsedResp.Code != 200 || strings.TrimSpace(parsedResp.Data.DownloadURL) == "" {
		return "", fmt.Errorf("kie upload: failed, code=%d, msg=%s", parsedResp.Code, strings.TrimSpace(parsedResp.Msg))
	}

	return strings.TrimSpace(parsedResp.Data.DownloadURL), nil
}

func fileNameFromObjectKey(objectKey string) string {
	fileName := strings.TrimSpace(path.Base(strings.TrimSpace(objectKey)))
	if fileName == "" || fileName == "." || fileName == "/" {
		return ""
	}
	return fileName
}

func fileNameFromURL(parsed *url.URL) string {
	if parsed == nil {
		return ""
	}
	fileName := strings.TrimSpace(path.Base(strings.TrimSpace(parsed.Path)))
	if fileName == "" || fileName == "." || fileName == "/" {
		return ""
	}
	return fileName
}

func isLikelyLargeFileName(fileName string) bool {
	switch strings.ToLower(path.Ext(strings.TrimSpace(fileName))) {
	case ".mp4", ".mov", ".mkv":
		return true
	default:
		return false
	}
}

func truncateBody(body []byte) string {
	const limit = 2048
	if len(body) <= limit {
		return string(body)
	}
	return string(body[:limit]) + "…"
}
