/*
DTO — только поля, никаких методов. Uber-style: Message — транспортный тип.

// Package alert содержит модель сообщения, анализатор текста и очередь
// обработанных ID.
//
// Message — «сырая» DTO: только поля, без методов-вычислителей.
// Вся логика (IsAlert, DetectCity, ...) живёт в Analyzer — это позволяет
// тестировать её независимо от парсинга HTML и переиспользовать.

*/

package alert

import "time"

// Message — «сырое» сообщение, извлечённое из HTML-страницы канала.
// Только данные — вся вычислимая логика живёт в Analyzer.
// Сырое сообщение из HTML: Link, Date, Channel, Text. Пассивный транспортный тип.
type Message struct {
	Link    string    // https://t.me/<channel>/<id>
	Date    time.Time // из <time datetime="...">
	Channel string    // имя канала (для лога и Excel)
	Text    string    // тело сообщения
}

// Alert — сообщение с результатами анализа: город и тип атаки.
// Создаётся Pipeline после прогонки через Analyzer,
// потребляется ExcelStore и Notifier.
// Message + результаты анализа (City, AttackType). Создаётся в Pipeline после прогонки через Analyzer, потребляется ExcelStore и Notifier.
// Alert — Message + результаты анализа. Создаётся в Pipeline,
// потребляется ExcelStore, Notifier и stats.
type Alert struct {
	Message
	City       string
	Region     string
	AttackType string
}
