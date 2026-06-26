package profiler

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const maxProfiles = 500

type contextKey string

const profileContextKey contextKey = "profiler_profile"

type Profile struct {
	mu sync.RWMutex

	ID        string
	TraceID   string
	RequestID string
	Recorded  time.Time
	Start     time.Time
	End       time.Time
	Duration  time.Duration
	IsError   bool

	Request     RequestInfo
	Response    ResponseInfo
	Performance PerformanceInfo
	Timeline    []TimelineEvent
	DB          []DBEvent
	Redis       []RedisEvent
	Kafka       []KafkaEvent
	Logs        []LogEvent
	Spans       []Span
	Curl        string
}

type RequestInfo struct {
	Method        string              `json:"method"`
	URL           string              `json:"url"`
	Path          string              `json:"path"`
	Query         string              `json:"query"`
	RemoteAddr    string              `json:"remote_addr"`
	Host          string              `json:"host"`
	Proto         string              `json:"proto"`
	Headers       map[string][]string `json:"headers"`
	ContentLength int64               `json:"content_length"`
	Body          BodyPreview         `json:"body"`
}

type ResponseInfo struct {
	Status        int                 `json:"status"`
	Headers       map[string][]string `json:"headers"`
	ContentLength int                 `json:"content_length"`
	Body          BodyPreview         `json:"body"`
}

type BodyPreview struct {
	ContentType string `json:"content_type"`
	Text        string `json:"text"`
	Size        int64  `json:"size"`
	Captured    int    `json:"captured"`
	Truncated   bool   `json:"truncated"`
	Omitted     bool   `json:"omitted"`
}

type PerformanceInfo struct {
	DBCount           int     `json:"db_count"`
	DBDurationMs      float64 `json:"db_duration_ms"`
	RedisCount        int     `json:"redis_count"`
	RedisDurationMs   float64 `json:"redis_duration_ms"`
	KafkaCount        int     `json:"kafka_count"`
	KafkaDurationMs   float64 `json:"kafka_duration_ms"`
	SpanCount         int     `json:"span_count"`
	GoroutinesBefore  int     `json:"goroutines_before"`
	GoroutinesAfter   int     `json:"goroutines_after"`
	HeapAllocBeforeKB uint64  `json:"heap_alloc_before_kb"`
	HeapAllocAfterKB  uint64  `json:"heap_alloc_after_kb"`
}

type TimelineEvent struct {
	Type       string  `json:"type"`
	Label      string  `json:"label"`
	Detail     string  `json:"detail,omitempty"`
	StartedAt  string  `json:"started_at"`
	OffsetMs   float64 `json:"offset_ms"`
	DurationMs float64 `json:"duration_ms"`
	IsError    bool    `json:"is_error"`
}

type DBEvent struct {
	SQL        string  `json:"sql"`
	Rows       int64   `json:"rows"`
	DurationMs float64 `json:"duration_ms"`
	StartedAt  string  `json:"started_at"`
	Error      string  `json:"error,omitempty"`
}

type RedisEvent struct {
	Command    string   `json:"command"`
	Args       []string `json:"args"`
	DurationMs float64  `json:"duration_ms"`
	StartedAt  string   `json:"started_at"`
	Error      string   `json:"error,omitempty"`
}

type KafkaEvent struct {
	Topic      string      `json:"topic"`
	Key        string      `json:"key,omitempty"`
	Value      BodyPreview `json:"value"`
	Size       int         `json:"size"`
	DurationMs float64     `json:"duration_ms"`
	StartedAt  string      `json:"started_at"`
	Error      string      `json:"error,omitempty"`
}

