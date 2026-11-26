// Package pipeline — оркестратор: единственное место с бизнес-логикой.
//
// Pipeline связывает все компоненты (source.Parser, alert.Analyzer,
// alert.Border, store.ExcelStore, notifier.Notifier) и выполняет один
// цикл обработки в RunOnce. Порядок фаз фиксирован спецификацией:
//
//	A. Сбор: опрос каналов, фильтрация (Border → spam → alert → article → city).
//	B. Сортировка по времени сообщения.
//	C. Excel: AppendBatch (критично — при ошибке Border не трогаем).
//	D. Notifier.Send → Border.Add (rate-limited, retry на 429).
//	E. Excel.Save.
//
// Ошибки возвращаются только в критичных случаях (Excel). Всё остальное
// логируется и не прерывает цикл.
package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/alarm/internal/alert"
	"github.com/alarm/internal/config"
	"github.com/alarm/internal/notifier"
	"github.com/alarm/internal/source"
	"github.com/alarm/internal/stats"
	"github.com/alarm/internal/store"
)

// Pipeline держит все компоненты одного цикла.
// Не потокобезопасен на уровне RunOnce — цикл должен вызываться
// последовательно (одна горутина-тикер в main).
type Pipeline struct {
	sources     []source.Channel
	parser      *source.Parser
	analyzer    *alert.Analyzer
	border      *alert.Border
	excel       *store.ExcelStore
	notifier    *notifier.Notifier
	textDedup   *alert.TextDeduplicator
	mapCooldown *stats.MapCooldown
}

// New собирает Pipeline из конфига и источников.
//
// При старте:
//   - открывает ExcelStore (создаёт файл при необходимости);
//   - читает последние cfg.BorderCap ссылок;
//   - заполняет Border их ID — «бот помнит» предыдущий запуск.
func New(cfg config.Config, sources []source.Channel) (*Pipeline, error) {
	excel, err := store.NewExcelStore(cfg.ExcelFile)
	if err != nil {
		return nil, fmt.Errorf("open excel: %w", err)
	}

	border := alert.NewBorder(cfg.BorderCap)
	analyzer := alert.NewAnalyzer()

	links, err := excel.LastLinks(cfg.BorderCap)
	if err != nil {
		_ = excel.Close()
		return nil, fmt.Errorf("read last links: %w", err)
	}

	restored := 0
	for _, link := range links {
		id := analyzer.ExtractID(link)
		if id == "" {
			slog.Warn("border restore: bad link", "link", link)
			continue
		}
		border.Add(id)
		restored++
	}
	slog.Info("border restored", "ids", restored, "capacity", cfg.BorderCap)

	ntf, err := notifier.New(cfg.BotToken, cfg.FeedChatID)
	if err != nil {
		_ = excel.Close()
		return nil, fmt.Errorf("init notifier: %w", err)
	}
	if ntf.Enabled() {
		slog.Info("notifier enabled", "chat_id", cfg.FeedChatID)
	} else {
		slog.Info("notifier disabled (stub mode)")
	}

	// Восстанавливаем хеши текстов и городов (текст + город)
	lastAlerts, err := excel.LastAlertsForDedup(cfg.BorderCap)
	if err != nil {
		_ = excel.Close()
		return nil, fmt.Errorf("read last alerts for dedup: %w", err)
	}

	textDedup := alert.NewTextDeduplicator(cfg.BorderCap)
	for _, a := range lastAlerts {
		textDedup.IsDuplicate(a.Text, a.City)
	}
	slog.Info("text dedup restored", "ids", len(lastAlerts), "capacity", cfg.BorderCap)

	return &Pipeline{
		sources:     sources,
		parser:      source.NewParser(cfg.HTTPTimeout),
		analyzer:    analyzer,
		border:      border,
		excel:       excel,
		notifier:    ntf,
		textDedup:   textDedup,
		mapCooldown: stats.NewMapCooldown(5 * time.Minute),
	}, nil
}

// / RunOnce выполняет один цикл опроса и обработки.
//
// Возвращает ошибку только при неудачной записи в Excel (фаза C или E).
// Ошибки каналов, парсинга и отправки в ленту логируются и не прерывают цикл.
func (p *Pipeline) RunOnce(ctx context.Context) error {
	start := time.Now()

	// Фаза A: сбор.
	pending := p.collect(ctx)

	// Фаза B: сортировка по времени сообщения.
	slices.SortStableFunc(pending, func(a, b alert.Alert) int {
		return a.Date.Compare(b.Date)
	})

	// Нечего писать.
	if len(pending) == 0 {
		if err := p.excel.Save(); err != nil {
			return fmt.Errorf("save excel: %w", err)
		}
		slog.Info("cycle done", "new", 0, "took", time.Since(start))
		return nil
	}

	// Фаза C: запись в Excel (критично).
	if err := p.excel.AppendBatch(pending); err != nil {
		return fmt.Errorf("append batch: %w", err)
	}

	// Фаза D: отправка в ленту + фиксация в Border.
	//
	// Порядок: Send → Border.Add. При успехе — ID в Border.
	// При провале после всех retry — тоже Add, чтобы не дублировать
	// в Excel на следующем цикле, но логируем как ERROR.
	//
	// Такой порядок гарантирует: одно сообщение = одна строка в Excel =
	// одна попытка отправки. При потере уведомления — оно в логе,
	// а не спамит дублями.
	sent, failed := 0, 0
	for _, a := range pending {
		if err := ctx.Err(); err != nil {
			slog.Warn("send interrupted", "remaining", len(pending)-sent-failed)
			break
		}

		id := p.analyzer.ExtractID(a.Link)
		if err := p.notifier.Send(ctx, a); err != nil {
			failed++
			slog.Error("notify failed after retries", "link", a.Link, "err", err)
		} else {
			sent++
			// Запускаем только если текстовое сообщение ушло успешно.
			// MapCooldown проверит, не делали ли мы снимок для этого
			// региона за последние 5 минут, чтобы не спамить канал.
			if p.mapCooldown.CanTake(a.City) {
				go p.sendMapScreenshot(ctx, a.City)
			}
		}
		p.border.Add(id)
	}

	// Фаза E: сохранение.
	if err := p.excel.Save(); err != nil {
		return fmt.Errorf("save excel: %w", err)
	}

	slog.Info("cycle done",
		"new", len(pending),
		"sent", sent,
		"failed", failed,
		"border", p.border.Len(),
		"took", time.Since(start),
	)
	return nil
}

