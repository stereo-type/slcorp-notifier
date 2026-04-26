package config

import (
	"fmt"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Load читает конфиг из .env (если есть), затем config/config.yaml, затем env-переменных.
// Приоритет (от высшего к низшему): env → config.yaml → .env → дефолты.
// Префикс для env-переменных: APP_ (например APP_SERVER_PORT=9080).
func Load() (*Config, error) {
	// Загружаем .env если есть — не перезаписывает уже заданные env-переменные
	_ = godotenv.Load()

	v := viper.New()

	// Значения по умолчанию
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.grpc_port", 9090)
	v.SetDefault("server.read_timeout", "30s")
	v.SetDefault("server.write_timeout", "30s")
	v.SetDefault("server.jwt_secret", "change-me-in-production")
	v.SetDefault("server.jwt_expiry", "1h")
	v.SetDefault("server.admin_key", "")
	v.SetDefault("server.otel_endpoint", "")
	v.SetDefault("postgres.dsn", "")
	v.SetDefault("postgres.max_open_conns", 25)
	v.SetDefault("postgres.max_idle_conns", 5)
	v.SetDefault("postgres.conn_max_lifetime", "5m")
	v.SetDefault("redis.addr", "localhost:6379")
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("kafka.brokers", []string{})
	v.SetDefault("kafka.consumer_group", "notification-workers")
	v.SetDefault("defaults.channels", []string{"email"})

	// Файл конфига
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath("config/")
	v.AddConfigPath(".")

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("read config: %w", err)
		}
		// Файл не найден — используем дефолты + env
	}

	// Env-переменные
	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	return &cfg, nil
}
