package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config содержит все настройки сервиса оплаты, считываемые при запуске.
type Config struct {
	HTTPAddr    string
	ServiceName string
	ServicePort int
	ConsulAddr  string
	// RabbitMQURL – строка подключения к брокеру по AMQP.
	RabbitMQURL string
	// GRPCAddr – адрес, на котором слушает gRPC-сервер.
	GRPCAddr string
	// MaxAmount (в копейках): имитация шлюза отклоняет платежи больше этой
	// суммы.
	MaxAmount int64
	// FailureRate (0..1): доля платежей, которые имитация шлюза отклоняет
	// случайно.
	FailureRate float64
	DB          DBConfig
}

// DBConfig содержит параметры подключения к PostgreSQL.
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

// DSN формирует строку подключения к PostgreSQL.
func (c DBConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode,
	)
}

// Load читает конфигурацию из переменных окружения, подставляя разумные значения
// по умолчанию.
func Load() Config {
	return Config{
		HTTPAddr:    getEnv("HTTP_ADDR", ":8083"),
		ServiceName: getEnv("SERVICE_NAME", "payment-service"),
		ServicePort: getEnvInt("SERVICE_PORT", 8083),
		ConsulAddr:  getEnv("CONSUL_ADDR", "consul:8500"),
		RabbitMQURL: getEnv("RABBITMQ_URL", "amqp://shop:shop@localhost:5672/"),
		GRPCAddr:    getEnv("GRPC_ADDR", ":9090"),
		MaxAmount:   int64(getEnvInt("PAYMENT_MAX_AMOUNT", 100000)),
		FailureRate: getEnvFloat("PAYMENT_FAILURE_RATE", 0),
		DB: DBConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			Name:     getEnv("DB_NAME", "payment_service"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvFloat(key string, fallback float64) float64 {
	parsed, err := strconv.ParseFloat(os.Getenv(key), 64)
	if err != nil {
		return fallback
	}
	return parsed
}
