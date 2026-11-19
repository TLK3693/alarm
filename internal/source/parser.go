// Parser загружает веб-превью Telegram-канала (t.me/s/<name>) и превращает
// HTML в []alert.Message.
//
// Использует HTTP/2 и keep-alive для переиспользования TCP-соединений.
// Имеет таймаут на запрос (чтобы зависший канал не блокировал цикл) и
// отправляет User-Agent (без него Telegram отдаёт 403).
//
// Parser не логирует ошибки — это делает вызывающий (Pipeline). Ошибки
// оборачиваются с именем канала для контекста.

package source

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/alarm/internal/alert"
)

// _userAgent обязателен: с дефолтным UA Telegram отдаёт 403 или пустую страницу.
const _userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) " +
	"Chrome/122.0.0.0 Safari/537.36"

// Parser загружает веб-превью Telegram-канала и превращает HTML в []alert.Message.
// Переиспользует TCP-соединения (HTTP/2), имеет таймаут на запрос.
type Parser struct {
	client *http.Client
}

// NewParser создаёт парсер с HTTP-клиентом, настроенным на HTTP/2,
// таймаут и IPv6-приоритет.
//
// IPv6 первым: у российских провайдеров IPv4 к t.me часто режется DPI
// (TCP проходит, TLS нет), а IPv6 работает. Fallback на IPv4 — на случай
// временной недоступности IPv6.
func NewParser(timeout time.Duration) *Parser {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	return &Parser{
		client: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          32,
				MaxIdleConnsPerHost:   8,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					if conn, err := dialer.DialContext(ctx, "tcp6", addr); err == nil {
						return conn, nil
					}
					return dialer.DialContext(ctx, "tcp4", addr)
				},
			},
		},
	}
}

// Parse загружает страницу канала и возвращает список сообщений.
// Ошибки оборачиваются с именем канала — логирует вызывающий.
// GET + разбор HTML. Ошибки: build request, fetch, status.
func (p *Parser) Parse(ctx context.Context, ch Channel) ([]alert.Message, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ch.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request %s: %w", ch.Name, err)
	}
	req.Header.Set("User-Agent", _userAgent)
	req.Header.Set("Accept-Language", "ru,en;q=0.9")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", ch.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", ch.Name, resp.StatusCode)
	}

	return parseHTML(resp.Body, ch)
}

// Close освобождает idle-соединения клиента.
// Закрывает idle-соединения. Для graceful shutdown.
func (p *Parser) Close() error {
	if t, ok := p.client.Transport.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
	return nil
}

// parseHTML разбирает страницу веб-превью канала.
// Вынесено отдельно — чтобы тестировать на HTML-фикстурах без сети.
// parseHTML разбирает страницу веб-превью канала.
// Разбор HTML на сообщения. Вынесено отдельно — тестируется без сети.
func parseHTML(r io.Reader, ch Channel) ([]alert.Message, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, fmt.Errorf("parse html %s: %w", ch.Name, err)
	}

	var msgs []alert.Message
	doc.Find("div.tgme_widget_message").Each(func(_ int, s *goquery.Selection) {
		// data-post="kupolrussia/152650" — надёжнее, чем <a>
		postID, _ := s.Attr("data-post")
		link := ""
		if postID != "" {
			link = "https://t.me/" + postID
		}
		// fallback на <a>, если data-post отсутствует
		if link == "" {
			href, ok := s.Find("a.tgme_widget_message_date").Attr("href")
			if !ok || href == "" {
				return
			}
			link = href
		}

		text := extractText(s.Find("div.tgme_widget_message_text"))
		if text == "" {
			return
		}

		msgs = append(msgs, alert.Message{
			Link:    link,
			Date:    parseDate(s.Find("time").AttrOr("datetime", "")),
			Channel: ch.Name,
			Text:    text,
		})
	})

	return msgs, nil
}

// extractText превращает HTML-фрагмент в текст, сохраняя разбиение
// по строкам: <br> → \n, затем каждая строка чистится отдельно.
func extractText(sel *goquery.Selection) string {
	if sel.Length() == 0 {
		return ""
	}

	html, err := sel.Html()
	if err != nil {
		return normalizeMultiline(sel.Text())
	}

	// <br> → \n, чтобы структура сообщения сохранилась
	for _, br := range []string{"<br/>", "<br>", "<br />", "<br  />"} {
		html = strings.ReplaceAll(html, br, "\n")
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return normalizeMultiline(sel.Text())
	}
	return stripTrailers(normalizeMultiline(doc.Text()))
}

// normalizeMultiline чистит каждую строку от лишних пробелов,
// сохраняя переводы строк. Пустые строки удаляются.
func normalizeMultiline(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// // normalize схлопывает пробелы и убирает неразрывный пробел.
// // Схлопывает пробелы, убирает nbsp.
// func normalize(s string) string {
// 	s = strings.ReplaceAll(s, "\u00a0", " ")
// 	return strings.Join(strings.Fields(s), " ")
// }

// parseDate разбирает ISO-8601 из <time datetime="...">.
// При ошибке возвращает нулевое время — сообщение всё равно сохраняется.
// RFC3339 из <time datetime>. Ошибка → нулевое время (сообщение не теряется).
func parseDate(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// _trailers — хвостовые фразы, которые каналы приклеивают к сообщениям.
// Срезаем их, чтобы «Подписаться | Предложить новость» не попадало в ленту.
var _trailers = []string{
	"Подписаться | Предложить новость",
	"Подписаться | Предложить новость.",
	"Подписаться",
	"Предложить новость",
	"Горловка! | Предложить новость",
}

func stripTrailers(s string) string {
	for _, t := range _trailers {
		s = strings.ReplaceAll(s, t, "")
	}
	return strings.TrimSpace(s)
}
