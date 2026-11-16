/*
Чтение env, разумные значения по умолчанию, ошибки — с контекстом. Валидация FEED_CHAT_ID через ParseInt, чтобы Notifier получал уже int64.

// Package config загружает настройки бота из переменных окружения.
//
// Все значения имеют разумные значения по умолчанию, кроме BOT_TOKEN и
// FEED_CHAT_ID — они нужны только когда включена отправка в ленту.
// Отсутствие BOT_TOKEN или FEED_CHAT_ID не является ошибкой: в этом
// случае Notifier работает в режиме заглушки.
//
// Загрузка происходит ровно один раз — в main() перед запуском pipeline.
*/
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config — все настройки бота, прочитанные из переменных окружения.
type Config struct {
	BotToken     string
	FeedChatID   int64
	ExcelFile    string
	PollInterval time.Duration
	BorderCap    int
	HTTPTimeout  time.Duration
}

// Читает env, парсит POLL_INTERVAL, BORDER_CAP, HTTP_TIMEOUT, FEED_CHAT_ID. Ошибки оборачивает с именем переменной.
func Load() (Config, error) {
	pollInterval, err := parseDuration("POLL_INTERVAL", 5*time.Minute)
	if err != nil {
		return Config{}, err
	}
	borderCap, err := parseInt("BORDER_CAP", 180)
	if err != nil {
		return Config{}, err
	}
	httpTimeout, err := parseDuration("HTTP_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	feedChatID, err := parseInt64("FEED_CHAT_ID", 0)
	if err != nil {
		return Config{}, err
	}

	return Config{
		BotToken:     os.Getenv("BOT_TOKEN"),
		FeedChatID:   feedChatID,
		ExcelFile:    getenv("EXCEL_FILE", "events.xlsx"),
		PollInterval: pollInterval,
		BorderCap:    borderCap,
		HTTPTimeout:  httpTimeout,
	}, nil
}

// NotifierEnabled сообщает, заданы ли параметры для отправки в ленту.
//
//	true, если заданы и BOT_TOKEN, и FEED_CHAT_ID. Используется в main для выбора реального/заглушечного Notifier.
func (c Config) NotifierEnabled() bool {
	return c.BotToken != "" && c.FeedChatID != 0
}

// Возвращает env-значение или дефолт, если пусто.
func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Парсит time.ParseDuration. Пустая переменная → дефолт.
func parseDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}

// Парсит целое > 0. Некорректное значение — ошибка.
func parseInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s: must be positive", key)
	}
	return n, nil
}

// Парсит int64. Для FEED_CHAT_ID (Telegram использует int64 для chat ID).
func parseInt64(key string, def int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}
