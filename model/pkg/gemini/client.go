package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
	"google.golang.org/genai"
)

const (
	ModelFlash   = "gemini-2.5-flash"
	ModelPro     = "gemini-2.5-pro"
	ModelDefault = ModelFlash
)

// Client is a Gemini API client backed by the official Google genai SDK.
type Client struct {
	apiKey   string
	proxyURL string
	timeout  time.Duration

	mu        sync.Mutex
	genClient *genai.Client
	initDone  bool
	initErr   error
}

// Option configures the Client.
type Option func(*Client)

// WithProxyURL sets a SOCKS5 proxy URL for the Gemini API connection.
func WithProxyURL(url string) Option {
	return func(c *Client) {
		if url != "" {
			c.proxyURL = url
		}
	}
}

// WithTimeout sets the HTTP client timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// APIKey returns the raw API key used by the client.  Exposed so that
// downstream packages (e.g. pintext) can pass the key to legacy HTTP callers.
func (c *Client) APIKey() string { return c.apiKey }

// New creates a new Gemini client.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:  apiKey,
		timeout: 5 * time.Minute,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ensureInitialized lazily creates the underlying genai.Client.
func (c *Client) ensureInitialized(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.initDone {
		return c.initErr
	}

	cfg := &genai.ClientConfig{
		APIKey:  c.apiKey,
		Backend: genai.BackendGeminiAPI,
	}

	var httpClient *http.Client

	if c.proxyURL != "" {
		u, err := url.Parse(c.proxyURL)
		if err != nil {
			c.initErr = fmt.Errorf("gemini: parse proxy url: %w", err)
			c.initDone = true
			return c.initErr
		}

		var auth *proxy.Auth
		if u.User != nil {
			auth = &proxy.Auth{User: u.User.Username()}
			if p, ok := u.User.Password(); ok {
				auth.Password = p
			}
		}

		dialer, err := proxy.SOCKS5("tcp", u.Host, auth, proxy.Direct)
		if err != nil {
			c.initErr = fmt.Errorf("gemini: create socks5 proxy: %w", err)
			c.initDone = true
			return c.initErr
		}
		httpClient = &http.Client{
			Transport: &http.Transport{
				DialContext: func(_ context.Context, network, addr string) (net.Conn, error) {
					return dialer.Dial(network, addr)
				},
			},
			Timeout: c.timeout,
		}
	} else {
		httpClient = &http.Client{Timeout: c.timeout}
	}

	cfg.HTTPClient = httpClient

	client, err := genai.NewClient(ctx, cfg)
	if err != nil {
		c.initErr = fmt.Errorf("gemini: create client: %w", err)
		c.initDone = true
		return c.initErr
	}

	c.genClient = client
	c.initDone = true
	return nil
}

// Message represents a chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ResponseFormat specifies structured output format (JSON Schema).
type ResponseFormat struct {
	Type       string     `json:"type"`
	JSONSchema JSONSchema `json:"json_schema"`
}

// JSONSchema describes a JSON Schema for structured outputs.
type JSONSchema struct {
	Name   string      `json:"name"`
	Strict bool        `json:"strict"`
	Schema interface{} `json:"schema"`
}

// ChatOptions configures the chat request.
type ChatOptions struct {
	UseGoogleSearch bool
	ReasoningEffort string // kept for API compat; not used by native SDK
	IncludeThoughts bool   // kept for API compat; not used by native SDK
	ResponseFormat  *ResponseFormat
	Temperature     *float64 // 0.0-2.0, lower = more deterministic
}

// DefaultChatOptions returns default chat options with Google Search enabled.
func DefaultChatOptions() ChatOptions {
	return ChatOptions{
		UseGoogleSearch: true,
		ReasoningEffort: "low",
		IncludeThoughts: false,
	}
}

// Chat sends a single-prompt chat request and returns the response content.
func (c *Client) Chat(ctx context.Context, prompt string, opts ChatOptions) (string, error) {
	return c.ChatWithMessages(ctx, []Message{{Role: "user", Content: prompt}}, opts)
}

