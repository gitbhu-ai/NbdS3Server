package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port            string
	S3Endpoint      string
	S3Region        string
	S3Bucket        string
	S3Key           string
	AccessKeyID     string
	SecretAccessKey string
	DeviceSize      int64
	ExportName      string
}

func LoadConfig() (*Config, error) {
	cfg := &Config{
		Port:            getEnv("NBD_PORT", "10809"),
		S3Endpoint:      getEnv("S3_ENDPOINT", ""),
		S3Region:        getEnv("S3_REGION", "us-east-1"),
		S3Bucket:        getEnv("S3_BUCKET", "nbd-storage"),
		S3Key:           getEnv("S3_KEY", "block-device"),
		AccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
		SecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),
		DeviceSize:      getEnvInt64("DEVICE_SIZE", 1024*1024*1024), // Default 1GB
		ExportName:      getEnv("EXPORT_NAME", "default"),
	}

	if cfg.S3Bucket == "" {
		return nil, fmt.Errorf("S3_BUCKET environment variable is required")
	}

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		var result int64
		fmt.Sscanf(value, "%d", &result)
		if result > 0 {
			return result
		}
	}
	return defaultValue
}
