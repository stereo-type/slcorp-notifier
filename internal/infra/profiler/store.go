package profiler

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const maxTraces = 500

// Span — один спан из трейса.
type Span struct {
	TraceID  string
	SpanID   string
	ParentID string
	Name     string
	Kind     string
	Start    time.Time
	Duration time.Duration
	Attrs    map[string]string
	IsError  bool
}

func (s *Span) Attr(key string) string { return s.Attrs[key] }

// Trace — дерево спанов одного запроса.
type Trace struct {
	TraceID  string
	Recorded time.Time
	Spans    []*Span
}

func (t *Trace) Root() *Span {
	for _, s := range t.Spans {
		if s.ParentID == "" {
			return s
		}
	}
	if len(t.Spans) > 0 {
		return t.Spans[0]
	}
	return nil
}

func (t *Trace) DBCount() (n int) {
	for _, s := range t.Spans {
		if s.Attrs["db.system"] == "postgresql" {
			n++
		}
	}
	return
}

func (t *Trace) RedisCount() (n int) {
	for _, s := range t.Spans {
		if s.Attrs["db.system"] == "redis" {
			n++
		}
	}
	return
}

func (t *Trace) SortedSpans() []*Span {
	out := make([]*Span, len(t.Spans))
	copy(out, t.Spans)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Start.Before(out[j].Start)
	})
	return out
}

// Store — кольцевой буфер трейсов.
type Store struct {
	mu     sync.RWMutex
	traces []*Trace
	byID   map[string]*Trace
}

func NewStore() *Store {
	return &Store{byID: make(map[string]*Trace)}
}

func (s *Store) add(traceID string, span *Span) {
	// Игнорируем сами запросы к профайлеру
	if path := span.Attrs["url.path"]; path != "" {
		if strings.HasPrefix(path, "/debug/profiler") || strings.HasPrefix(path, "/debug/pprof") {
			return
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if tr, ok := s.byID[traceID]; ok {
		tr.Spans = append(tr.Spans, span)
		return
	}

	tr := &Trace{TraceID: traceID, Recorded: time.Now(), Spans: []*Span{span}}
	s.byID[traceID] = tr
	s.traces = append(s.traces, tr)

	if len(s.traces) > maxTraces {
		delete(s.byID, s.traces[0].TraceID)
		s.traces = s.traces[1:]
	}
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.traces = nil
	s.byID = make(map[string]*Trace)
}

func (s *Store) Recent() []*Trace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*Trace, len(s.traces))
	copy(result, s.traces)
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func (s *Store) Get(id string) *Trace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byID[id]
}

// Exporter реализует sdktrace.SpanExporter — сохраняет спаны в Store.
type Exporter struct{ store *Store }

func NewExporter(store *Store) *Exporter { return &Exporter{store} }

func (e *Exporter) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	for _, ro := range spans {
		attrs := make(map[string]string, len(ro.Attributes()))
		for _, kv := range ro.Attributes() {
			attrs[string(kv.Key)] = kv.Value.Emit()
		}
		parentID := ""
		if ro.Parent().IsValid() {
			parentID = ro.Parent().SpanID().String()
		}
		e.store.add(ro.SpanContext().TraceID().String(), &Span{
			TraceID:  ro.SpanContext().TraceID().String(),
			SpanID:   ro.SpanContext().SpanID().String(),
			ParentID: parentID,
			Name:     ro.Name(),
			Kind:     ro.SpanKind().String(),
			Start:    ro.StartTime(),
			Duration: ro.EndTime().Sub(ro.StartTime()),
			Attrs:    attrs,
			IsError:  ro.Status().Code == codes.Error,
		})
	}
	return nil
}

func (e *Exporter) Shutdown(_ context.Context) error { return nil }
