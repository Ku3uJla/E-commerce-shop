package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config содержит все настройки сервиса заказов, считываемые при запуске.
type Config struct {
	HTTPAddr    string
	ServiceName string
	ServicePort int
	ConsulAddr  string
	// CatalogURL используется для расчёта цен позиций заказа.
	CatalogURL string
	// RabbitMQURL – строка подключения к брокеру по AMQP.
	RabbitMQURL string
	// PaymentGRPCAddr – адрес gRPC-сервиса оплаты (host:port).
	PaymentGRPCAddr string
	DB              DBConfig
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
		HTTPAddr:        getEnv("HTTP_ADDR", ":8082"),
		ServiceName:     getEnv("SERVICE_NAME", "order-service"),
		ServicePort:     getEnvInt("SERVICE_PORT", 8082),
		ConsulAddr:      getEnv("CONSUL_ADDR", "consul:8500"),
		CatalogURL:      getEnv("CATALOG_SERVICE_URL", "http://localhost:8081"),
		RabbitMQURL:     getEnv("RABBITMQ_URL", "amqp://shop:shop@localhost:5672/"),
		PaymentGRPCAddr: getEnv("PAYMENT_GRPC_ADDR", "localhost:9090"),
		DB: DBConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			Name:     getEnv("DB_NAME", "order_service"),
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
