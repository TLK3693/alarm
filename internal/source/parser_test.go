package source

import "testing"

func TestParser_Parse(t *testing.T) {
	t.Skip("TODO: тест на testdata/channel.html — количество и поля сообщений")
}

func TestParseDate(t *testing.T) {
	t.Skip("TODO: корректный RFC3339 / пустая строка / мусор")
}

func TestParseHTML_KupolRussia(t *testing.T) {
	t.Skip("TODO: открыть testdata/kupolrussia.html, ожидать 5 сообщений; " +
		"проверить, что в тексте второго есть «Опасность по БПЛА Шарк ДНР» " +
		"с пробелом между «Шарк» и «ДНР» (регрессия на <br/>)")
}
