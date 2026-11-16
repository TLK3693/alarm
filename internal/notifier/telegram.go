// Package notifier отправляет тревожные сообщения в фиксированный
// Telegram-канал (ленту).
//
// Notifier работает в двух режимах: реальная отправка (если задан
// BOT_TOKEN и FEED_CHAT_ID) и заглушка (без параметров). В режиме заглушки
// Send возвращает nil — это позволяет запускать Pipeline без токена
// для локальной отладки.
//
// Ошибки отправки не критичны: Pipeline логирует их и продолжает, потому
// что сообщение уже сохранено в Excel и Border.
package notifier

import (
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/alarm/internal/alert"
)

// _maxTextLen — предел длины текста в сообщении ленты. Telegram ограничивает
// сообщение 4096 символами; оставляем запас на шапку и ссылку.
const _maxTextLen = 3500

var _ io.Closer = (*Notifier)(nil)

// Notifier отправляет сообщения в один Telegram-канал.
// Если bot == nil — режим заглушки: Send ничего не делает.
type Notifier struct {
	bot    *tgbotapi.BotAPI
	chatID int64
}

// New создаёт Notifier. Если token или chatID пусты — заглушка.
//
// Транспорт настроен на IPv6-приоритет: у российских провайдеров
// IPv4 к api.telegram.org часто обрезан DPI (TCP проходит, TLS нет),
// а IPv6 до того же хоста работает напрямую. Fallback на IPv4 оставлен
// на случай, если IPv6 временно недоступен.
func New(token string, chatID int64) (*Notifier, error) {
	if token == "" || chatID == 0 {
		return &Notifier{}, nil
	}

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	client := &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			TLSHandshakeTimeout: 30 * time.Second,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				// IPv6 первым: он у нас проходит. Если не удалось —
				// пробуем IPv4 (может сработать через прокси/DPI).
				if conn, err := dialer.DialContext(ctx, "tcp6", addr); err == nil {
					return conn, nil
				}
				return dialer.DialContext(ctx, "tcp4", addr)
			},
		},
	}

	bot, err := tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, client)
	if err != nil {
		return nil, fmt.Errorf("init bot: %w", err)
	}
	return &Notifier{bot: bot, chatID: chatID}, nil
}

// Enabled сообщает, работает ли Notifier в реальном режиме.
// Используется в main для логов.
func (n *Notifier) Enabled() bool {
	return n.bot != nil
}

// Send отправляет Alert в ленту. В режиме заглушки — no-op.
// Контекст проверяется перед отправкой: если отменён, отправка пропускается.
// Ошибки возвращаются обёрнутыми, логирует вызывающий.
func (n *Notifier) Send(ctx context.Context, a alert.Alert) error {
	if n.bot == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	msg := tgbotapi.NewMessage(n.chatID, formatMessage(a))
	msg.ParseMode = tgbotapi.ModeHTML
	msg.DisableWebPagePreview = true

	if _, err := n.bot.Send(msg); err != nil {
		return fmt.Errorf("send %s: %w", a.Link, err)
	}
	return nil
}

// Close освобождает ресурсы. В tgbotapi v5 нет явного Close —
// HTTP-клиент собирается сборщиком мусора. Метод для симметрии с Parser
// и ExcelStore.
func (n *Notifier) Close() error {
	return nil
}

// truncate обрезает текст до max символов (рун, не байт — иначе
// многобайтная кириллица порежется посреди символа и получится «крякозябра»).
func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

// formatMessage собирает HTML-сообщение:
//
//	🚨 <b>Город</b> · <b>Тип</b>
//	📅 16.11.2026 20:29:41
//
//	текст
//	в несколько строк
//
//	<a href="...">🔗 Источник</a>
//
// Внимание: все переводы строк — двойные кавычки ("\n"), не raw-строки.
// Все динамические части экранируются через html.EscapeString, т.к.
// ParseMode=HTML.
func formatMessage(a alert.Alert) string {
	var b strings.Builder

	b.WriteString("🚨 <b>")
	b.WriteString(html.EscapeString(a.City))
	b.WriteString("</b>")
	if a.AttackType != "" {
		b.WriteString(" · <b>")
		b.WriteString(html.EscapeString(a.AttackType))
		b.WriteString("</b>")
	}

	b.WriteString("\n📅 ")
	if a.Date.IsZero() {
		b.WriteString("—")
	} else {
		b.WriteString(a.Date.Local().Format("02.01.2006 15:04:05"))
	}

	b.WriteString("\n\n")
	b.WriteString(html.EscapeString(truncate(a.Text, _maxTextLen)))

	b.WriteString("\n\n<a href=\"")
	b.WriteString(html.EscapeString(a.Link))
	b.WriteString("\">🔗 Источник</a>")

	return b.String()
}
