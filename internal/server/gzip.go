package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return gw
	},
}

func acceptsGzip(header string) bool {
	if header == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		seg := strings.TrimSpace(part)
		if seg == "" {
			continue
		}
		name, params, hasParams := strings.Cut(seg, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if hasParams {
			for _, p := range strings.Split(params, ";") {
				kv := strings.TrimSpace(p)
				if strings.HasPrefix(strings.ToLower(kv), "q=") {
					qVal := strings.TrimSpace(kv[2:])
					if qVal == "0" || qVal == "0.0" || qVal == "0.00" || qVal == "0.000" {
						return false
					}
				}
			}
		}
		return true
	}
	return false
}

func isGzipEligibleRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.Header.Get("Range") != "" || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		return false
	}
	p := r.URL.Path
	if p == "/api/events" || p == "/mcp" ||
		strings.HasPrefix(p, "/canvas/") ||
		strings.HasPrefix(p, "/design-canvas/") ||
		strings.HasPrefix(p, "/api/share/") ||
		strings.HasPrefix(p, "/api/e2e/") {
		return false
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".woff2", ".woff", ".ttf", ".otf", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico",
		".mp4", ".webm", ".zip", ".pptx", ".pdf", ".gz":
		return false
	}
	return true
}

type gzipResponseWriter struct {
	http.ResponseWriter
	decided bool
	useGzip bool
	gz      *gzip.Writer
}

func (g *gzipResponseWriter) decide(statusCode int) {
	if g.decided {
		return
	}
	g.decided = true
	if (statusCode >= 100 && statusCode < 200) ||
		statusCode == http.StatusNoContent ||
		statusCode == http.StatusNotModified ||
		g.Header().Get("Content-Encoding") != "" {
		g.useGzip = false
		g.ResponseWriter.WriteHeader(statusCode)
		return
	}
	g.useGzip = true
	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	g.Header().Add("Vary", "Accept-Encoding")
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(g.ResponseWriter)
	g.gz = gw
	g.ResponseWriter.WriteHeader(statusCode)
}

func (g *gzipResponseWriter) WriteHeader(statusCode int) {
	g.decide(statusCode)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.decided {
		g.decide(http.StatusOK)
	}
	if g.useGzip && g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.useGzip && g.gz != nil {
		_ = g.gz.Flush()
	}
	if fl, ok := g.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) close() {
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard)
		gzipWriterPool.Put(g.gz)
		g.gz = nil
	}
}

func serveWithGzip(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if !isGzipEligibleRequest(r) {
		next.ServeHTTP(w, r)
		return
	}
	grw := &gzipResponseWriter{ResponseWriter: w}
	defer grw.close()
	next.ServeHTTP(grw, r)
}
