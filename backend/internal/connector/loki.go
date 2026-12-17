package connector

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Failure signals of the Loki connector. The messages are fixed text: they never carry the query
// (which holds user values such as a CIF), the address or a credential, because errors can reach logs.
var (
	ErrSourceAuth        = errors.New("the log source rejected the credentials")
	ErrSourceUnavailable = errors.New("the log source is unavailable")
	ErrSourceQuery       = errors.New("the log source rejected the query")
)

// maxBody bounds what one answer may read into memory.
const maxBody = 32 << 20

// LokiConfig describes one Loki Source, taken from a Source_Binding and the Project parameters.
type LokiConfig struct {
	// Endpoint is the base address. It may carry a path prefix, which is how Loki is reached through
	// Grafana's data source proxy: https://<grafana>/api/datasources/proxy/uid/<uid> (design 1.0c).
	Endpoint string
	// AuthType is none, bearer, or basic (the secret is "user:password"). SecretRef names an
	// environment variable or a secret file (see ResolveSecret).
	AuthType  string
	SecretRef string
	// Timeout is loki_timeout, Concurrency is loki_concurrency, Direction is loki_direction
	// (backward keeps the newest lines when the limit is hit, forward the oldest). Zero values
	// take the proposed defaults.
	Timeout     time.Duration
	Concurrency int
	Direction   string
}

// Loki is the read-only connector for one Loki Source. It only issues GET requests.
type Loki struct {
	cfg    LokiConfig
	base   *url.URL
	client *http.Client
	sem    chan struct{}
}

// NewLoki validates the configuration and builds the connector.
func NewLoki(cfg LokiConfig) (*Loki, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("the Loki endpoint must be an http or https address")
	}
	if u.User != nil {
		return nil, errors.New("the Loki endpoint must not carry credentials; use secret_ref")
	}
	u.RawQuery, u.Fragment = "", ""
	switch cfg.AuthType {
	case "", "none":
		cfg.AuthType = "none"
	case "bearer", "basic":
		if strings.TrimSpace(cfg.SecretRef) == "" {
			return nil, errors.New("the Source_Binding needs a secret name for this authentication type")
		}
	default:
		return nil, fmt.Errorf("authentication type %q is not supported by the Loki connector", cfg.AuthType)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 2
	}
	if cfg.Direction != "forward" {
		cfg.Direction = "backward"
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	return &Loki{
		cfg:  cfg,
		base: u,
		sem:  make(chan struct{}, cfg.Concurrency),
		client: &http.Client{
			Transport: tr,
			// A redirect (for example Grafana sending an unauthenticated caller to its sign-in page)
			// is returned as a status, never followed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (l *Loki) Kind() string { return "loki" }

// get issues one read-only request and returns the body, or a classified error.
func (l *Loki) get(ctx context.Context, apiPath string, params url.Values) ([]byte, error) {
	u := *l.base
	u.Path = strings.TrimRight(u.Path, "/") + apiPath
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrSourceQuery
	}
	req.Header.Set("Accept", "application/json")
	switch l.cfg.AuthType {
	case "bearer":
		tok, err := ResolveSecret(l.cfg.SecretRef)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	case "basic":
		cred, err := ResolveSecret(l.cfg.SecretRef)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(cred)))
	}
	resp, err := l.client.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return nil, ErrTimeout
		case errors.Is(err, context.Canceled):
			return nil, context.Canceled
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, ErrTimeout
		}
		return nil, ErrSourceUnavailable // the underlying error text carries the URL, which holds the query
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		(resp.StatusCode >= 300 && resp.StatusCode < 400):
		return nil, ErrSourceAuth
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, ErrBusy
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return nil, ErrSourceQuery
	default:
		return nil, ErrSourceUnavailable
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ErrSourceUnavailable
	}
	return b, nil
}

func (l *Loki) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, l.cfg.Timeout)
}

