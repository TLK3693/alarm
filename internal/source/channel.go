/*
Список источников не глобальная переменная — функция. Городской канал задаётся полем City, общий — оставляет City пустым.

// Package source описывает Telegram-каналы-источники и их загрузку.
//
// Channel — единица конфигурации: URL, имя (для логов и Excel) и город.
// City != "" означает городской канал (город фиксирован для всех сообщений),
// City == "" — общий канал, где город определяется из текста.

*/

package source

// Channel — источник сообщений.
// City != "" означает городской канал (город фиксирован),
// City == "" — общий (город ищем в тексте).
type Channel struct {
	URL  string
	Name string
	City string
}

// DefaultSources возвращает список каналов по умолчанию.
// Порядок — как в спецификации: сначала общие, потом городские.
// Возвращает список каналов по умолчанию:  общих + городских. Функция, а не глобальная переменная — чтобы никто не мутировал список.
func DefaultSources() []Channel {
	return []Channel{
		// Общие каналы: город определяется из текста.
		{URL: "https://t.me/s/lpr1_treugolnik", Name: "Lpr1Treugolnik"},
		{URL: "https://t.me/s/kupolrussia", Name: "KupolRussia"},
		{URL: "https://t.me/s/itsdonetsk", Name: "ItsDonetsk"},
		{URL: "https://t.me/s/radarrussiia", Name: "Radarrussiia"},
		{URL: "https://t.me/locatorru", Name: "Locatorru"},
		{URL: "https://t.me/vrv_radar", Name: "RadarVRV"},
		{URL: "https://t.me/kubanonru", Name: "KubanON"},
		{URL: "https://t.me/bplarussiaru", Name: "Bplarussiaru"},
		{URL: "https://t.me/sfetpotyn", Name: "BPLAKASSNODARSKIKRAI"},

		// Городские каналы.
		{URL: "https://t.me/s/Prikhodko1970", Name: "Prikhodko1970", City: "Горловка"},
		{URL: "https://t.me/s/DonbassMediaGroup", Name: "DonbassMediaGroup", City: "Горловка"},
		{URL: "https://t.me/s/gorlovkatyt", Name: "GorlovkaTyt", City: "Горловка"},
		{URL: "https://t.me/gorlovka", Name: "GorlovkaSegodnya", City: "Горловка"},
		{URL: "https://t.me/s/lpr1_Rostov_alarm", Name: "RostovAlarm", City: "Ростов-на-Дону"},
		{URL: "https://t.me/etorostov", Name: "Etorostov", City: "Ростов-на-Дону"},
		{URL: "https://t.me/news161ru", Name: "News161ru", City: "Ростов-на-Дону"},
		{URL: "https://t.me/s/lpr1_Krasnodar_alarm", Name: "KrasnodarAlarm", City: "Краснодар"},
		{URL: "https://t.me/chpkrasnodara", Name: "СHPKrasnodar", City: "Краснодар"},
		{URL: "https://t.me/s/radar_rschs_krd_adygea", Name: "RadarAdygea", City: "Новая Адыгея"},
	}
}
