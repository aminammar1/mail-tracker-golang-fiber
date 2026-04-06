package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Config struct {
	ServerAddress    string
	BaseURL          string
	MongoURI         string
	MongoDatabase    string
	MongoCollection  string
	GmailSMTPUser    string
	GmailAppPassword string
	GmailFromName    string
}

var loadEnvOnce sync.Once

func Load() Config {
	loadEnvOnce.Do(func() {
		loadDotEnv(".env")
	})

	serverAddress := getEnv("MAILTRUCK_SERVER_ADDRESS", ":3000")
	baseURL := strings.TrimRight(getEnv("MAILTRUCK_BASE_URL", "http://localhost:3000"), "/")

	return Config{
		ServerAddress:    serverAddress,
		BaseURL:          baseURL,
		MongoURI:         strings.TrimSpace(os.Getenv("MONGODB_URI")),
		MongoDatabase:    getEnv("MONGODB_DATABASE", "mailtruck"),
		MongoCollection:  getEnv("MONGODB_COLLECTION", "messages"),
		GmailSMTPUser:    strings.TrimSpace(os.Getenv("GMAIL_SMTP_USER")),
		GmailAppPassword: strings.TrimSpace(os.Getenv("GMAIL_APP_PASSWORD")),
		GmailFromName:    strings.TrimSpace(getEnv("GMAIL_FROM_NAME", "MailTruck Tracker")),
	}
}

func getEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func loadDotEnv(path string) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if key == "" || os.Getenv(key) != "" {
			continue
		}

		_ = os.Setenv(key, value)
	}
}
