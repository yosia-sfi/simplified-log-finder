package connector

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const proxyPrefix = "/api/datasources/proxy/uid/abc123"

const twoStreams = `{"status":"success","data":{"resultType":"streams","result":[
 {"stream":{"app":"b","namespace":"bcas-uat"},"values":[["1789000003000000000","line three"],["1789000001000000000","line one"]]},
 {"stream":{"app":"a","namespace":"bcas-uat"},"values":[["1789000002000000000","line two"]]}]}}`

func newTestLoki(t *testing.T, h http.HandlerFunc, cfg LokiConfig) (*Loki, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	if cfg.Endpoint == "" {
		cfg.Endpoint = srv.URL + proxyPrefix
	}
	l, err := NewLoki(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return l, srv
}

func window() Query {
	from := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	return Query{From: from, To: from.Add(10 * time.Minute), Expression: `{namespace="bcas-uat"} |= "0000000001"`, Limit: 501}
}

func TestLokiQuerySendsTheBoundedReadThroughAProxyPath(t *testing.T) {
	t.Setenv("TEST_LOKI_TOKEN", "s3cr3t-token-value")
	var gotPath, gotAuth string
	var gotQuery map[string]string
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		gotQuery = map[string]string{}
		for k := range r.URL.Query() {
			gotQuery[k] = r.URL.Query().Get(k)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method %s, a connector only reads", r.Method)
		}
		_, _ = w.Write([]byte(twoStreams))
	}, LokiConfig{AuthType: "bearer", SecretRef: "TEST_LOKI_TOKEN", Direction: "forward"})

	q := window()
	if _, err := l.Query(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	if gotPath != proxyPrefix+"/loki/api/v1/query_range" {
		t.Errorf("path = %q, want the proxy prefix kept and the Loki path appended", gotPath)
	}
	if gotAuth != "Bearer s3cr3t-token-value" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotQuery["query"] != q.Expression || gotQuery["limit"] != "501" || gotQuery["direction"] != "forward" {
		t.Errorf("query params = %v", gotQuery)
	}
	if gotQuery["start"] != "1797498000000000000" || gotQuery["end"] != "1797498600000000000" {
		t.Errorf("start/end = %s/%s, want the window in UTC nanoseconds", gotQuery["start"], gotQuery["end"])
	}
}

func TestLokiMergesStreamsOldestFirst(t *testing.T) {
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(twoStreams)) }, LokiConfig{})
	res, err := l.Query(context.Background(), window())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ln := range res.Lines {
		got = append(got, ln.Raw)
	}
	if strings.Join(got, ",") != "line one,line two,line three" {
		t.Errorf("lines = %v, want oldest first across streams", got)
	}
	if res.Lines[0].Labels["namespace"] != "bcas-uat" {
		t.Errorf("labels were not kept: %v", res.Lines[0].Labels)
	}
	if !res.Lines[0].Time.Equal(time.Unix(0, 1789000001000000000).UTC()) {
		t.Errorf("time = %v", res.Lines[0].Time)
	}
}

func TestLokiWithoutAuthSendsNoAuthorizationHeader(t *testing.T) {
	var hdr string
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}, LokiConfig{AuthType: "none"})
	res, err := l.Query(context.Background(), window())
	if err != nil || len(res.Lines) != 0 {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if hdr != "" {
		t.Errorf("Authorization = %q, want none", hdr)
	}
}

func TestLokiBasicAuthAndSecretFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "loki_credential")
	if err := os.WriteFile(f, []byte("svc:pw-from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var user, pass string
	var ok bool
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok = r.BasicAuth()
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}, LokiConfig{AuthType: "basic", SecretRef: f})
	if _, err := l.Query(context.Background(), window()); err != nil {
		t.Fatal(err)
	}
	if !ok || user != "svc" || pass != "pw-from-file" {
		t.Errorf("basic auth = %v %q %q", ok, user, pass)
	}
}

func TestLokiErrorsAreClassifiedAndNeverCarryTheQueryOrTheSecret(t *testing.T) {
	const secret = "s3cr3t-token-value"
	t.Setenv("TEST_LOKI_TOKEN", secret)
	cases := []struct {
		name   string
		status int
		want   error
	}{
		{"unauthorized", 401, ErrSourceAuth},
		{"forbidden", 403, ErrSourceAuth},
		{"redirect to a sign-in page", 302, ErrSourceAuth},
		{"too many requests", 429, ErrBusy},
		{"bad query", 400, ErrSourceQuery},
		{"server error", 500, ErrSourceUnavailable},
		{"bad gateway", 502, ErrSourceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.status == 302 {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("body that must not be echoed: 0000000001 " + secret))
			}, LokiConfig{AuthType: "bearer", SecretRef: "TEST_LOKI_TOKEN"})
			_, err := l.Query(context.Background(), window())
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			for _, leak := range []string{secret, "0000000001", "127.0.0.1", proxyPrefix} {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("the error leaks %q: %v", leak, err)
				}
			}
		})
	}
}

func TestLokiUnreachableSourceIsUnavailableWithoutLeakingTheAddress(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close() // nothing listens any more
	l, err := NewLoki(LokiConfig{Endpoint: addr + proxyPrefix, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = l.Query(context.Background(), window())
	if !errors.Is(err, ErrSourceUnavailable) {
		t.Fatalf("err = %v, want ErrSourceUnavailable", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "0000000001") {
		t.Errorf("the error leaks the address or the query: %v", err)
	}
}

func TestLokiTimeoutIsErrTimeout(t *testing.T) {
	release := make(chan struct{})
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}, LokiConfig{Timeout: 150 * time.Millisecond})
	t.Cleanup(func() { close(release) })
	start := time.Now()
	_, err := l.Query(context.Background(), window())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("the timeout took %v", time.Since(start))
	}
}

