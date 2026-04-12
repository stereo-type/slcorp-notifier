package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Load читает конфиг из файла config/config.yaml (если есть) и env-переменных.
// Env-переменные перекрывают файл. Префикс: APP_ (например APP_SERVER_PORT=8080).
func Load() (*Config, error) {
	v := viper.New()

	// Значения по умолчанию
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.grpc_port", 9090)
	v.SetDefault("server.read_timeout", "30s")
	v.SetDefault("server.write_timeout", "30s")
	v.SetDefault("postgres.max_open_conns", 25)
	v.SetDefault("postgres.max_idle_conns", 5)
	v.SetDefault("postgres.conn_max_lifetime", "5m")
	v.SetDefault("redis.db", 0)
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
