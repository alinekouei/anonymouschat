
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
	phoneVerified map[int64]bool
}

func NewHandler(botAPI *tgbotapi.BotAPI, adminID int64) *Handler {
	return &Handler{
		BotAPI:        botAPI,
		AdminID:       adminID,
		replyTargets:  make(map[int]int64),
		phoneVerified: make(map[int64]bool),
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

// ============================================================
// Phone Request Keyboard
// ============================================================

func phoneRequestKeyboard() tgbotapi.ReplyKeyboardMarkup {
	button := tgbotapi.NewKeyboardButtonContact(
		"📱 اشتراک‌گذاری شماره تلفن",
	)

	return tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(button),
	)
}

// ============================================================
// User Profile
// ============================================================

func (h *Handler) sendUserProfileToAdmin(user *tgbotapi.User) {
	if user == nil {
		return
	}

	username := "ندارد"
	if user.UserName != "" {
		username = "@" + user.UserName
	}

	fullName := strings.TrimSpace(
		user.FirstName + " " + user.LastName,
	)

	if fullName == "" {
		fullName = "ثبت نشده"
	}

	language := user.LanguageCode
	if language == "" {
		language = "نامشخص"
	}

	caption := fmt.Sprintf(
		"👤 اطلاعات کاربر\n\n"+
			"نام: %s\n"+
			"Username: %s\n"+
			"🆔 Telegram ID: %d\n"+
			"🌐 زبان تلگرام: %s",
		fullName,
		username,
		user.ID,
		language,
	)

	photos, err := h.BotAPI.GetUserProfilePhotos(
		tgbotapi.UserProfilePhotosConfig{
			UserID: user.ID,
			Limit:  1,
		},
	)

	if err != nil || photos.TotalCount == 0 || len(photos.Photos) == 0 {
		h.sendText(
			h.AdminID,
			caption+"\n\n🖼 عکس پروفایل قابل دریافت نبود.",
		)
		return
	}

	userPhotos := photos.Photos[0]
	if len(userPhotos) == 0 {
		h.sendText(
			h.AdminID,
			caption+"\n\n🖼 عکس پروفایل قابل دریافت نبود.",
		)
		return
	}

	largestPhoto := userPhotos[len(userPhotos)-1]

	photo := tgbotapi.NewPhoto(
		h.AdminID,
		tgbotapi.FileID(largestPhoto.FileID),
	)
	photo.Caption = caption

	_, sendErr := h.BotAPI.Send(photo)
	if sendErr != nil {
		h.sendText(h.AdminID, caption)
	}
}

// ============================================================
// User Messages
// ============================================================

func (h *Handler) handleUserMessage(message *tgbotapi.Message) {

	// ارسال اطلاعات و عکس پروفایل برای مدیر
	h.sendUserProfileToAdmin(message.From)

	// شروع ربات
	if message.IsCommand() && message.Command() == "start" {

		h.mu.Lock()
		h.phoneVerified[message.From.ID] = false
		h.mu.Unlock()

		text := `سلام کاربر عزیز 👋

به ربات چت ناشناس خوش آمدید.

برای استفاده از ربات، ابتدا لطفاً شماره تلفن خود را با استفاده از دکمه زیر به اشتراک بگذارید.

🔒 شماره تلفن شما برای مدیر ربات ارسال می‌شود و برای ارتباط از طریق این ربات استفاده خواهد شد.`

		msg := tgbotapi.NewMessage(message.Chat.ID, text)
		msg.ReplyMarkup = phoneRequestKeyboard()

		_, _ = h.BotAPI.Send(msg)
		return
	}

	// بررسی ارسال شماره تلفن
	if message.Contact != nil {

		// فقط شماره متعلق به خود کاربر پذیرفته می‌شود
		if message.Contact.UserID == 0 ||
			message.Contact.UserID != message.From.ID {

			h.sendText(
				message.Chat.ID,
				"❌ لطفاً فقط شماره تلفن خودتان را با دکمه ربات ارسال کنید.",
			)
			return
		}

		phone := message.Contact.PhoneNumber

		fullName := strings.TrimSpace(
			message.From.FirstName + " " + message.From.LastName,
		)

		username := "ندارد"
		if message.From.UserName != "" {
			username = "@" + message.From.UserName
		}

		adminText := fmt.Sprintf(
			"📱 شماره تلفن کاربر دریافت شد.\n\n"+
				"👤 نام: %s\n"+
				"Username: %s\n"+
				"🆔 Telegram ID: %d\n"+
				"☎️ شماره تلفن: %s",
			fullName,
			username,
			message.From.ID,
			phone,
		)

		_, err := h.BotAPI.Send(
			tgbotapi.NewMessage(h.AdminID, adminText),
		)

		if err != nil {
			h.sendText(
				message.Chat.ID,
				"❌ ثبت شماره با مشکل مواجه شد. لطفاً دوباره تلاش کنید.",
			)
			return
		}

		h.mu.Lock()
		h.phoneVerified[message.From.ID] = true
		h.mu.Unlock()

		successMessage := tgbotapi.NewMessage(
			message.Chat.ID,
			"✅ شماره تلفن شما با موفقیت ثبت شد.\n\n"+
				"حالا می‌توانید پیام‌ها، پیشنهادها و انتقادات خود را برای مدیر ارسال کنید.",
		)

		successMessage.ReplyMarkup = tgbotapi.ReplyKeyboardRemove{
			RemoveKeyboard: true,
		}

		_, _ = h.BotAPI.Send(successMessage)
		return
	}

	// بررسی اینکه کاربر قبلاً شماره خود را ثبت کرده است یا نه
	h.mu.Lock()
	verified := h.phoneVerified[message.From.ID]
	h.mu.Unlock()

	if !verified {
		h.sendText(
			message.Chat.ID,
			"برای استفاده از ربات، ابتدا شماره تلفن خود را با زدن دکمه زیر ارسال کنید.",
		)

		msg := tgbotapi.NewMessage(
			message.Chat.ID,
			"📱 لطفاً شماره تلفن خود را به اشتراک بگذارید.",
		)
		msg.ReplyMarkup = phoneRequestKeyboard()
		_, _ = h.BotAPI.Send(msg)
		return
	}

	// دستورات دیگر
	if message.IsCommand() {
		h.sendText(
			message.Chat.ID,
			"برای ارتباط با مدیر، پیام خود را ارسال کنید.",
		)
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

// ============================================================
// Admin Callback
// ============================================================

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

// ============================================================
// Admin Messages
// ============================================================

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

	h.mu.Lock()
	delete(h.replyTargets, promptID)
	h.mu.Unlock()

	h.sendText(h.AdminID, "✅ پاسخ برای کاربر ارسال شد.")
}

// ============================================================
// Helpers
// ============================================================

func (h *Handler) sendText(chatID int64, text string) {
	message := tgbotapi.NewMessage(chatID, text)
	_, _ = h.BotAPI.Send(message)
}

func (h *Handler) answerCallback(callbackID string, text string) {
	callback := tgbotapi.NewCallback(callbackID, text)
	_, _ = h.BotAPI.Request(callback)
}
