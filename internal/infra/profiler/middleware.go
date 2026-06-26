package profiler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"
)

const maxBodyCapture = 64 * 1024

func NewBodyPreview(contentType string, data []byte, limit int) BodyPreview {
	size := len(data)
	truncated := false
	if limit > 0 && len(data) > limit {
		data = data[:limit]
		truncated = true
	}
	text, omitted := sanitizeBody(contentType, data)
	return BodyPreview{
		ContentType: contentType,
		Text:        text,
		Size:        int64(size),
		Captured:    len(data),
		Truncated:   truncated,
		Omitted:     omitted,
	}
}

func Middleware(store *Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil || shouldSkipPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			start := time.Now()
			traceID := ""
			if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
				traceID = sc.TraceID().String()
			}
			if traceID == "" {
				traceID = NewProfileID()
			}

			reqBody := newCaptureReadCloser(r.Body, maxBodyCapture)
			r.Body = reqBody
			rw := newCaptureResponseWriter(w, maxBodyCapture)

			var memStart runtime.MemStats
			runtime.ReadMemStats(&memStart)
			profile := &Profile{
				ID:       traceID,
				TraceID:  traceID,
				Recorded: start,
				Start:    start,
				Request: RequestInfo{
					Method:        r.Method,
					URL:           requestURL(r),
					Path:          r.URL.Path,
					Query:         r.URL.RawQuery,
					RemoteAddr:    r.RemoteAddr,
					Host:          r.Host,
					Proto:         r.Proto,
					Headers:       sanitizeHeaders(r.Header),
					ContentLength: r.ContentLength,
				},
				Performance: PerformanceInfo{
					GoroutinesBefore:  runtime.NumGoroutine(),
					HeapAllocBeforeKB: memStart.HeapAlloc / 1024,
				},
			}
			profile.AddTimeline(TimelineEvent{Type: "request", Label: "Request received", StartedAt: start.Format(time.RFC3339Nano)})
			store.Start(profile)

			next.ServeHTTP(rw, r.WithContext(WithProfile(r.Context(), profile)))

			end := time.Now()
			var memEnd runtime.MemStats
			runtime.ReadMemStats(&memEnd)
			requestBody := reqBody.preview(r.Header.Get("Content-Type"), r.ContentLength)
			responseBody := rw.preview(rw.Header().Get("Content-Type"))

			profile.mu.Lock()
			profile.End = end
			profile.Duration = end.Sub(start)
			profile.RequestID = rw.Header().Get("X-Request-ID")
			if profile.RequestID == "" {
				profile.RequestID = r.Header.Get("X-Request-ID")
			}
			profile.Request.Body = requestBody
			profile.Response = ResponseInfo{
				Status:        rw.statusCode(),
				Headers:       sanitizeHeaders(rw.Header()),
				ContentLength: rw.bytesWritten,
				Body:          responseBody,
			}
			profile.Performance.GoroutinesAfter = runtime.NumGoroutine()
			profile.Performance.HeapAllocAfterKB = memEnd.HeapAlloc / 1024
			profile.IsError = profile.Response.Status >= 500
			profile.Curl = buildCurl(profile.Request, requestBody)
			profile.addTimelineLocked(TimelineEvent{
				Type:       "response",
				Label:      "Response sent",
				StartedAt:  end.Format(time.RFC3339Nano),
				OffsetMs:   millis(end.Sub(start)),
				DurationMs: 0,
				IsError:    profile.IsError,
			})
			profile.mu.Unlock()
		})
	}
}

type captureReadCloser struct {
	body      io.ReadCloser
	buf       bytes.Buffer
	limit     int
	size      int64
	truncated bool
}

func newCaptureReadCloser(body io.ReadCloser, limit int) *captureReadCloser {
	if body == nil {
		body = io.NopCloser(strings.NewReader(""))
	}
	return &captureReadCloser{body: body, limit: limit}
}

func (c *captureReadCloser) Read(p []byte) (int, error) {
	n, err := c.body.Read(p)
	if n > 0 {
		c.size += int64(n)
		remaining := c.limit - c.buf.Len()
		if remaining > 0 {
			if n <= remaining {
				_, _ = c.buf.Write(p[:n])
			} else {
				_, _ = c.buf.Write(p[:remaining])
				c.truncated = true
			}
		} else {
			c.truncated = true
		}
	}
	return n, err
}