type queryRangeResp struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string   `json:"stream"`
			Values [][]json.RawMessage `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// Query runs one bounded LogQL query_range call. At most Concurrency queries run at once on this
// Source; the next one is refused with ErrBusy instead of queueing (Req 23.5). Lines come back
// oldest first, whichever direction decided which lines survived the limit.
func (l *Loki) Query(ctx context.Context, q Query) (Result, error) {
	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
	default:
		return Result{}, ErrBusy
	}
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()

	limit := q.Limit
	if limit <= 0 {
		limit = 1001
	}
	params := url.Values{}
	params.Set("query", q.Expression)
	params.Set("start", strconv.FormatInt(q.From.UnixNano(), 10))
	params.Set("end", strconv.FormatInt(q.To.UnixNano(), 10))
	params.Set("limit", strconv.Itoa(limit))
	params.Set("direction", l.cfg.Direction)
	body, err := l.get(ctx, "/loki/api/v1/query_range", params)
	if err != nil {
		return Result{}, err
	}
	var qr queryRangeResp
	if err := json.Unmarshal(body, &qr); err != nil || qr.Status != "success" {
		return Result{}, ErrSourceUnavailable
	}
	var lines []Line
	for _, s := range qr.Data.Result {
		for _, v := range s.Values {
			if len(v) < 2 {
				continue
			}
			var ns, text string
			if json.Unmarshal(v[0], &ns) != nil || json.Unmarshal(v[1], &text) != nil {
				continue
			}
			n, err := strconv.ParseInt(ns, 10, 64)
			if err != nil {
				continue
			}
			lines = append(lines, Line{Time: time.Unix(0, n).UTC(), Labels: s.Stream, Raw: text})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Time.Before(lines[j].Time) })
	return Result{Lines: lines}, nil
}

// Health reports whether the Source answers a cheap read-only call (Req 29.3).
func (l *Loki) Health(ctx context.Context) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	now := time.Now()
	_, err := l.get(ctx, "/loki/api/v1/labels", url.Values{
		"start": {strconv.FormatInt(now.Add(-5*time.Minute).UnixNano(), 10)},
		"end":   {strconv.FormatInt(now.UnixNano(), 10)},
	})
	return err
}

type listResp struct {
	Status string   `json:"status"`
	Data   []string `json:"data"`
}

func (l *Loki) list(ctx context.Context, apiPath string, from, to time.Time) ([]string, error) {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	b, err := l.get(ctx, apiPath, url.Values{
		"start": {strconv.FormatInt(from.UnixNano(), 10)},
		"end":   {strconv.FormatInt(to.UnixNano(), 10)},
	})
	if err != nil {
		return nil, err
	}
	var r listResp
	if json.Unmarshal(b, &r) != nil || r.Status != "success" {
		return nil, ErrSourceUnavailable
	}
	return r.Data, nil
}

// Labels lists the label names seen in the window (spike V-03, V-04).
func (l *Loki) Labels(ctx context.Context, from, to time.Time) ([]string, error) {
	return l.list(ctx, "/loki/api/v1/labels", from, to)
}

// LabelValues lists the values of one label seen in the window (spike V-04).
func (l *Loki) LabelValues(ctx context.Context, label string, from, to time.Time) ([]string, error) {
	return l.list(ctx, "/loki/api/v1/label/"+url.PathEscape(label)+"/values", from, to)
}

// BuildInfo returns the Loki version (spike V-02).
func (l *Loki) BuildInfo(ctx context.Context) (string, error) {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	b, err := l.get(ctx, "/loki/api/v1/status/buildinfo", url.Values{})
	if err != nil {
		return "", err
	}
	var r struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &r) != nil {
		return "", ErrSourceUnavailable
	}
	return r.Version, nil
}

// LokiPool hands out one Loki connector per distinct configuration, so the concurrency limit is
// shared by every search that uses the same Source_Binding. The key holds the secret's name, never
// its value.
type LokiPool struct {
	mu sync.Mutex
	m  map[string]*Loki
}

func NewLokiPool() *LokiPool { return &LokiPool{m: map[string]*Loki{}} }

func (p *LokiPool) Get(cfg LokiConfig) (*Loki, error) {
	key := strings.Join([]string{cfg.Endpoint, cfg.AuthType, cfg.SecretRef, cfg.Timeout.String(),
		strconv.Itoa(cfg.Concurrency), cfg.Direction}, "|")
	p.mu.Lock()
	defer p.mu.Unlock()
	if l, ok := p.m[key]; ok {
		return l, nil
	}
	l, err := NewLoki(cfg)
	if err != nil {
		return nil, err
	}
	p.m[key] = l
	return l, nil
}
