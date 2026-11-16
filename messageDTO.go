package main

/*
	Класс для компиляции данных из каналов

	Формат сообщения
		Дата: DD.MM.YYYY
	   	Время: HH:MM:SS
		Канал: "%ChannelName%"
		Сообщение: "%Text%"
		Ссылка на сообщение: "%ReferenseLink%"

*/

import (
	"time"
)

type Message struct {
	/* 	Формат - <a cla				ss="tgme_widget_message_date" href="https://t.me/lpr1_treugolnik/219254"

	Унифицированный номер каждого сообщения для Border
	Требуется атрибут href="https://t.me/lpr1_treugolnik/219254", а именно цифры "219254"
	*/
	ID string `json: "tgme_widget_message_date`

	/*	Формат - <div class="tgme_channel_info_header_title"><span dir="auto">Lpr 1</span></div>

		Наименовая канала откуда идет опещание, а именно "Lpr 1"
	*/
	ChannelName string `json: "tgme_channel_info_header_title`

	/*
		Наименования города для проверки при отправки сообщения пользователю
	*/
	CityName string

	/* Формат - <div class="tgme_widget_message_text js-message_text" dir="auto">Запорожская область РФ <br/>Тревога по БПЛА <br/>Повторно</div>

	Текст оповещения, а именно:
		"Запорожская область РФ
		Тревога по БПЛА
		Повторно"
	*/
	Text string `json: "tgme_widget_message_text js-message_text"`

	/* 	Формат - <a class="tgme_widget_message_date" href="https://t.me/lpr1_treugolnik/219254">

	Требутся атрибут href = "...", а именно "https://t.me/lpr1_treugolnik/219254"
	*/
	ReferenseLink string `json: "tgme_widget_message_date`

	/* Формат - <time datetime="2026-06-01T19:13:00+00:00" class="time">22:13</time>

	   Нужно распарсить в более читабельный формат, к примеру:
	   Дата: DD.MM.YYYY
	   Время: HH:MM:SS
	*/
	MessageDate *time.Time `json: "datetime"`
}

func (m *Message) getMessage() {

}

func (m *Message) setMessage() {

}