func (c *captureReadCloser) Close() error { return c.body.Close() }

func (c *captureReadCloser) preview(contentType string, contentLength int64) BodyPreview {
	size := c.size
	if size == 0 && contentLength > 0 {
		size = contentLength
	}
	text, omitted := sanitizeBody(contentType, c.buf.Bytes())
	return BodyPreview{ContentType: contentType, Text: text, Size: size, Captured: c.buf.Len(), Truncated: c.truncated, Omitted: omitted}
}

type captureResponseWriter struct {
	http.ResponseWriter
	status       int
	buf          bytes.Buffer
	limit        int
	bytesWritten int
	truncated    bool
}

func newCaptureResponseWriter(w http.ResponseWriter, limit int) *captureResponseWriter {
	return &captureResponseWriter{ResponseWriter: w, status: http.StatusOK, limit: limit}
}

func (w *captureResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *captureResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	remaining := w.limit - w.buf.Len()
	if remaining > 0 {
		if len(p) <= remaining {
			_, _ = w.buf.Write(p)
		} else {
			_, _ = w.buf.Write(p[:remaining])
			w.truncated = true
		}
	} else {
		w.truncated = true
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytesWritten += n
	return n, err
}

func (w *captureResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *captureResponseWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func (w *captureResponseWriter) preview(contentType string) BodyPreview {
	text, omitted := sanitizeBody(contentType, w.buf.Bytes())
	return BodyPreview{ContentType: contentType, Text: text, Size: int64(w.bytesWritten), Captured: w.buf.Len(), Truncated: w.truncated, Omitted: omitted}
}

func requestURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		scheme = forwarded
	}
	u := *r.URL
	u.Scheme = scheme
	u.Host = r.Host
	return u.String()
}

func sanitizeHeaders(headers http.Header) map[string][]string {
	out := make(map[string][]string, len(headers))
	for key, values := range headers {
		copied := append([]string(nil), values...)
		if isSensitiveKey(key) {
			for i := range copied {
				copied[i] = "[redacted]"
			}
		}
		out[key] = copied
	}
	return out
}

func sanitizeBody(contentType string, body []byte) (string, bool) {
	if len(body) == 0 {
		return "", false
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		media = contentType
	}
	media = strings.ToLower(media)
	if strings.HasPrefix(media, "multipart/") || strings.HasPrefix(media, "application/octet-stream") {
		return "[body omitted: " + media + "]", true
	}
	if strings.Contains(media, "json") {
		var v any
		if json.Unmarshal(body, &v) == nil {
			maskJSON(v)
			if data, err := json.MarshalIndent(v, "", "  "); err == nil {
				return string(data), false
			}
		}
	}
	if media == "application/x-www-form-urlencoded" {
		vals, err := url.ParseQuery(string(body))
		if err == nil {
			for key := range vals {
				if isSensitiveKey(key) {
					vals[key] = []string{"[redacted]"}
				}
			}
			return vals.Encode(), false
		}
	}
	if !isMostlyText(body) {
		return "[body omitted: binary data]", true
	}
	return string(body), false
}

func maskJSON(v any) {
	switch node := v.(type) {
	case map[string]any:
		for key, val := range node {
			if isSensitiveKey(key) {
				node[key] = "[redacted]"
				continue
			}
			maskJSON(val)
		}
	case []any:
		for _, item := range node {
			maskJSON(item)
		}
	}
}

func isMostlyText(data []byte) bool {
	for _, b := range data {
		if b == 0 || (b < 0x09) || (b > 0x0d && b < 0x20) {
			return false
		}
	}
	return true
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "authorization") ||
		strings.Contains(k, "cookie") ||
		strings.Contains(k, "password") ||
		strings.Contains(k, "token") ||
		strings.Contains(k, "secret") ||
		strings.Contains(k, "api-key") ||
		strings.Contains(k, "apikey")
}

func buildCurl(req RequestInfo, body BodyPreview) string {
	parts := []string{"curl", "-X", shellQuote(req.Method)}
	keys := make([]string, 0, len(req.Headers))
	for key := range req.Headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, value := range req.Headers[key] {
			parts = append(parts, "-H", shellQuote(fmt.Sprintf("%s: %s", key, value)))
		}
	}
	if body.Text != "" && !body.Omitted {
		parts = append(parts, "--data-raw", shellQuote(body.Text))
	}
	parts = append(parts, shellQuote(req.URL))
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
