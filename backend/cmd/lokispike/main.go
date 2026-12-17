// Command lokispike is the read-only C.1 spike helper.
//
// It checks a Loki reached through the Grafana data source proxy:
// build info (V-02), label names (V-04), values of one label (V-03/V-04)
// and, optionally, how many lines contain a CIF in a time window.
//
// It never prints the token, the log lines or the full address. The token
// is read from the environment variable named by -token-env.
//
//	$env:BCAS_UAT_GRAFANA_TOKEN = '<token>'
//	go run ./cmd/lokispike -base https://grafana-bcas-dev.soluix.ai/api/datasources/proxy/uid/cf0lz11739b7ke -token-env BCAS_UAT_GRAFANA_TOKEN
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type client struct {
	base  string
	token string
	hc    *http.Client
}

func (c *client) get(ctx context.Context, path string, q url.Values) (int, []byte, error) {
	u := strings.TrimRight(c.base, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("bad request")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("network error (host unreachable or timeout)")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, b, nil
}

func main() {
	base := flag.String("base", "", "Grafana proxy base, up to and including the data source uid")
	tokenEnv := flag.String("token-env", "BCAS_UAT_GRAFANA_TOKEN", "env var holding the service-account token")
	label := flag.String("label", "", "label name whose values to list (V-03)")
	selector := flag.String("selector", "", `stream selector for the count, e.g. {app="ces-middleware"}`)
	cif := flag.String("cif", "", "CIF to count in the window (count only, lines are never printed)")
	from := flag.String("from", "", "window start, RFC3339 (UTC)")
	to := flag.String("to", "", "window end, RFC3339 (UTC)")
	flag.Parse()

	if *base == "" {
		fmt.Println("missing -base")
		os.Exit(2)
	}
	tok := os.Getenv(*tokenEnv)
	if tok == "" {
		fmt.Printf("env var %s is empty\n", *tokenEnv)
		os.Exit(2)
	}
	c := &client{base: *base, token: tok, hc: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	ctx := context.Background()

	step := func(name string, code int, err error) bool {
		if err != nil {
			fmt.Printf("%-14s FAIL %v\n", name, err)
			return false
		}
		fmt.Printf("%-14s HTTP %d\n", name, code)
		return code == 200
	}

	// V-02 build info
	code, body, err := c.get(ctx, "/loki/api/v1/status/buildinfo", nil)
	if step("buildinfo", code, err) {
		var v struct {
			Version string `json:"version"`
		}
		_ = json.Unmarshal(body, &v)
		fmt.Printf("  version: %s\n", v.Version)
	}

	// V-04 label names
	code, body, err = c.get(ctx, "/loki/api/v1/labels", nil)
	if step("labels", code, err) {
		var v struct {
			Data []string `json:"data"`
		}
		_ = json.Unmarshal(body, &v)
		fmt.Printf("  labels (%d): %s\n", len(v.Data), strings.Join(v.Data, ", "))
	}

	// V-03 label values
	if *label != "" {
		code, body, err = c.get(ctx, "/loki/api/v1/label/"+url.PathEscape(*label)+"/values", nil)
		if step("label values", code, err) {
			var v struct {
				Data []string `json:"data"`
			}
			_ = json.Unmarshal(body, &v)
			fmt.Printf("  %s (%d): %s\n", *label, len(v.Data), strings.Join(v.Data, ", "))
		}
	}

	// count only
	if *selector != "" && *cif != "" && *from != "" && *to != "" {
		f, e1 := time.Parse(time.RFC3339, *from)
		t, e2 := time.Parse(time.RFC3339, *to)
		if e1 != nil || e2 != nil {
			fmt.Println("bad -from/-to (use RFC3339)")
			os.Exit(2)
		}
		q := url.Values{}
		q.Set("query", fmt.Sprintf(`%s |= %q`, *selector, *cif))
		q.Set("start", fmt.Sprint(f.UnixNano()))
		q.Set("end", fmt.Sprint(t.UnixNano()))
		q.Set("limit", "500")
		q.Set("direction", "backward")
		code, body, err = c.get(ctx, "/loki/api/v1/query_range", q)
		if step("count", code, err) {
			var v struct {
				Data struct {
					Result []struct {
						Values [][]string `json:"values"`
					} `json:"result"`
				} `json:"data"`
			}
			_ = json.Unmarshal(body, &v)
			n := 0
			for _, r := range v.Data.Result {
				n += len(r.Values)
			}
			fmt.Printf("  streams: %d, lines: %d (limit 500)\n", len(v.Data.Result), n)
		}
	}
}
