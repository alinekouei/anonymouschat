package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	BotToken       string
	AdminTelegramID int64
	RenderURL      string
	WebhookSecret  string
	Port           string
}

func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	adminID, err := strconv.ParseInt(
		strings.TrimSpace(os.Getenv("ADMIN_TELEGRAM_ID")),
		10,
		64,
	)
	if err != nil || adminID <= 0 {
		return nil, fmt.Errorf("ADMIN_TELEGRAM_ID is invalid")
	}

	cfg := &Config{
		BotToken:        strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		AdminTelegramID: adminID,
		RenderURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("RENDER_EXTERNAL_URL")), "/"),
		WebhookSecret:   strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_TOKEN")),
		Port:            strings.TrimSpace(os.Getenv("PORT")),
	}

	if cfg.BotToken == "" {
		return nil, fmt.Errorf("BOT_TOKEN is missing")
	}

	if cfg.RenderURL == "" {
		return nil, fmt.Errorf("RENDER_EXTERNAL_URL is missing")
	}

	if cfg.WebhookSecret == "" || len(cfg.WebhookSecret) > 256 {
		return nil, fmt.Errorf("WEBHOOK_SECRET_TOKEN must be 1 to 256 characters")
	}

	for _, char := range cfg.WebhookSecret {
		valid := (char >= 'A' && char <= 'Z') ||
			(char >= 'a' && char <= 'z') ||
			(char >= '0' && char <= '9') ||
			char == '_' || char == '-'

		if !valid {
			return nil, fmt.Errorf("WEBHOOK_SECRET_TOKEN contains invalid characters")
		}
	}

	if cfg.Port == "" {
		cfg.Port = "8080"
	}

	return cfg, nil
}