package database

import (
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"remarka/internal/infra/profiler"
)

// NewGORM opens the primary PostgreSQL connection used by domain repositories.
func NewGORM(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:         profiler.NewGORMLogger(logger.Default.LogMode(logger.Warn)),
		TranslateError: true,
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	})
	if err != nil {
		return nil, fmt.Errorf("gorm open postgres: %w", err)
	}
	return db, nil
}
