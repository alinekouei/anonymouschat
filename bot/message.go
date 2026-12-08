package bot

import (
	"fmt"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func sendUserMessageToAdmin(
	botAPI *tgbotapi.BotAPI,
	adminID int64,
	message *tgbotapi.Message,
) error {

	username := "ندارد"
	if message.From.UserName != "" {
		username = "@" + message.From.UserName
	}

	firstName := message.From.FirstName
	lastName := message.From.LastName

	fullName := strings.TrimSpace(firstName + " " + lastName)
	if fullName == "" {
		fullName = "ثبت نشده"
	}

	text := fmt.Sprintf(
		"📩 پیام جدید\n\n👤 نام: %s\n🔹 Username: %s\n🆔 Telegram ID: %d\n\n💬 پیام:\n%s",
		fullName,
		username,
		message.From.ID,
		message.Text,
	)

	adminMessage := tgbotapi.NewMessage(adminID, text)
	adminMessage.ReplyMarkup = replyKeyboard(message.From.ID)

	_, err := botAPI.Send(adminMessage)
	return err
}

func sendAdminReply(
	botAPI *tgbotapi.BotAPI,
	userID int64,
	text string,
) error {

	message := tgbotapi.NewMessage(
		userID,
		"📨 پاسخ مدیر:\n\n"+text,
	)

	_, err := botAPI.Send(message)
	return err
}