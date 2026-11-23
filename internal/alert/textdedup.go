/*
Используем быстрый и надёжный хеш fnv.New64a.
Перед хешированием текст нормализуется (нижний регистр, удаление лишних пробелов), чтобы сообщения «Опасность по БПЛА» и «опасность по бпла» считались одинаковыми.
*/
package alert

import (
	"hash/fnv"
	"strings"
	"sync"
)

// TextDeduplicator — ограниченная очередь хешей (текст + город).
type TextDeduplicator struct {
	mu   sync.Mutex
	seen map[uint64]struct{}
	fifo []uint64
	cap  int
}

func NewTextDeduplicator(capacity int) *TextDeduplicator {
	return &TextDeduplicator{
		seen: make(map[uint64]struct{}, capacity),
		fifo: make([]uint64, 0, capacity),
		cap:  capacity,
	}
}

// IsDuplicate проверяет, есть ли хеш текста и города в очереди.
func (d *TextDeduplicator) IsDuplicate(text, city string) bool {
	hash := hashText(text, city)

	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.seen[hash]; ok {
		return true
	}

	if len(d.fifo) >= d.cap {
		oldest := d.fifo[0]
		delete(d.seen, oldest)
		d.fifo = d.fifo[1:]
	}

	d.seen[hash] = struct{}{}
	d.fifo = append(d.fifo, hash)
	return false
}

// hashText нормализует текст и город, после чего считает FNV-64 хеш.
func hashText(text, city string) uint64 {
	normalizedText := strings.ToLower(strings.Join(strings.Fields(text), " "))
	normalizedCity := strings.ToLower(strings.TrimSpace(city))
	combined := normalizedText + "|" + normalizedCity

	h := fnv.New64a()
	_, _ = h.Write([]byte(combined))
	return h.Sum64()
}
