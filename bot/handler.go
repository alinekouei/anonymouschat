
package bot

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type Handler struct {
	BotAPI  *tgbotapi.BotAPI
	AdminID int64

	mu           sync.Mutex
	replyTargets map[int]int64
}

func NewHandler(botAPI *tgbotapi.BotAPI, adminID int64) *Handler {
	return &Handler{
		BotAPI:       botAPI,
		AdminID:      adminID,
		replyTargets: make(map[int]int64),
	}
}

func (h *Handler) HandleUpdate(update tgbotapi.Update) {
	if update.CallbackQuery != nil {
		h.handleCallback(update.CallbackQuery)
		return
	}

	if update.Message == nil {
		return
	}

	message := update.Message

	if message.From == nil {
		return
	}

	if message.From.ID == h.AdminID {
		h.handleAdminMessage(message)
		return
	}

	h.handleUserMessage(message)
}


func (h *Handler) handleUserMessage(message *tgbotapi.Message) {
	if message.IsCommand() {
		switch message.Command() {
		case "start":
			text := `سلام کاربر عزیز 👋

به ربات ارتباط ناشناس خوش آمدید.

از طریق این ربات می‌توانید پیام‌ها، پیشنهادها و انتقادات خود را برای علی ارسال کنید.

📩 کافی است پیام خود را همین‌جا ارسال کنید تا به علی  منتقل شود و پاسخ ایشان نیز از طریق همین ربات به شما بازگردانده شود.

🔒 توجه مهم:
بعد از  استارت ربات مثل چت معمولی میباشد 

از همراهی شما سپاسگزاریم 🌹`

			h.sendText(message.Chat.ID, text)

			username := "ندارد"
			if message.From.UserName != "" {
				username = "@" + message.From.UserName
			}

			fullName := strings.TrimSpace(
				message.From.FirstName + " " + message.From.LastName,
			)

			adminText := fmt.Sprintf(
				"🆕 یک کاربر ربات را استارت کرد.\n\n👤 نام: %s\n🔹 Username: %s\n🆔 Telegram ID: %d",
				fullName,
				username,
				message.From.ID,
			)

			h.sendText(h.AdminID, adminText)

		default:
			h.sendText(
				message.Chat.ID,
				"برای ارتباط با مدیر، پیام خود را ارسال کنید.",
			)
		}
		return
	}

	if message.Text == "" {
		h.sendText(
			message.Chat.ID,
			"فعلاً فقط پیام متنی قابل ارسال است.",
		)
		return
	}

	if len([]rune(message.Text)) > 3500 {
		h.sendText(
			message.Chat.ID,
			"پیام شما بیش از حد طولانی است. لطفاً کوتاه‌تر ارسال کنید.",
		)
		return
	}

	err := sendUserMessageToAdmin(h.BotAPI, h.AdminID, message)
	if err != nil {
		h.sendText(
			message.Chat.ID,
			"ارسال پیام با مشکل مواجه شد. لطفاً دوباره تلاش کنید.",
		)
		return
	}

	h.sendText(
		message.Chat.ID,
		"✅ پیام شما با موفقیت برای علی ارسال شد.",
	)
}

