package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Env      string
	Port     int
	Database DatabaseConfig
	Redis    RedisConfig
	WeCom    WeComConfig
	JWT      JWTConfig
}

type DatabaseConfig struct {
	URL             string
	MaxConns        int
	MinConns        int
	MaxConnLifetime int
	MaxConnIdleTime int
}

type RedisConfig struct {
	URL      string
	PoolSize int
}

type WeComConfig struct {
	CorpID        string
	AgentID       int
	Secret        string
	Token         string
	EncodingAESKey string
}

type JWTConfig struct {
	SecretKey string
}

func Load() (*Config, error) {
	// Load .env file if exists (ignore error if not found)
	_ = godotenv.Load()

	port, _ := strconv.Atoi(getEnv("APP_PORT", "8080"))
	agentID, _ := strconv.Atoi(getEnv("WECOM_AGENT_ID", "0"))

	cfg := &Config{
		Env:  getEnv("APP_ENV", "development"),
		Port: port,
		Database: DatabaseConfig{
			URL:             getEnv("DATABASE_URL", "postgres://dgt:dgt123@localhost:5432/dgt_saas?sslmode=disable"),
			MaxConns:        25,
			MinConns:        5,
			MaxConnLifetime: 300,
			MaxConnIdleTime: 600,
		},
		Redis: RedisConfig{
			URL:      getEnv("REDIS_URL", "redis://localhost:6379/0"),
			PoolSize: 10,
		},
		WeCom: WeComConfig{
			CorpID:         getEnv("WECOM_CORP_ID", ""),
			AgentID:        agentID,
			Secret:         getEnv("WECOM_SECRET", ""),
			Token:          getEnv("WECOM_TOKEN", ""),
			EncodingAESKey: getEnv("WECOM_ENCODING_AES_KEY", ""),
		},
		JWT: JWTConfig{
			SecretKey: getEnv("JWT_SECRET_KEY", "dgt-saas-default-secret-change-in-production"),
		},
	}

	return cfg, nil
}

func (c *Config) IsDevelopment() bool {
	return c.Env == "development"
}

func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		panic(fmt.Sprintf("Failed to load config: %v", err))
	}
	return cfg
}
