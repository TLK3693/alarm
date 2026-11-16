// Анализатор — вся вычислимая логика поверх текста сообщения и канала.
//
// Analyzer не зависит от Message: принимает строки, работает с любыми
// источниками. Создаётся один раз через NewAnalyzer, дальше используется
// только для чтения — безопасен для конкурентных вызовов.
package alert

import "strings"

// _longTextThreshold — порог длины (в рунах), после которого текст
// считается потенциальной статьёй, а не короткой тревогой.
const _longTextThreshold = 500

// _articleExceptions — если длинный текст содержит одно из этих слов,
// это реальная сводка о последствиях, а не статья. Не отбрасываем.
var _articleExceptions = []string{
	"тревога", "опасность", "опастность", "угроза",
	"погиб", "ранен", "повреждён", "поврежден",
}

// Analyzer выполняет все текстовые проверки.
type Analyzer struct {
	attackKeywords []string
	spamKeywords   []string
	cityKeywords   []CityKeyword
}

// NewAnalyzer создаёт анализатор со словарями по умолчанию.
func NewAnalyzer() *Analyzer {
	return &Analyzer{
		attackKeywords: _attackKeywords,
		spamKeywords:   _spamKeywords,
		cityKeywords:   _cityKeywords,
	}
}

// ExtractID возвращает цифровой хвост ссылки.
// "https://t.me/lpr1_treugolnik/219254" → "219254".
// Пустая строка означает, что ссылка не подходит — такое сообщение отбрасывается.
func (a *Analyzer) ExtractID(link string) string {
	i := strings.LastIndexByte(link, '/')
	if i < 0 || i == len(link)-1 {
		return ""
	}
	return link[i+1:]
}

// IsAlert сообщает, содержит ли текст хотя бы один тревожный ключ.
func (a *Analyzer) IsAlert(text string) bool {
	lower := prepareForMatch(text)
	for _, kw := range a.attackKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// IsSpam сообщает, содержит ли текст рекламные/новостные маркеры.
// Применяется до IsAlert: дешевле отсечь мусор заранее.
func (a *Analyzer) IsSpam(text string) bool {
	lower := prepareForMatch(text)
	for _, kw := range a.spamKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// IsLikelyArticle сообщает, является ли текст длинной статьёй/объяснением,
// а не короткой тревогой. Длинный текст без явных триггеров
// (тревога / опасность / погиб / ранен / повреждён) считаем статьёй.
func (a *Analyzer) IsLikelyArticle(text string) bool {
	if len([]rune(text)) < _longTextThreshold {
		return false
	}
	lower := prepareForMatch(text)
	for _, kw := range _articleExceptions {
		if strings.Contains(lower, kw) {
			return false
		}
	}
	return true
}

// DetectCity возвращает город и признак «найден».
//
//   - Городской канал (channelCity != "") — возвращаем его собственный город.
//   - Общий канал — ищем стем в тексте. Не нашли — ("", false): сообщение
//     должно быть отброшено, чтобы не засорять Excel и ленту.
func (a *Analyzer) DetectCity(text, channelCity string) (string, bool) {
	if channelCity != "" {
		return channelCity, true
	}
	lower := prepareForMatch(text)
	for _, kw := range a.cityKeywords {
		if strings.Contains(lower, kw.Stem) {
			return kw.Name, true
		}
	}
	return "", false
}

// DetectAttackType возвращает нормализованный тип атаки или "".
func (a *Analyzer) DetectAttackType(text string) string {
	lower := prepareForMatch(text)
	for _, rule := range _attackTypes {
		for _, kw := range rule.Keywords {
			if strings.Contains(lower, kw) {
				return rule.Name
			}
		}
	}
	return ""
}

// prepareForMatch приводит текст к нижнему регистру и заменяет переводы
// строк на пробелы. Нужно, потому что Message.Text может содержать \n
// (сохранённые <br>), а многословные ключи в словарях пишутся через пробел.
func prepareForMatch(text string) string {
	return strings.ToLower(strings.ReplaceAll(text, "\n", " "))
}
