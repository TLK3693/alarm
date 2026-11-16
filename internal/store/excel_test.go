package store

import "testing"

func TestNewExcelStore_CreatesFile(t *testing.T) {
	t.Skip("TODO: временный путь — файл создаётся, LastLinks → пусто")
}

func TestExcelStore_AppendAndLastLinks(t *testing.T) {
	t.Skip("TODO: 3 сообщения → LastLinks(2) возвращает 2 последние ссылки")
}

func TestExcelStore_ReopenKeepsData(t *testing.T) {
	t.Skip("TODO: закрыть, открыть снова — данные и lastRow сохраняются")
}
