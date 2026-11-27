// Command bot — точка входа бота-агрегатора тревожных оповещений.
//
// Только wiring и жизненный цикл процесса:
//   - загрузка конфига;
//   - настройка логгера;
//   - создание Pipeline (внутри восстанавливается Border из Excel);
//   - первый цикл сразу, дальше — по тикеру;
//   - статистика в 08:00 и 20:00 МСК в отдельной горутине;
//   - graceful shutdown по SIGINT / SIGTERM.
//
// os.Exit вызывается только здесь (Uber: Exit in Main). Все компоненты
// ниже возвращают ошибки — main решает, как реагировать.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alarm/internal/config"
	"github.com/alarm/internal/pipeline"
	"github.com/alarm/internal/source"
	"github.com/joho/godotenv"
)

func main() {
	setupLogger()

	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run — вся логика процесса. Возвращает ошибку только в критичных случаях
// (конфиг, инициализация pipeline). Ошибки отдельных циклов логируются
// и не прерывают работу.
func run() error {
	// .env опционален: если файла нет — тихо пропускаем, читаем os env.
	if err := godotenv.Load(); err != nil {
		slog.Info("no .env file, using environment", "err", err)
	} else {
		slog.Info(".env loaded")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	sources := source.DefaultSources()
	slog.Info("starting",
		"sources", len(sources),
		"poll_interval", cfg.PollInterval,
		"border_cap", cfg.BorderCap,
		"excel_file", cfg.ExcelFile,
	)

	p, err := pipeline.New(cfg, sources)
	if err != nil {
		return fmt.Errorf("init pipeline: %w", err)
	}
	defer func() {
		if cerr := p.Close(); cerr != nil {
			slog.Error("close pipeline", "err", cerr)
		}
	}()

	// Первый цикл — сразу, не ждём тикер. Бот должен приносить свежие
	// сообщения через секунды после старта, а не через 5 минут.
	if err := p.RunOnce(ctx); err != nil {
		slog.Error("first run", "err", err)
	}

	// ВРЕМЕННО ДЛЯ ТЕСТА: раскомментируйте строку ниже, чтобы проверить
	// генерацию графиков сразу при запуске, не дожидаясь 08:00 или 20:00.
	// p.SendStats(ctx)

	// Горутина для генерации и отправки статистики в 08:00 и 20:00 МСК.
	// Отдельная горутина нужна, чтобы отправка графиков (с учётом
	// rate limiter'а) не блокировала основной цикл опроса каналов.
	go func() {
		msk := time.FixedZone("MSK", 3*3600)
		for {
			now := time.Now().In(msk)
			var nextRun time.Time

			// Вычисляем время следующего запуска (08:00 или 20:00)
			if now.Hour() < 8 {
				nextRun = time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, msk)
			} else if now.Hour() < 20 {
				nextRun = time.Date(now.Year(), now.Month(), now.Day(), 20, 0, 0, 0, msk)
			} else {
				// Если уже после 20:00 — следующий запуск завтра в 08:00
				nextRun = time.Date(now.Year(), now.Month(), now.Day()+1, 8, 0, 0, 0, msk)
			}

			waitDuration := time.Until(nextRun)
			slog.Info("stats scheduled", "next_run", nextRun.Format("02.01.2006 15:04"), "wait", waitDuration)

			select {
			case <-ctx.Done():
				return
			case <-time.After(waitDuration):
				p.SendStats(ctx)
			}
		}
	}()

	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()

	slog.Info("entering poll loop", "interval", cfg.PollInterval)

	for {
		select {
		case <-ctx.Done():
			slog.Info("shutdown signal received")
			return nil
		case <-ticker.C:
			if err := p.RunOnce(ctx); err != nil {
				slog.Error("run once", "err", err)
			}
		}
	}
}

// setupLogger настраивает slog: текстовый вывод в stdout, уровень Info.
// Для production можно переключить на JSON и уровень из env, но пока
// фиксируем — легче дебажить локально.
func setupLogger() {
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	slog.SetDefault(slog.New(h))
}
