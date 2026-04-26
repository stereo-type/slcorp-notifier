package config

import "time"

type Config struct {
	Server     ServerConfig
	Postgres   PostgresConfig
	Redis      RedisConfig
	Kafka      KafkaConfig
	S3         S3Config
	ClickHouse ClickHouseConfig
	Providers  ProvidersConfig
	Defaults   DefaultsConfig
}

type ServerConfig struct {
	Port         int           `mapstructure:"port"`
	GRPCPort     int           `mapstructure:"grpc_port"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	JWTSecret    string        `mapstructure:"jwt_secret"`
	JWTExpiry    time.Duration `mapstructure:"jwt_expiry"`
	AdminKey     string        `mapstructure:"admin_key"`
	OtelEndpoint string        `mapstructure:"otel_endpoint"` // OTLP gRPC endpoint (e.g. localhost:4317), пустой = трейсинг отключён
}

type PostgresConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type KafkaConfig struct {
	Brokers       []string `mapstructure:"brokers"`
	ConsumerGroup string   `mapstructure:"consumer_group"`
}

type S3Config struct {
	Bucket          string `mapstructure:"bucket"`
	Region          string `mapstructure:"region"`
	Endpoint        string `mapstructure:"endpoint"`
	AccessKeyID     string `mapstructure:"access_key_id"`
	SecretAccessKey string `mapstructure:"secret_access_key"`
}

type ProvidersConfig struct {
	Email    EmailProvidersConfig    `mapstructure:"email"`
	SMS      SMSProvidersConfig      `mapstructure:"sms"`
	Push     PushProvidersConfig     `mapstructure:"push"`
	Telegram TelegramProvidersConfig `mapstructure:"telegram"`
}

type TelegramProvidersConfig struct {
	BotToken      string `mapstructure:"bot_token"`
	BotUsername   string `mapstructure:"bot_username"`
	WebhookSecret string `mapstructure:"webhook_secret"`
}

type EmailProvidersConfig struct {
	Primary  string         `mapstructure:"primary"`
	SendGrid SendGridConfig `mapstructure:"sendgrid"`
	SES      SESConfig      `mapstructure:"ses"`
}

type SendGridConfig struct {
	APIKey string `mapstructure:"api_key"`
}

type SESConfig struct {
	Region string `mapstructure:"region"`
}

type SMSProvidersConfig struct {
	Primary string       `mapstructure:"primary"`
	Twilio  TwilioConfig `mapstructure:"twilio"`
	Vonage  VonageConfig `mapstructure:"vonage"`
}

type TwilioConfig struct {
	AccountSID string `mapstructure:"account_sid"`
	AuthToken  string `mapstructure:"auth_token"`
	FromNumber string `mapstructure:"from_number"`
}

type VonageConfig struct {
	APIKey     string `mapstructure:"api_key"`
	APISecret  string `mapstructure:"api_secret"`
	FromNumber string `mapstructure:"from_number"`
}

type PushProvidersConfig struct {
	FCM FCMConfig `mapstructure:"fcm"`
}

type FCMConfig struct {
	CredentialsFile string `mapstructure:"credentials_file"`
}

type ClickHouseConfig struct {
	Addr     string `mapstructure:"addr"` // host:port (native, default 9000)
	Database string `mapstructure:"database"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
}

type DefaultsConfig struct {
	Channels []string `mapstructure:"channels"`
}