func TestLokiConcurrencyLimitRefusesTheNextSearchWithErrBusy(t *testing.T) {
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}, LokiConfig{Concurrency: 2, Timeout: 5 * time.Second})

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := l.Query(context.Background(), window())
			errs <- err
		}()
	}
	<-entered
	<-entered // both slots are in use
	if _, err := l.Query(context.Background(), window()); !errors.Is(err, ErrBusy) {
		t.Errorf("third concurrent search: err = %v, want ErrBusy", err)
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a running search failed: %v", err)
		}
	}
	// A slot is free again afterwards.
	if _, err := l.Query(context.Background(), window()); err != nil {
		t.Errorf("after the others finished: %v", err)
	}
}

func TestLokiBadAnswersAreUnavailable(t *testing.T) {
	for name, body := range map[string]string{
		"not json":       "<html>sign in</html>",
		"status failure": `{"status":"error","data":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }, LokiConfig{})
			if _, err := l.Query(context.Background(), window()); !errors.Is(err, ErrSourceUnavailable) {
				t.Errorf("err = %v, want ErrSourceUnavailable", err)
			}
		})
	}
}

func TestLokiMissingSecretNamesTheReferenceOnly(t *testing.T) {
	os.Unsetenv("TEST_LOKI_MISSING")
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request must be sent without the credential")
	}, LokiConfig{AuthType: "bearer", SecretRef: "TEST_LOKI_MISSING"})
	_, err := l.Query(context.Background(), window())
	if err == nil || !strings.Contains(err.Error(), "TEST_LOKI_MISSING") {
		t.Fatalf("err = %v, want it to name the missing secret", err)
	}
}

func TestNewLokiRejectsUnsafeConfigurations(t *testing.T) {
	for name, cfg := range map[string]LokiConfig{
		"credentials in the address": {Endpoint: "https://user:pw@loki.example"},
		"not http":                   {Endpoint: "ftp://loki.example"},
		"no host":                    {Endpoint: "http://"},
		"bearer without a secret":    {Endpoint: "https://loki.example", AuthType: "bearer"},
		"unknown authentication":     {Endpoint: "https://loki.example", AuthType: "magic"},
	} {
		if _, err := NewLoki(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLokiHealthLabelsValuesAndBuildInfo(t *testing.T) {
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/labels"):
			_, _ = w.Write([]byte(`{"status":"success","data":["app","namespace"]}`))
		case strings.HasSuffix(r.URL.Path, "/label/namespace/values"):
			_, _ = w.Write([]byte(`{"status":"success","data":["bcas-uat","bcas-rc"]}`))
		case strings.HasSuffix(r.URL.Path, "/status/buildinfo"):
			_, _ = w.Write([]byte(`{"version":"3.4.2","revision":"x"}`))
		default:
			w.WriteHeader(404)
		}
	}, LokiConfig{})
	ctx := context.Background()
	if err := l.Health(ctx); err != nil {
		t.Errorf("health: %v", err)
	}
	from := time.Now().Add(-time.Hour)
	if names, err := l.Labels(ctx, from, time.Now()); err != nil || len(names) != 2 {
		t.Errorf("labels = %v %v", names, err)
	}
	if vals, err := l.LabelValues(ctx, "namespace", from, time.Now()); err != nil || len(vals) != 2 {
		t.Errorf("label values = %v %v", vals, err)
	}
	if v, err := l.BuildInfo(ctx); err != nil || v != "3.4.2" {
		t.Errorf("version = %q %v", v, err)
	}
}

func TestLokiHealthFailsWhenTheSourceFails(t *testing.T) {
	l, _ := newTestLoki(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }, LokiConfig{})
	if err := l.Health(context.Background()); err == nil {
		t.Error("health passed against a failing source")
	}
}

func TestLokiPoolSharesOneConnectorPerBinding(t *testing.T) {
	p := NewLokiPool()
	cfg := LokiConfig{Endpoint: "https://grafana.example/api/datasources/proxy/uid/x", AuthType: "bearer", SecretRef: "TOK"}
	a, err := p.Get(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := p.Get(cfg)
	if a != b {
		t.Error("the same binding got two connectors, so the concurrency limit would not be shared")
	}
	other := cfg
	other.Endpoint = "https://grafana.example/api/datasources/proxy/uid/y"
	c, _ := p.Get(other)
	if a == c {
		t.Error("two different bindings share a connector")
	}
	if _, err := p.Get(LokiConfig{Endpoint: "not a url"}); err == nil {
		t.Error("an invalid configuration produced a connector")
	}
}

func TestResolveSecret(t *testing.T) {
	t.Setenv("TEST_SECRET_SET", "  value  ")
	if v, err := ResolveSecret("TEST_SECRET_SET"); err != nil || v != "value" {
		t.Errorf("env secret = %q %v", v, err)
	}
	if _, err := ResolveSecret(""); err == nil {
		t.Error("an empty reference was accepted")
	}
	if _, err := ResolveSecret(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("a missing secret file was accepted")
	}
	empty := filepath.Join(t.TempDir(), "empty")
	_ = os.WriteFile(empty, []byte("\n"), 0o600)
	if _, err := ResolveSecret(empty); err == nil {
		t.Error("an empty secret file was accepted")
	}
}
