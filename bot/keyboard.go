package bot

import (
	"fmt"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func replyKeyboard(userID int64) tgbotapi.InlineKeyboardMarkup {
	callbackData := fmt.Sprintf("reply:%d", userID)

	button := tgbotapi.NewInlineKeyboardButtonData(
		"✉️ پاسخ به این پیام",
		callbackData,
	)

	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(button),
	)
}