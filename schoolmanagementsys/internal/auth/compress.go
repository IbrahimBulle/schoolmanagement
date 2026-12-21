package auth

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var gzipWriters = sync.Pool{
	New: func() any {
		writer, _ := gzip.NewWriterLevel(io.Discard, 5)
		return writer
	},
}

// Gzip compresses text, JSON and HTML responses when the client accepts gzip.
// Binary downloads such as PDF backups are sent unchanged.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
	compress    bool
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func compressibleType(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case strings.HasPrefix(contentType, "text/"):
		return true
	case contentType == "application/json",
		contentType == "application/javascript",
		contentType == "application/xml",
		contentType == "application/xhtml+xml",
		contentType == "image/svg+xml":
		return true
	}
	return false
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	if status < 200 || status == http.StatusNoContent || status == http.StatusNotModified {
		g.ResponseWriter.WriteHeader(status)
		return
	}
	header := g.Header()
	if header.Get("Content-Encoding") != "" || !compressibleType(header.Get("Content-Type")) {
		g.ResponseWriter.WriteHeader(status)
		return
	}
	if length := header.Get("Content-Length"); length != "" && length != "0" {
		// Very small payloads do not benefit from compression.
		if len(length) <= 4 && length < "1024" {
			g.ResponseWriter.WriteHeader(status)
			return
		}
	}
	header.Del("Content-Length")
	header.Set("Content-Encoding", "gzip")
	header.Add("Vary", "Accept-Encoding")
	g.compress = true
	g.writer = gzipWriters.Get().(*gzip.Writer)
	g.writer.Reset(g.ResponseWriter)
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(p))
		}
		g.WriteHeader(http.StatusOK)
	}
	if !g.compress {
		return g.ResponseWriter.Write(p)
	}
	return g.writer.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if g.compress && g.writer != nil {
		_ = g.writer.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipResponseWriter) close() {
	if g.writer != nil {
		_ = g.writer.Close()
		g.writer.Reset(io.Discard)
		gzipWriters.Put(g.writer)
		g.writer = nil
	}
}