// ChatWithMessages sends a chat completion request with multiple messages.
func (c *Client) ChatWithMessages(ctx context.Context, messages []Message, opts ChatOptions) (string, error) {
	if err := c.ensureInitialized(ctx); err != nil {
		return "", err
	}

	// Separate system/developer messages from conversation messages.
	var systemParts []*genai.Part
	var contents []*genai.Content

	for _, msg := range messages {
		switch msg.Role {
		case "system", "developer":
			systemParts = append(systemParts, genai.NewPartFromText(msg.Content))
		case "assistant", "model":
			contents = append(contents, &genai.Content{
				Role:  "model",
				Parts: []*genai.Part{genai.NewPartFromText(msg.Content)},
			})
		default: // "user" and anything else
			contents = append(contents, &genai.Content{
				Role:  "user",
				Parts: []*genai.Part{genai.NewPartFromText(msg.Content)},
			})
		}
	}

	config := &genai.GenerateContentConfig{}

	// System instruction from developer/system messages.
	if len(systemParts) > 0 {
		config.SystemInstruction = &genai.Content{Parts: systemParts}
	}

	// Temperature.
	if opts.Temperature != nil {
		t := float32(*opts.Temperature)
		config.Temperature = &t
	}

	// Google Search tool.
	if opts.UseGoogleSearch {
		config.Tools = []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}}
	}

	// ResponseFormat → ResponseMIMEType + ResponseSchema.
	hasSchema := opts.ResponseFormat != nil
	if hasSchema && !opts.UseGoogleSearch {
		config.ResponseMIMEType = "application/json"
		if opts.ResponseFormat.JSONSchema.Schema != nil {
			if schemaMap, ok := opts.ResponseFormat.JSONSchema.Schema.(map[string]interface{}); ok {
				if genaiSchema, err := OpenAISchemaToGenai(schemaMap); err == nil {
					config.ResponseSchema = genaiSchema
				}
			}
		}
	} else if hasSchema && opts.UseGoogleSearch {
		// GoogleSearch and ResponseSchema are mutually exclusive in the SDK.
		// Embed the schema instruction in the system prompt as a fallback.
		schemaJSON, _ := json.Marshal(opts.ResponseFormat.JSONSchema.Schema)
		schemaText := "\n\nYour response MUST be valid JSON conforming to this schema:\n" +
			string(schemaJSON) + "\nRespond with ONLY valid JSON, no markdown."
		if config.SystemInstruction != nil {
			config.SystemInstruction.Parts = append(
				config.SystemInstruction.Parts,
				genai.NewPartFromText(schemaText),
			)
		} else {
			config.SystemInstruction = &genai.Content{
				Parts: []*genai.Part{genai.NewPartFromText(schemaText)},
			}
		}
	}

	resp, err := c.generateWithRetries(ctx, contents, config)
	if err != nil {
		return "", err
	}

	return extractResponseText(resp)
}

// ChatMultimodal sends a request with a system prompt, user text, and optional image URLs.
// Used by Pinterest sub-packages that need multimodal (text+image) analysis.
func (c *Client) ChatMultimodal(ctx context.Context, systemPrompt, userText string, imageURLs []string, opts ChatOptions) (string, error) {
	if err := c.ensureInitialized(ctx); err != nil {
		return "", err
	}

	config := &genai.GenerateContentConfig{}

	if systemPrompt != "" {
		config.SystemInstruction = &genai.Content{
			Parts: []*genai.Part{genai.NewPartFromText(systemPrompt)},
		}
	}

	if opts.Temperature != nil {
		t := float32(*opts.Temperature)
		config.Temperature = &t
	}

	if opts.UseGoogleSearch {
		config.Tools = []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}}
	}

	if opts.ResponseFormat != nil && !opts.UseGoogleSearch {
		config.ResponseMIMEType = "application/json"
		if opts.ResponseFormat.JSONSchema.Schema != nil {
			if schemaMap, ok := opts.ResponseFormat.JSONSchema.Schema.(map[string]interface{}); ok {
				if genaiSchema, err := OpenAISchemaToGenai(schemaMap); err == nil {
					config.ResponseSchema = genaiSchema
				}
			}
		}
	}

	// Build user content: text + downloaded images.
	parts := []*genai.Part{genai.NewPartFromText(userText)}

	for _, imgURL := range imageURLs {
		imgData, mimeType, err := downloadImage(ctx, imgURL)
		if err != nil {
			continue
		}
		parts = append(parts, &genai.Part{
			InlineData: &genai.Blob{
				MIMEType: mimeType,
				Data:     imgData,
			},
		})
	}

	contents := []*genai.Content{{Role: "user", Parts: parts}}

	resp, err := c.generateWithRetries(ctx, contents, config)
	if err != nil {
		return "", err
	}

	return extractResponseText(resp)
}

const generateMaxRetries = 3

// fallbackModels defines the model fallback order for retries.
var fallbackModels = []string{ModelDefault, ModelPro}

// generateWithRetries calls GenerateContent with retries on transient errors (503, 429).
// If the primary model is unavailable after all retries, falls back to the next model.
func (c *Client) generateWithRetries(ctx context.Context, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	var lastErr error
	for _, model := range fallbackModels {
		for attempt := range generateMaxRetries {
			resp, err := c.genClient.Models.GenerateContent(ctx, model, contents, config)
			if err == nil {
				return resp, nil
			}
			lastErr = err
			errMsg := err.Error()
			isRetryable := strings.Contains(errMsg, "503") ||
				strings.Contains(errMsg, "429") ||
				strings.Contains(errMsg, "UNAVAILABLE") ||
				strings.Contains(errMsg, "RESOURCE_EXHAUSTED") ||
				strings.Contains(errMsg, "high demand")
			if !isRetryable {
				return nil, fmt.Errorf("gemini: generate content (%s): %w", model, err)
			}
			if attempt < generateMaxRetries-1 {
				time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
			}
		}
	}
	return nil, fmt.Errorf("gemini: generate content (all models exhausted after retries): %w", lastErr)
}

// extractResponseText extracts the concatenated text from a GenerateContentResponse.
func extractResponseText(resp *genai.GenerateContentResponse) (string, error) {
	if resp == nil {
		return "", fmt.Errorf("gemini: nil response")
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("gemini: no candidates in response")
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil || len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("gemini: no content parts in response")
	}

	var sb strings.Builder
	for _, part := range candidate.Content.Parts {
		if part.Text != "" {
			sb.WriteString(part.Text)
		}
	}

	result := sb.String()
	if result == "" {
		return "", fmt.Errorf("gemini: empty text in response")
	}

	return result, nil
}
