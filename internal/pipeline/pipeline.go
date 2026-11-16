// Package pipeline — оркестратор: единственное место с бизнес-логикой.
//
// Pipeline связывает все компоненты (source.Parser, alert.Analyzer,
// alert.Border, store.ExcelStore, notifier.Notifier) и выполняет один
// цикл обработки в RunOnce. Порядок фаз фиксирован спецификацией:
//
//	A. Сбор: опрос каналов, фильтрация (Border → IsAlert → DetectCity).
//	B. Проверка пустоты: если нечего писать — сохранить и выйти.
//	C. Excel: AppendBatch (критично — при ошибке Border не трогаем).
//	D. Border.Add + Notifier.Send (best-effort — ошибки только логируем).
//	E. Excel.Save.
//
// Ошибки возвращаются только в критичных случаях (Excel). Всё остальное
// логируется и не прерывает цикл: один упавший канал не ломает остальные,
// одно неудачное уведомление не откатывает Border.
package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/alarm/internal/alert"
	"github.com/alarm/internal/config"
	"github.com/alarm/internal/notifier"
	"github.com/alarm/internal/source"
	"github.com/alarm/internal/store"
)

// Pipeline держит все компоненты одного цикла.
// Не потокобезопасен на уровне RunOnce — цикл должен вызываться
// последовательно (одна горутина-тикер в main).
type Pipeline struct {
	sources  []source.Channel
	parser   *source.Parser
	analyzer *alert.Analyzer
	border   *alert.Border
	excel    *store.ExcelStore
	notifier *notifier.Notifier
}

// New собирает Pipeline из конфига и источников.
//
// При старте:
//   - открывает ExcelStore (создаёт файл при необходимости);
//   - читает последние cfg.BorderCap ссылок;
//   - заполняет Border их ID — «бот помнит» предыдущий запуск.
//
// Возвращает ошибку, если Excel не открывается: без него нет ни истории,
// ни восстановления очереди, дальше работать нельзя.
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

	return &Pipeline{
		sources:  sources,
		parser:   source.NewParser(cfg.HTTPTimeout),
		analyzer: analyzer,
		border:   border,
		excel:    excel,
		notifier: ntf,
	}, nil
}

// RunOnce выполняет один цикл опроса и обработки.
//
// Возвращает ошибку только при неудачной записи в Excel (фаза C или E):
// в этом случае Border не обновлён, при следующем цикле сообщения
// запишутся повторно. Ошибки каналов, парсинга и отправки в ленту
// логируются и не прерывают цикл.
func (p *Pipeline) RunOnce(ctx context.Context) error {
	start := time.Now()

	// Фаза A: сбор.
	pending := p.collect(ctx)

	// Фаза B: нечего писать.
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

	// Фаза D: фиксация в Border и отправка (best-effort).
	for _, a := range pending {
		p.border.Add(p.analyzer.ExtractID(a.Link))

		if err := p.notifier.Send(ctx, a); err != nil {
			slog.Warn("notify failed", "link", a.Link, "err", err)
		}
	}

	// Фаза E: сохранение.
	if err := p.excel.Save(); err != nil {
		return fmt.Errorf("save excel: %w", err)
	}

	slog.Info("cycle done",
		"new", len(pending),
		"border", p.border.Len(),
		"took", time.Since(start),
	)
	return nil
}

// collect опрашивает все каналы и возвращает сообщения, прошедшие фильтр.
//
// Для каждого канала ошибка парсинга логируется и не прерывает обход.
// Для каждого сообщения:
//  1. Извлечь ID; пустой → пропуск.
//  2. Border.Has(id) → пропуск (уже обработали).
//  3. IsAlert(text) == false → пропуск (не тревога).
//  4. DetectCity(text, ch.City): !ok → пропуск (общий канал без города).
//  5. Добавить Alert в результат.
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

			pending = append(pending, alert.Alert{
				Message:    m,
				City:       city,
				AttackType: p.analyzer.DetectAttackType(m.Text),
			})
		}
	}

	return pending
}

// Close освобождает ресурсы в порядке, обратном захвату:
// Notifier → Parser → Excel. Последним закрываем Excel, чтобы успеть
// сохранить данные, если что-то пошло не так выше.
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
