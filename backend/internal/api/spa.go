package api

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"
)

// ServeSPA serves the built frontend from dir. Unknown paths that are not API or operational
// endpoints return index.html so client-side routes work on reload. Does nothing if dir is empty or missing.
func (s *Server) ServeSPA(dir string) {
	if dir == "" {
		return
	}
	if st, err := os.Stat(filepath.Join(dir, "index.html")); err != nil || st.IsDir() {
		s.log.Warn("static directory has no index.html; SPA not served", "dir", dir)
		return
	}
	root := filepath.Clean(dir)
	s.Echo.GET("/*", func(c echo.Context) error {
		p := c.Param("*")
		if strings.HasPrefix(p, "api/") || p == "api" {
			return echo.ErrNotFound
		}
		full := filepath.Join(root, filepath.Clean("/"+p))
		if st, err := os.Stat(full); err == nil && !st.IsDir() {
			return c.File(full)
		}
		return c.File(filepath.Join(root, "index.html"))
	})
}
