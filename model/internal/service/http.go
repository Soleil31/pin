package service

import (
	"net/http"
	"time"
)

// httpClient is the narrow interface used by service methods that call
// external HTTP APIs (Pinterest, KIE).  Extracted as an interface to make
// the service layer easy to stub in tests.
type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

func defaultHTTPClient() httpClient {
	return &http.Client{Timeout: 30 * time.Second}
}
