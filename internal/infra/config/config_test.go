package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"notification-service/internal/infra/config"
)

func TestLoadDefaults(t *testing.T) {
	// Без файла конфига — порты могут прийти из env, проверяем только что они валидны
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Port <= 0 {
		t.Errorf("Server.Port = %d, want > 0", cfg.Server.Port)
	}
	if cfg.Server.GRPCPort <= 0 {
		t.Errorf("Server.GRPCPort = %d, want > 0", cfg.Server.GRPCPort)
	}
	if cfg.Kafka.ConsumerGroup != "notification-workers" {
		t.Errorf("Kafka.ConsumerGroup = %q, want %q", cfg.Kafka.ConsumerGroup, "notification-workers")
	}
}

func TestLoadFromFile(t *testing.T) {
	// Сбрасываем env-переменные, которые имеют приоритет над файлом конфига,
	// чтобы тест проверял именно чтение из файла
	clearEnv(t, "APP_SERVER_PORT", "APP_SERVER_GRPC_PORT", "APP_KAFKA_BROKERS")

	// Создаём временный конфиг-файл
	dir := t.TempDir()
	cfgContent := `
server:
  port: 9999
  api_key: "test-key"
kafka:
  brokers:
    - "kafka:9092"
`
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0600); err != nil {
		t.Fatal(err)
	}

	// Меняем рабочую директорию для теста
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	// Создаём подпапку config/ с файлом
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(cfgPath, filepath.Join(dir, "config", "config.yaml")); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Port != 9999 {
		t.Errorf("Server.Port = %d, want 9999", cfg.Server.Port)
	}
	if cfg.Server.APIKey != "test-key" {
		t.Errorf("Server.APIKey = %q, want %q", cfg.Server.APIKey, "test-key")
	}
	if len(cfg.Kafka.Brokers) == 0 || cfg.Kafka.Brokers[0] != "kafka:9092" {
		t.Errorf("Kafka.Brokers = %v, want [kafka:9092]", cfg.Kafka.Brokers)
	}
}

// clearEnv временно сбрасывает env-переменные на время теста и восстанавливает после.
func clearEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		orig, exists := os.LookupEnv(k)
		os.Unsetenv(k)
		if exists {
			t.Cleanup(func() { os.Setenv(k, orig) })
		} else {
			t.Cleanup(func() { os.Unsetenv(k) })
		}
	}
}
