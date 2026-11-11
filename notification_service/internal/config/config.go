package config

import (
	"os"
	"strconv"
)

// Config содержит все настройки сервиса уведомлений, считываемые при запуске.
type Config struct {
	HTTPAddr    string
	ServiceName string
	ServicePort int
	ConsulAddr  string
	RabbitMQURL string
}

// Load читает конфигурацию из переменных окружения, подставляя разумные значения
// по умолчанию.
func Load() Config {
	return Config{
		HTTPAddr:    getEnv("HTTP_ADDR", ":8084"),
		ServiceName: getEnv("SERVICE_NAME", "notification-service"),
		ServicePort: getEnvInt("SERVICE_PORT", 8084),
		ConsulAddr:  getEnv("CONSUL_ADDR", "consul:8500"),
		RabbitMQURL: getEnv("RABBITMQ_URL", "amqp://shop:shop@localhost:5672/"),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	parsed, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return parsed
}
