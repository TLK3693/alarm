// ExcelStore хранит сообщения в .xlsx.
//
// Открывается один раз при старте, пишет пачками в конце цикла
// (AppendBatch + Save), умеет читать последние ссылки для восстановления
// Border (LastLinks). Является единственным источником истины для
// восстановления очереди обработанных ID после рестарта.
//
// Все публичные методы потокобезопасны (mu sync.Mutex — обычное поле,
// не указатель, Uber-style).
package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/alarm/internal/alert"
)

const (
	_sheetName = "Events"

	_colDate       = 0 // A
	_colTime       = 1 // B
	_colCity       = 2 // C
	_colAttackType = 3 // D
	_colChannel    = 4 // E
	_colLink       = 5 // F
	_colText       = 6 // G
)

var _headers = []interface{}{"Дата", "Время", "Город", "Тип атаки", "Канал", "Ссылка", "Текст"}

var _ io.Closer = (*ExcelStore)(nil)

// ExcelStore хранит сообщения в .xlsx. Открывается один раз при старте,
// пишет пачками в конце цикла, умеет читать последние ссылки для Border.
type ExcelStore struct {
	mu      sync.Mutex
	file    *excelize.File
	path    string
	lastRow int // кэш последней занятой строки, чтобы не читать GetRows на каждый Append
}

// NewExcelStore открывает существующий файл или создаёт новый с заголовками.
// Открывает существующий файл или создаёт новый с заголовками.
func NewExcelStore(path string) (*ExcelStore, error) {
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("stat %s: %w", path, err)
		}
		return create(path)
	}
	return open(path)
}

// Создаёт новый .xlsx с заголовками, потом open для единообразия lastRow.
func create(path string) (*ExcelStore, error) {
	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", _sheetName); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("rename sheet: %w", err)
	}
	if err := f.SetSheetRow(_sheetName, "A1", &_headers); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("write headers: %w", err)
	}
	if err := f.SaveAs(path); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("save new file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close new file: %w", err)
	}
	return open(path)
}

// Открывает файл, кеширует lastRow (число строк) — чтобы не читать GetRows на каждый Append.
func open(path string) (*ExcelStore, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	rows, err := f.GetRows(_sheetName)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("read rows: %w", err)
	}
	return &ExcelStore{file: f, path: path, lastRow: len(rows)}, nil
}

// AppendBatch дописывает пачку сообщений в конец листа.
// Вызывать один раз за цикл — не на каждое сообщение.
// Дописывает пачку строк. Не делает Save.
func (s *ExcelStore) AppendBatch(alerts []alert.Alert) error {
	if len(alerts) == 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i, a := range alerts {
		row := s.lastRow + 1 + i
		cell, err := excelize.CoordinatesToCellName(1, row)
		if err != nil {
			return fmt.Errorf("cell name row %d: %w", row, err)
		}
		values := []interface{}{
			formatDate(a.Date),
			formatTime(a.Date),
			a.City,
			a.AttackType,
			a.Channel,
			a.Link,
			a.Text,
		}
		if err := s.file.SetSheetRow(_sheetName, cell, &values); err != nil {
			return fmt.Errorf("set row %d: %w", row, err)
		}
	}
	s.lastRow += len(alerts)
	return nil
}

// Save сбрасывает изменения на диск.
// Сбрасывает изменения на диск.
func (s *ExcelStore) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.file.Save(); err != nil {
		return fmt.Errorf("save %s: %w", s.path, err)
	}
	return nil
}

// LastLinks возвращает ссылки из последних n строк (без заголовка).
// Порядок сохраняется: старые → новые. Pipeline сам извлекает ID через Analyzer.
// Последние n ссылок (без заголовка), старые → новые.
func (s *ExcelStore) LastLinks(n int) ([]string, error) {
	if n <= 0 {
		return nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.file.GetRows(_sheetName)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}

	// rows[0] — заголовок; пустой файл (только заголовок) → len(rows) == 1
	start := len(rows) - n
	if start < 1 {
		start = 1
	}
	if start >= len(rows) {
		return nil, nil
	}

	links := make([]string, 0, n)
	for _, row := range rows[start:] {
		if _colLink >= len(row) {
			continue
		}
		if link := row[_colLink]; link != "" {
			links = append(links, link)
		}
	}
	return links, nil
}

// Close освобождает файл. Вызывать последним.
// Закрывает файл. Вызывать последним.
func (s *ExcelStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.file.Close()
}

// Форматирование time.Time для колонок. Нулевое время → "".
func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("02.01.2006")
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("15:04:05")
}

// ReadLastDays читает все строки и возвращает Alert за последние N дней.
// Читает весь файл — для 30 дней (≈15 000 строк) это несколько миллисекунд.
func (s *ExcelStore) ReadLastDays(days int) ([]alert.Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.file.GetRows(_sheetName)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}

	cutoff := time.Now().AddDate(0, 0, -days)
	var out []alert.Alert

	for i, row := range rows {
		if i == 0 { // заголовок
			continue
		}
		if len(row) <= _colText {
			continue
		}

		dateStr := row[_colDate] + " " + row[_colTime]
		dt, err := time.ParseInLocation("02.01.2006 15:04:05", dateStr, time.Local)
		if err != nil || dt.Before(cutoff) {
			continue
		}

		out = append(out, alert.Alert{
			Message: alert.Message{
				Link:    row[_colLink],
				Date:    dt,
				Channel: row[_colChannel],
				Text:    row[_colText],
			},
			City:       row[_colCity],
			Region:     alert.DetectRegion(row[_colCity]),
			AttackType: row[_colAttackType],
		})
	}

	return out, nil
}

// LastAlertsForDedup возвращает последние n сообщений (только текст и город)
// для инициализации TextDeduplicator при старте.
func (s *ExcelStore) LastAlertsForDedup(n int) ([]alert.Alert, error) {
	if n <= 0 {
		return nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.file.GetRows(_sheetName)
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}

	start := len(rows) - n
	if start < 1 {
		start = 1
	}
	if start >= len(rows) {
		return nil, nil
	}

	alerts := make([]alert.Alert, 0, n)
	for _, row := range rows[start:] {
		if _colText >= len(row) || _colCity >= len(row) {
			continue
		}
		text := row[_colText]
		if text == "" {
			continue
		}
		alerts = append(alerts, alert.Alert{
			Message: alert.Message{Text: text},
			City:    row[_colCity],
		})
	}
	return alerts, nil
}