type LogEvent struct {
	Level     string            `json:"level"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	StartedAt string            `json:"started_at"`
	OffsetMs  float64           `json:"offset_ms"`
}

type Span struct {
	TraceID    string            `json:"trace_id"`
	SpanID     string            `json:"span_id"`
	ParentID   string            `json:"parent_id"`
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	StartedAt  string            `json:"started_at"`
	DurationMs float64           `json:"duration_ms"`
	Attrs      map[string]string `json:"attrs"`
	IsError    bool              `json:"is_error"`
}

type ProfileRow struct {
	ID              string  `json:"id"`
	TraceID         string  `json:"trace_id"`
	Recorded        string  `json:"recorded"`
	Method          string  `json:"method"`
	Path            string  `json:"path"`
	Status          int     `json:"status"`
	DurationMs      float64 `json:"duration_ms"`
	DBCount         int     `json:"db_count"`
	DBDurationMs    float64 `json:"db_duration_ms"`
	RedisCount      int     `json:"redis_count"`
	RedisDurationMs float64 `json:"redis_duration_ms"`
	KafkaCount      int     `json:"kafka_count"`
	KafkaDurationMs float64 `json:"kafka_duration_ms"`
	IsError         bool    `json:"is_error"`
}

type ProfileDetail struct {
	ID          string          `json:"id"`
	TraceID     string          `json:"trace_id"`
	RequestID   string          `json:"request_id"`
	Recorded    string          `json:"recorded"`
	DurationMs  float64         `json:"duration_ms"`
	IsError     bool            `json:"is_error"`
	Request     RequestInfo     `json:"request"`
	Response    ResponseInfo    `json:"response"`
	Performance PerformanceInfo `json:"performance"`
	Timeline    []TimelineEvent `json:"timeline"`
	DB          []DBEvent       `json:"db"`
	Redis       []RedisEvent    `json:"redis"`
	Kafka       []KafkaEvent    `json:"kafka"`
	Logs        []LogEvent      `json:"logs"`
	Spans       []Span          `json:"spans"`
	Curl        string          `json:"curl"`
}

type Store struct {
	mu       sync.RWMutex
	profiles []*Profile
	byID     map[string]*Profile
	byTrace  map[string]*Profile
}

func NewStore() *Store {
	return &Store{byID: make(map[string]*Profile), byTrace: make(map[string]*Profile)}
}

func NewProfileID() string { return uuid.NewString() }

func WithProfile(ctx context.Context, p *Profile) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, profileContextKey, p)
}

func FromContext(ctx context.Context) *Profile {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(profileContextKey).(*Profile)
	return p
}

func (s *Store) Start(p *Profile) {
	if p == nil {
		return
	}
	if p.ID == "" {
		p.ID = NewProfileID()
	}
	if p.Recorded.IsZero() {
		p.Recorded = time.Now()
	}
	if p.Start.IsZero() {
		p.Start = p.Recorded
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[p.ID] = p
	if p.TraceID != "" {
		s.byTrace[p.TraceID] = p
	}
	s.profiles = append(s.profiles, p)
	if len(s.profiles) > maxProfiles {
		old := s.profiles[0]
		delete(s.byID, old.ID)
		if old.TraceID != "" {
			delete(s.byTrace, old.TraceID)
		}
		s.profiles = s.profiles[1:]
	}
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles = nil
	s.byID = make(map[string]*Profile)
	s.byTrace = make(map[string]*Profile)
}

func (s *Store) RecentRows() []ProfileRow {
	s.mu.RLock()
	profiles := append([]*Profile(nil), s.profiles...)
	s.mu.RUnlock()

	rows := make([]ProfileRow, 0, len(profiles))
	for i := len(profiles) - 1; i >= 0; i-- {
		rows = append(rows, profiles[i].Row())
	}
	return rows
}

func (s *Store) Get(id string) *Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byID[id]
}

func (s *Store) add(traceID string, span *Span) {
	if traceID == "" || span == nil {
		return
	}
	if path := span.Attrs["url.path"]; path != "" {
		if shouldSkipPath(path) {
			return
		}
	}

	s.mu.RLock()
	p := s.byTrace[traceID]
	s.mu.RUnlock()
	if p == nil {
		return
	}

	p.mu.Lock()
	p.Spans = append(p.Spans, *span)
	p.Performance.SpanCount = len(p.Spans)
	p.mu.Unlock()
}

func (p *Profile) AddTimeline(event TimelineEvent) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.addTimelineLocked(event)
}

func (p *Profile) addTimelineLocked(event TimelineEvent) {
	if event.StartedAt == "" {
		event.StartedAt = time.Now().Format(time.RFC3339Nano)
	}
	p.Timeline = append(p.Timeline, event)
}

func (p *Profile) Row() ProfileRow {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return ProfileRow{
		ID:              p.ID,
		TraceID:         p.TraceID,
		Recorded:        p.Recorded.Format("15:04:05.000"),
		Method:          p.Request.Method,
		Path:            p.Request.Path,
		Status:          p.Response.Status,
		DurationMs:      millis(p.Duration),
		DBCount:         p.Performance.DBCount,
		DBDurationMs:    p.Performance.DBDurationMs,
		RedisCount:      p.Performance.RedisCount,
		RedisDurationMs: p.Performance.RedisDurationMs,
		KafkaCount:      p.Performance.KafkaCount,
		KafkaDurationMs: p.Performance.KafkaDurationMs,
		IsError:         p.IsError,
	}
}

func (p *Profile) Detail() ProfileDetail {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return ProfileDetail{
		ID:          p.ID,
		TraceID:     p.TraceID,
		RequestID:   p.RequestID,
		Recorded:    p.Recorded.Format(time.RFC3339Nano),
		DurationMs:  millis(p.Duration),
		IsError:     p.IsError,
		Request:     p.Request,
		Response:    p.Response,
		Performance: p.Performance,
		Timeline:    append([]TimelineEvent(nil), p.Timeline...),
		DB:          append([]DBEvent(nil), p.DB...),
		Redis:       append([]RedisEvent(nil), p.Redis...),
		Kafka:       append([]KafkaEvent(nil), p.Kafka...),
		Logs:        append([]LogEvent(nil), p.Logs...),
		Spans:       append([]Span(nil), p.Spans...),
		Curl:        p.Curl,
	}
}

func RecordDB(ctx context.Context, event DBEvent) {
	p := FromContext(ctx)
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.DB = append(p.DB, event)
	p.Performance.DBCount++
	p.Performance.DBDurationMs += event.DurationMs
	p.addTimelineLocked(TimelineEvent{
		Type:       "db",
		Label:      "SQL query",
		Detail:     event.SQL,
		StartedAt:  event.StartedAt,
		OffsetMs:   eventOffsetMs(p, event.StartedAt),
		DurationMs: event.DurationMs,
		IsError:    event.Error != "",
	})
}

func RecordRedis(ctx context.Context, event RedisEvent) {
	p := FromContext(ctx)
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Redis = append(p.Redis, event)
	p.Performance.RedisCount++
	p.Performance.RedisDurationMs += event.DurationMs
	p.addTimelineLocked(TimelineEvent{
		Type:       "redis",
		Label:      event.Command,
		Detail:     strings.Join(event.Args, " "),
		StartedAt:  event.StartedAt,
		OffsetMs:   eventOffsetMs(p, event.StartedAt),
		DurationMs: event.DurationMs,
		IsError:    event.Error != "",
	})
}

func RecordLog(ctx context.Context, event LogEvent) {
	p := FromContext(ctx)
	if p == nil {
		return
	}
	if event.StartedAt == "" {
		event.StartedAt = time.Now().Format(time.RFC3339Nano)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	event.OffsetMs = eventOffsetMs(p, event.StartedAt)
	p.Logs = append(p.Logs, event)
	p.addTimelineLocked(TimelineEvent{
		Type:      "log",
		Label:     event.Level + " " + event.Message,
		StartedAt: event.StartedAt,
		OffsetMs:  event.OffsetMs,
	})
}

func RecordKafka(ctx context.Context, event KafkaEvent) {
	p := FromContext(ctx)
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Kafka = append(p.Kafka, event)
	p.Performance.KafkaCount++
	p.Performance.KafkaDurationMs += event.DurationMs
	p.addTimelineLocked(TimelineEvent{
		Type:       "kafka",
		Label:      "Kafka publish " + event.Topic,
		Detail:     event.Key,
		StartedAt:  event.StartedAt,
		OffsetMs:   eventOffsetMs(p, event.StartedAt),
		DurationMs: event.DurationMs,
		IsError:    event.Error != "",
	})
}

func eventOffsetMs(p *Profile, startedAt string) float64 {
	started, err := time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		return 0
	}
	return millis(started.Sub(p.Start))
}

func shouldSkipPath(path string) bool {
	return strings.HasPrefix(path, "/debug/profiler") ||
		strings.HasPrefix(path, "/debug/pprof") ||
		strings.HasPrefix(path, "/metrics")
}

func millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Exporter реализует sdktrace.SpanExporter — сохраняет OpenTelemetry spans в профиль запроса.
type Exporter struct{ store *Store }

func NewExporter(store *Store) *Exporter { return &Exporter{store: store} }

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
			TraceID:    ro.SpanContext().TraceID().String(),
			SpanID:     ro.SpanContext().SpanID().String(),
			ParentID:   parentID,
			Name:       ro.Name(),
			Kind:       ro.SpanKind().String(),
			StartedAt:  ro.StartTime().Format(time.RFC3339Nano),
			DurationMs: millis(ro.EndTime().Sub(ro.StartTime())),
			Attrs:      attrs,
			IsError:    ro.Status().Code == codes.Error,
		})
	}
	return nil
}

func (e *Exporter) Shutdown(_ context.Context) error { return nil }
