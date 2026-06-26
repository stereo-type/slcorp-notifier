package profiler

import (
	"context"
	"time"

	"gorm.io/gorm/logger"
)

type GORMLogger struct {
	delegate logger.Interface
}

func NewGORMLogger(delegate logger.Interface) *GORMLogger {
	return &GORMLogger{delegate: delegate}
}

func (l *GORMLogger) LogMode(level logger.LogLevel) logger.Interface {
	if l.delegate == nil {
		return l
	}
	return &GORMLogger{delegate: l.delegate.LogMode(level)}
}

func (l *GORMLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	if l.delegate != nil {
		l.delegate.Info(ctx, msg, data...)
	}
}

func (l *GORMLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	if l.delegate != nil {
		l.delegate.Warn(ctx, msg, data...)
	}
}

func (l *GORMLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	if l.delegate != nil {
		l.delegate.Error(ctx, msg, data...)
	}
}

func (l *GORMLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, rows := fc()
	started := begin.Format(time.RFC3339Nano)
	duration := time.Since(begin)
	event := DBEvent{SQL: sql, Rows: rows, DurationMs: millis(duration), StartedAt: started}
	if err != nil {
		event.Error = err.Error()
	}
	RecordDB(ctx, event)
	if l.delegate != nil {
		l.delegate.Trace(ctx, begin, func() (string, int64) { return sql, rows }, err)
	}
}
