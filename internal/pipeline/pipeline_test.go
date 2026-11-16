package pipeline

import "testing"

func TestNew_RestoresBorderFromExcel(t *testing.T) {
	t.Skip("TODO: временный .xlsx с 3 строками → Border.Len() == 3")
}

func TestRunOnce_NoNewMessages(t *testing.T) {
	t.Skip("TODO: мок парсера с пустым списком → Save вызывается, ошибки нет")
}

func TestRunOnce_FiltersByIsAlert(t *testing.T) {
	t.Skip("TODO: канал отдаёт новость без ключей → pending пуст")
}

func TestRunOnce_FiltersGeneralChannelWithoutCity(t *testing.T) {
	t.Skip("TODO: общий канал, текст без города → пропуск")
}

func TestRunOnce_AppendsToExcelAndBorder(t *testing.T) {
	t.Skip("TODO: 2 сообщения → Excel +2 строки, Border.Len()+2")
}

func TestRunOnce_ExcelErrorKeepsBorder(t *testing.T) {
	t.Skip("TODO: сломанный ExcelStore → ошибка, Border не вырос")
}