func (h *Handler) handleCallback(query *tgbotapi.CallbackQuery) {
	if query.From == nil || query.From.ID != h.AdminID {
		h.answerCallback(query.ID, "شما اجازه انجام این کار را ندارید.")
		return
	}

	if query.Message == nil || query.Message.Chat.ID != h.AdminID {
		h.answerCallback(query.ID, "این عملیات فقط در گفت‌وگوی خصوصی مدیر قابل انجام است.")
		return
	}

	const prefix = "reply:"
	if !strings.HasPrefix(query.Data, prefix) {
		h.answerCallback(query.ID, "درخواست نامعتبر است.")
		return
	}

	userID, err := strconv.ParseInt(
		strings.TrimPrefix(query.Data, prefix),
		10,
		64,
	)
	if err != nil || userID <= 0 {
		h.answerCallback(query.ID, "آیدی کاربر نامعتبر است.")
		return
	}

	prompt := tgbotapi.NewMessage(
		h.AdminID,
		fmt.Sprintf(
			"✍️ پاسخ خود را در جواب همین پیام بنویسید.\nشناسه کاربر: %d\n\nبرای لغو، روی همین پیام ریپلای کنید و /cancel بفرستید.",
			userID,
		),
	)

	// قفل قبل از ارسال گرفته می‌شود تا شناسه پیام
	// قبل از پردازش پاسخ احتمالی مدیر ثبت شده باشد.
	h.mu.Lock()
	sentMessage, sendErr := h.BotAPI.Send(prompt)

	if sendErr == nil {
		h.replyTargets[sentMessage.MessageID] = userID
	}
	h.mu.Unlock()

	if sendErr != nil {
		h.answerCallback(query.ID, "ساخت پیام پاسخ ناموفق بود.")
		return
	}

	h.answerCallback(query.ID, "پیام پاسخ ساخته شد؛ روی همان پیام ریپلای کنید.")
}

func (h *Handler) handleAdminMessage(message *tgbotapi.Message) {
	if message.IsCommand() && message.Command() == "start" {
		h.sendText(
			h.AdminID,
			"سلام مدیر عزیز 👋\n\nپیام کاربران را دریافت می‌کنید. برای پاسخ، دکمه زیر هر پیام را بزنید و به پیام راهنمای ساخته‌شده ریپلای کنید.",
		)
		return
	}

	if message.IsCommand() && message.Command() == "cancel" {
		if message.ReplyToMessage == nil {
			h.sendText(
				h.AdminID,
				"برای لغو، باید روی پیام راهنمای پاسخ ریپلای کنید و /cancel بفرستید.",
			)
			return
		}

		promptID := message.ReplyToMessage.MessageID

		h.mu.Lock()
		_, exists := h.replyTargets[promptID]
		if exists {
			delete(h.replyTargets, promptID)
		}
		h.mu.Unlock()

		if exists {
			h.sendText(h.AdminID, "درخواست پاسخ لغو شد.")
		} else {
			h.sendText(h.AdminID, "درخواستی برای لغو پیدا نشد.")
		}
		return
	}

	if message.ReplyToMessage == nil {
		h.sendText(
			h.AdminID,
			"برای پاسخ به کاربر، روی پیام راهنمای مربوط به همان کاربر ریپلای کنید.",
		)
		return
	}

	promptID := message.ReplyToMessage.MessageID

	h.mu.Lock()
	userID, exists := h.replyTargets[promptID]
	h.mu.Unlock()

	if !exists {
		h.sendText(
			h.AdminID,
			"برای این پیام، درخواست پاسخ معتبری پیدا نشد. دوباره دکمه پاسخ زیر پیام کاربر را بزنید.",
		)
		return
	}

	if message.Text == "" {
		h.sendText(h.AdminID, "فعلاً فقط پاسخ متنی پشتیبانی می‌شود.")
		return
	}

	if len([]rune(message.Text)) > 3500 {
		h.sendText(h.AdminID, "متن پاسخ بیش از حد طولانی است.")
		return
	}

	err := sendAdminReply(h.BotAPI, userID, message.Text)
	if err != nil {
		h.sendText(h.AdminID, "ارسال پاسخ به کاربر ناموفق بود. دوباره تلاش کنید.")
		return
	}

	// فقط پس از ارسال موفق، درخواست از حافظه حذف می‌شود.
	h.mu.Lock()
	delete(h.replyTargets, promptID)
	h.mu.Unlock()

	h.sendText(h.AdminID, "✅ پاسخ برای کاربر ارسال شد.")
}

func (h *Handler) sendText(chatID int64, text string) {
	message := tgbotapi.NewMessage(chatID, text)
	_, _ = h.BotAPI.Send(message)
}

func (h *Handler) answerCallback(callbackID string, text string) {
	callback := tgbotapi.NewCallback(callbackID, text)
	_, _ = h.BotAPI.Request(callback)
}
