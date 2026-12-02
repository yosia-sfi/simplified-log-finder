// Package api holds the HTTP layer: router, error envelope, health and operational endpoints.
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v4"
)

// ErrorEnvelope is the shape of every error response (design, API Contract).
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Pinger checks a dependency for /readyz.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server wires the Echo router.
type Server struct {
	Echo     *echo.Echo
	log      *slog.Logger
	db       Pinger
	requests atomic.Int64
	failures atomic.Int64
}

// New builds the router. db may be nil in unit tests; /readyz then reports ready.
func New(log *slog.Logger, db Pinger) *Server {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	s := &Server{Echo: e, log: log, db: db}

	e.HTTPErrorHandler = s.errorHandler
	e.Use(s.accessLog)

	e.GET("/healthz", s.healthz)
	e.GET("/readyz", s.readyz)
	e.GET("/metrics", s.metrics)
	return s
}

// accessLog logs method, path pattern, status and duration only. Never query strings,
// headers or bodies (log hygiene, DoD item 5).
func (s *Server) accessLog(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		start := time.Now()
		err := next(c)
		if err != nil {
			c.Echo().HTTPErrorHandler(err, c)
		}
		status := c.Response().Status
		s.requests.Add(1)
		if status >= 500 {
			s.failures.Add(1)
		}
		s.log.Info("request",
			"method", c.Request().Method,
			"path", c.Path(),
			"status", status,
			"duration_ms", time.Since(start).Milliseconds())
		return nil
	}
}

func (s *Server) errorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	code, body := http.StatusInternalServerError, ErrorBody{Code: "internal", Message: "Something went wrong."}
	if he, ok := err.(*echo.HTTPError); ok {
		code = he.Code
		switch he.Code {
		case http.StatusNotFound:
			body = ErrorBody{Code: "not_found", Message: "Not found."}
		case http.StatusMethodNotAllowed:
			body = ErrorBody{Code: "method_not_allowed", Message: "Method not allowed."}
		default:
			body = ErrorBody{Code: "error", Message: http.StatusText(he.Code)}
		}
	}
	_ = c.JSON(code, ErrorEnvelope{Error: body})
}

func (s *Server) healthz(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(c echo.Context) error {
	if s.db != nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			return c.JSON(http.StatusServiceUnavailable, ErrorEnvelope{Error: ErrorBody{
				Code: "not_ready", Message: "Database is not reachable."}})
		}
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
}

// metrics exposes operational counters in Prometheus text format. No user or content data.
func (s *Server) metrics(c echo.Context) error {
	body := fmt.Sprintf(
		"# TYPE finder_http_requests_total counter\nfinder_http_requests_total %d\n"+
			"# TYPE finder_http_errors_total counter\nfinder_http_errors_total %d\n",
		s.requests.Load(), s.failures.Load())
	return c.String(http.StatusOK, body)
}
