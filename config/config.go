package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string

	RedisHost string
	RedisPort string

	ServerPort string
	GRPCPort   string
	JWTSecret  string

	MessageLimit         int64 // number of messages allowed per window
	MessageWindowSeconds int   // window size in seconds
	RateLimitPrefix      string
}

func LoadConfig() *Config {
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found, using environment variables")
	}
	cfg := &Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "123456"),
		DBName:     getEnv("DB_NAME", "chatService"),

		RedisHost: getEnv("REDIS_HOST", "localhost"),
		RedisPort: getEnv("REDIS_PORT", "6379"),

		ServerPort: getEnv("SERVER_PORT", "8080"),
		GRPCPort:   getEnv("GRPC_PORT", "50051"),
		JWTSecret:  getEnv("JWT_SECRET", "mysecretkey"),

		MessageLimit:         int64(getEnvInt("MESSAGES_LIMIT", 10)),  // default 10 messages per window
		MessageWindowSeconds: getEnvInt("MESSAGES_WINDOW_SECONDS", 1), // default 1 second window
		RateLimitPrefix:      getEnv("RATE_LIMIT_PREFIX", "rl:msg"),
	}
	return cfg
}
func getEnv(key, defaultValue string) string {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	return val
}
func getEnvInt(key string, defaultValue int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		log.Printf("invalid int for %s: %v, using default %d", key, err, defaultValue)
		return defaultValue
	}
	return n
}
