package handler

import (
	"context"
	"net/http"

	"github.com/sirupsen/logrus"

	"thesis/internal/service"
)

// HTTP wires the single OAuth callback endpoint required by thesis 2.1.4.
type HTTP struct {
	svc    service.Service
	logger *logrus.Logger
}

// NewHTTP returns an HTTP handler configured with the service.
func NewHTTP(svc service.Service, logger *logrus.Logger) *HTTP {
	return &HTTP{svc: svc, logger: logger}
}

// Mux registers the callback route and returns a ready-to-serve http.Handler.
func (h *HTTP) Mux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/callbacks/pinterest", h.pinterestCallback)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}

// pinterestCallback receives the authorization code + state from Pinterest
// after the user clicks "Grant access".  See thesis section 2.1.4 for the
// full OAuth 2.0 Authorization Code Grant flow description.
func (h *HTTP) pinterestCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	if state == "" || code == "" {
		http.Error(w, "missing state or code", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30_000_000_000) // 30s
	defer cancel()

	res, err := h.svc.HandlePinterestCallback(ctx, state, code)
	if err != nil {
		h.logger.WithError(err).Error("handler: pinterest callback")
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Pinterest подключён: @" + res.Username + ". Можешь вернуться в Telegram."))
}
