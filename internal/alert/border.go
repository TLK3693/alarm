/*
FIFO + dedup. sync.Mutex — обычное поле, не указатель, не встроен (Uber: Zero-value Mutexes are Valid). Snapshot возвращает копию (Uber: Copy Slices at Boundaries).

// Border — ограниченная очередь последних обработанных ID с дедупликацией.
//
// Гарантирует O(1) проверку Has и вытесняет самый старый ID при
// переполнении (FIFO). Только в памяти: при старте наполняется из
// ExcelStore.LastLinks, при остановке не сохраняется — Excel источник истины.

*/

package alert

import "sync"

// Border — очередь последних обработанных ID с дедупликацией.
// Ёмкость фиксирована; при переполнении вытесняется самый старый ID (FIFO).
type Border struct {
	mu   sync.Mutex
	seen map[string]struct{}
	fifo []string
	cap  int
}

// NewBorder создаёт очередь на указанное число ID.
// Создаёт очередь на capacity ID. map и slice предаллоцированы.
func NewBorder(capacity int) *Border {
	return &Border{
		seen: make(map[string]struct{}, capacity),
		fifo: make([]string, 0, capacity),
		cap:  capacity,
	}
}

// Has сообщает, содержится ли ID в очереди.
// O(1) проверка «уже видели?». Безопасно из горутин.
func (b *Border) Has(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	_, ok := b.seen[id]
	return ok
}

// Add добавляет ID. Если очередь заполнена — вытесняет самый старый.
// Повторный Add того же ID — no-op.
// Добавляет ID. При переполнении вытесняет самый старый. Повторный Add — no-op.
func (b *Border) Add(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.seen[id]; ok {
		return
	}

	if len(b.fifo) >= b.cap {
		oldest := b.fifo[0]
		delete(b.seen, oldest)
		b.fifo = b.fifo[1:]
	}

	b.seen[id] = struct{}{}
	b.fifo = append(b.fifo, id)
}

// Len возвращает текущий размер очереди.
// Текущий размер.
func (b *Border) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.fifo)
}

// Snapshot возвращает копию текущей очереди (для логов и тестов).
// Копия очереди (Uber: Copy Slices at Boundaries). Не внутренний слайс.
func (b *Border) Snapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	out := make([]string, len(b.fifo))
	copy(out, b.fifo)
	return out
}