// collect опрашивает все каналы и возвращает сообщения, прошедшие фильтр.
func (p *Pipeline) collect(ctx context.Context) []alert.Alert {
	var pending []alert.Alert

	for _, ch := range p.sources {
		if err := ctx.Err(); err != nil {
			slog.Warn("collect interrupted", "err", err)
			break
		}

		msgs, err := p.parser.Parse(ctx, ch)
		if err != nil {
			slog.Warn("parse channel failed", "channel", ch.Name, "err", err)
			continue
		}

		for _, m := range msgs {
			id := p.analyzer.ExtractID(m.Link)
			if id == "" {
				slog.Warn("bad link", "channel", ch.Name, "link", m.Link)
				continue
			}
			if p.border.Has(id) {
				continue
			}
			if p.analyzer.IsSpam(m.Text) {
				continue
			}
			if !p.analyzer.IsAlert(m.Text) {
				continue
			}
			if p.analyzer.IsLikelyArticle(m.Text) {
				continue
			}

			city, ok := p.analyzer.DetectCity(m.Text, ch.City)
			if !ok {
				continue
			}

			// Проверяем на дубликат (текст + город)
			if p.textDedup.IsDuplicate(m.Text, city) {
				continue
			}

			pending = append(pending, alert.Alert{
				Message:    m,
				City:       city,
				Region:     alert.DetectRegion(city),
				AttackType: p.analyzer.DetectAttackType(m.Text),
			})
		}
	}

	return pending
}

// Close освобождает ресурсы в порядке, обратном захвату.
func (p *Pipeline) Close() error {
	var firstErr error

	if err := p.notifier.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := p.parser.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := p.excel.Save(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := p.excel.Close(); err != nil && firstErr == nil {
		firstErr = err
	}

	return firstErr
}

func (p *Pipeline) Excel() *store.ExcelStore     { return p.excel }
func (p *Pipeline) Notifier() *notifier.Notifier { return p.notifier }

// SendStats генерирует и отправляет часовую статистику в ленту.
// Вызывается из main раз в час в отдельной горутине.
func (p *Pipeline) SendStats(ctx context.Context) {
	records, err := p.excel.ReadLastDays(30)
	if err != nil {
		slog.Error("stats: read excel", "err", err)
		return
	}
	if len(records) == 0 {
		slog.Info("stats: no records")
		return
	}

	now := time.Now()

	// 1. Гистограмма по часам
	if img, err := stats.HourlyReport(records, now); err != nil {
		slog.Error("stats: hourly render", "err", err)
	} else if err := p.notifier.SendPhoto(ctx, img, "📊 Сообщения по часам"); err != nil {
		slog.Warn("stats: hourly send", "err", err)
	}

	// 2. Топ городов за 1 день
	if img, err := stats.TopRegions(records, 1, now); err != nil {
		slog.Error("stats: regions 1d render", "err", err)
	} else if err := p.notifier.SendPhoto(ctx, img, "🏙 Топ городов за сутки"); err != nil {
		slog.Warn("stats: regions 1d send", "err", err)
	}

	// 3. Топ городов за 30 дней
	if img, err := stats.TopRegions(records, 30, now); err != nil {
		slog.Error("stats: regions 30d render", "err", err)
	} else if err := p.notifier.SendPhoto(ctx, img, "🏙 Топ городов за 30 дней"); err != nil {
		slog.Warn("stats: regions 30d send", "err", err)
	}

	// 4. Теплокарты для каждого города (за 30 дней)
	for cityName := range stats.CityGroups {
		if img, err := stats.HeatmapReport(records, cityName, 30, now); err != nil {
			slog.Error("stats: heatmap render", "city", cityName, "err", err)
		} else if err := p.notifier.SendPhoto(ctx, img, fmt.Sprintf("🔥 Теплокарта: %s (30 дней)", cityName)); err != nil {
			slog.Warn("stats: heatmap send", "city", cityName, "err", err)
		}
	}
}

func (p *Pipeline) sendMapScreenshot(ctx context.Context, region string) {
	// Ждем 5 минуту, чтобы карта обновилась после тревоги
	select {
	case <-ctx.Done():
		return
	case <-time.After(5 * time.Minute):
	}

	slog.Info("capturing map screenshot", "region", region)

	// Используем отдельный контекст, чтобы скриншот не отменялся при остановке опроса
	imgCtx := context.Background()
	img, err := stats.CaptureRegion(imgCtx, region)
	if err != nil {
		slog.Error("map screenshot failed", "region", region, "err", err)
		return
	}

	// Отправляем картинку в ленту
	err = p.notifier.SendPhoto(ctx, img, fmt.Sprintf("🗺 Карта по региону: %s", region))
	if err != nil {
		slog.Warn("send map screenshot failed", "region", region, "err", err)
	}
}
