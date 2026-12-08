package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chat/bot"
	"chat/config"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	workerCount = 10
	queueSize   = 200
	webhookPath = "/telegram"
)

func main() {
	// Load configuration
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal("Config error:", err)
	}

	// Initialize Telegram bot
	botAPI, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		log.Fatal("Bot initialization error:", err)
	}

	log.Printf("Bot started: @%s", botAPI.Self.UserName)

	// Initialize handler
	handler := bot.NewHandler(botAPI, cfg.AdminTelegramID)

	// Create update queue
	updateQueue := make(chan tgbotapi.Update, queueSize)

	// Start worker pool
	startWorkerPool(workerCount, updateQueue, handler)

	// Register webhook with Telegram
	webhookURL := cfg.RenderURL + webhookPath

	if err := setTelegramWebhook(
		cfg.BotToken,
		webhookURL,
		cfg.WebhookSecret,
	); err != nil {
		log.Fatal("Webhook registration error:", err)
	}

	log.Println("Webhook registered:", webhookURL)

	// Check webhook status
	webhookInfo, err := botAPI.GetWebhookInfo()
	if err != nil {
		log.Println("Webhook info error:", err)
	} else {
		log.Println("Telegram webhook URL:", webhookInfo.URL)

		if webhookInfo.LastErrorDate != 0 {
			log.Println("Telegram webhook error:", webhookInfo.LastErrorMessage)
		}
	}

	// HTTP server
	mux := http.NewServeMux()

	mux.HandleFunc(webhookPath, func(w http.ResponseWriter, r *http.Request) {
		handleWebhook(w, r, updateQueue, cfg.WebhookSecret)
	})

	// Health check
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Bot is running"))
	})

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("HTTP server listening on port:", cfg.Port)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("HTTP server error:", err)
	}
}

// Worker Pool
func startWorkerPool(
	workerCount int,
	queue <-chan tgbotapi.Update,
	handler *bot.Handler,
) {
	for i := 0; i < workerCount; i++ {
		workerID := i + 1

		go func() {
			log.Printf("Worker %d started", workerID)

			for update := range queue {
				func() {
					defer func() {
						if recovered := recover(); recovered != nil {
							log.Printf("Worker %d panic: %v", workerID, recovered)
						}
					}()

					handler.HandleUpdate(update)
				}()
			}
		}()
	}
}

// Telegram Webhook Handler
func handleWebhook(
	w http.ResponseWriter,
	r *http.Request,
	queue chan<- tgbotapi.Update,
	secret string,
) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Verify Telegram webhook secret
	requestSecret := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")

	if subtle.ConstantTimeCompare(
		[]byte(requestSecret),
		[]byte(secret),
	) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Limit request body size
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	var update tgbotapi.Update

	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Send update to queue
	select {
	case queue <- update:
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))

	default:
		// Telegram can retry when it receives a non-2xx response.
		http.Error(w, "Queue is full", http.StatusServiceUnavailable)
	}
}

// Register webhook with Telegram Bot API
func setTelegramWebhook(
	token string,
	webhookURL string,
	secret string,
) error {
	apiURL := fmt.Sprintf(
		"https://api.telegram.org/bot%s/setWebhook",
		token,
	)

	form := url.Values{}
	form.Set("url", webhookURL)
	form.Set("secret_token", secret)

	client := &http.Client{
		Timeout: 15 * time.Second,
	}

	request, err := http.NewRequest(
		http.MethodPost,
		apiURL,
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return err
	}

	request.Header.Set(
		"Content-Type",
		"application/x-www-form-urlencoded",
	)

	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return err
	}

	if !result.OK {
		return fmt.Errorf("Telegram rejected webhook: %s", result.Description)
	}

	return nil
}