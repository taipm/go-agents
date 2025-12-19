// Package server provides HTTP server functionality for crew execution.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	goagents "github.com/taipm/go-agents"
	"github.com/taipm/go-agents/crew"
	"github.com/taipm/go-agents/streaming"
)

// Request represents an incoming crew execution request.
type Request struct {
	Query   string            `json:"query"`
	History []goagents.Message `json:"history,omitempty"`
}

// Response represents a JSON response.
type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// Handler handles HTTP requests for crew execution.
type Handler struct {
	crew     *goagents.Crew
	provider goagents.Provider
	mu       sync.RWMutex
}

// NewHandler creates a new HTTP handler.
func NewHandler(c *goagents.Crew, provider goagents.Provider) *Handler {
	return &Handler{
		crew:     c,
		provider: provider,
	}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/crew/execute":
		h.handleExecute(w, r)
	case "/api/crew/stream":
		h.handleStream(w, r)
	case "/health":
		h.handleHealth(w, r)
	default:
		http.NotFound(w, r)
	}
}

// handleHealth handles health check requests.
func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, Response{
		Success: true,
		Data:    map[string]string{"status": "ok"},
	})
}

// handleExecute handles synchronous execution requests.
func (h *Handler) handleExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, Response{
			Error: "method not allowed",
		})
		return
	}

	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, Response{
			Error: fmt.Sprintf("invalid request: %v", err),
		})
		return
	}

	if req.Query == "" {
		writeJSON(w, http.StatusBadRequest, Response{
			Error: "query is required",
		})
		return
	}

	executor, err := crew.NewExecutor(h.crew, h.provider)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, Response{
			Error: fmt.Sprintf("failed to create executor: %v", err),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(h.crew.Settings.TimeoutSeconds)*time.Second)
	defer cancel()

	result, err := executor.Execute(ctx, req.Query)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, Response{
			Error: fmt.Sprintf("execution failed: %v", err),
		})
		return
	}

	writeJSON(w, http.StatusOK, Response{
		Success: true,
		Data:    result,
	})
}

// handleStream handles SSE streaming requests.
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	// Handle preflight
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Parse request
	var req Request
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendSSEError(w, fmt.Sprintf("invalid request: %v", err))
			return
		}
	} else if r.Method == http.MethodGet {
		req.Query = r.URL.Query().Get("query")
	}

	if req.Query == "" {
		sendSSEError(w, "query is required")
		return
	}

	// Create executor
	executor, err := crew.NewExecutor(h.crew, h.provider)
	if err != nil {
		sendSSEError(w, fmt.Sprintf("failed to create executor: %v", err))
		return
	}

	// Create context with timeout
	timeout := time.Duration(h.crew.Settings.TimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = time.Duration(goagents.DefaultTimeout) * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	// Execute with streaming
	eventCh, resultCh := executor.ExecuteStream(ctx, req.Query)

	sseWriter := streaming.NewSSEWriter(w)
	flusher, ok := w.(http.Flusher)
	if !ok {
		sendSSEError(w, "streaming not supported")
		return
	}

	// Stream events
	for {
		select {
		case event, ok := <-eventCh:
			if !ok {
				eventCh = nil
				continue
			}
			if err := sseWriter.Write(event); err != nil {
				return
			}
			flusher.Flush()

		case result, ok := <-resultCh:
			if !ok {
				resultCh = nil
				continue
			}
			// Send completion event
			sseWriter.WriteEvent(goagents.EventComplete, "", result.Response)
			flusher.Flush()

		case <-ctx.Done():
			sseWriter.WriteEvent(goagents.EventError, "", "timeout")
			flusher.Flush()
			return
		}

		if eventCh == nil && resultCh == nil {
			return
		}
	}
}

// sendSSEError sends an error event over SSE.
func sendSSEError(w io.Writer, message string) {
	sseWriter := streaming.NewSSEWriter(w)
	sseWriter.WriteEvent(goagents.EventError, "", message)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

// writeJSON writes a JSON response.
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// Server represents an HTTP server for crew execution.
type Server struct {
	handler *Handler
	server  *http.Server
}

// NewServer creates a new HTTP server.
func NewServer(c *goagents.Crew, provider goagents.Provider, addr string) *Server {
	handler := NewHandler(c, provider)
	mux := http.NewServeMux()
	mux.Handle("/", handler)

	return &Server{
		handler: handler,
		server: &http.Server{
			Addr:    addr,
			Handler: mux,
		},
	}
}

// Start starts the HTTP server.
func (s *Server) Start() error {
	return s.server.ListenAndServe()
}

// Shutdown gracefully shuts down the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

// WithMiddleware wraps the handler with middleware.
func (s *Server) WithMiddleware(middleware func(http.Handler) http.Handler) {
	s.server.Handler = middleware(s.server.Handler)
}

// CORSMiddleware adds CORS headers to responses.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// LoggingMiddleware logs HTTP requests.
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		fmt.Printf("[%s] %s %s %v\n", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	})
}
