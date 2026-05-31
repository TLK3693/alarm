package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

/*
   1. Инициализировать бота
   2. Получить данные из каналов (GET METHOD)
   3. Сохранить их в текстовом формате (Можно ли сохранить только div = "tgme_widget_message_text js-message_text"?) 
        или сразу переслать даныне чтобы не занимать данные на диске
   *4. Открыть файл (defer.Close(datefile))
    5. Найти по ключевому списку и переслать тело сообщения 
    6. Сделать повторный запрос (или использовать http2 что не делать новое соединение) и повторить с шага номер 2
*/

var keywords = [8]string{
        "Дебальцево",
        "Углегорск",
        "Горловка",
        "Ростов",
        "Ростов-на-Дону",
        "Краснодар",
        "Новая Адыгея",
        "Светлодарск",
    }


const   allowedChannels = [4]string{
        // Общее 
        "https://t.me/s/lpr1_treugolnik",
        "https://t.me/kupolrussia",
        // Ростов-на-Дону
        "https://t.me/s/lpr1_Rostov_alarm",
        // Краснодар
        "https://t.me/s/lpr1_Krasnodar_alarm?before=12545",
        // Горловка
        //"https://t.me/s/gorlovka",
    }

const   subscribers = [10]int{
        851697504,
    }

func main() {
    bot, _ := tgbotapi.NewBotAPI("")
    if err != nil {
       fmt.Fprintln(os.Stderr, err)
    }

    bot.Debug = true
    updateConfig := tgbotapi.NewUpdate(0)
    updates := bot.GetUpdatesChan(updateConfig)
    

    connectToAllowedChannels :=  


    dateFromRequest := 

    datefile :=


    compaliedMessage := 


    for update := range updates {
    
    }

}
