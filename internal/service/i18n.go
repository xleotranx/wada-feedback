package service

import (
	"fmt"
	"time"
)

// The two languages the product ships. English is the fallback everywhere.
type lang string

const (
	langEN lang = "en"
	langVI lang = "vi"
)

func parseLang(s string) lang {
	if s == string(langVI) {
		return langVI
	}
	return langEN
}

func validLang(s string) bool { return s == string(langEN) || s == string(langVI) }

func statusLabel(l lang, s Status) string {
	if l == langVI {
		switch s {
		case StatusPlanned:
			return "Đã lên kế hoạch"
		case StatusInProgress:
			return "Đang thực hiện"
		case StatusDone:
			return "Hoàn thành"
		case StatusDeclined:
			return "Từ chối"
		}
		return "Đang mở"
	}
	switch s {
	case StatusPlanned:
		return "Planned"
	case StatusInProgress:
		return "In progress"
	case StatusDone:
		return "Done"
	case StatusDeclined:
		return "Declined"
	}
	return "Open"
}

// signInEmail is the magic-link email copy in the language the link was requested in.
func signInEmail(l lang, site, link string) (subject, body string) {
	minutes := int(LoginTokenTTL / time.Minute)
	if l == langVI {
		return "Liên kết đăng nhập cho " + site,
			fmt.Sprintf("Xin chào!\n\nNhấn liên kết dưới đây để đăng nhập vào %s:\n\n%s\n\n"+
				"Liên kết chỉ dùng được một lần và hết hạn sau %d phút.\n"+
				"Nếu bạn không yêu cầu, hãy bỏ qua email này.\n", site, link, minutes)
	}
	return "Your sign-in link for " + site,
		fmt.Sprintf("Hi!\n\nClick the link below to sign in to %s:\n\n%s\n\n"+
			"The link works once and expires in %d minutes.\n"+
			"If you didn't ask for it, you can safely ignore this email.\n", site, link, minutes)
}

// statusEmail is the status-change notification in each recipient's own language.
func statusEmail(l lang, site, title string, status Status, response, link, unsubscribe string) (subject, body string) {
	label := statusLabel(l, status)
	if l == langVI {
		subject = fmt.Sprintf("Cập nhật: \"%s\" hiện là %s", title, label)
		body = fmt.Sprintf("Tin vui: có cập nhật cho một ý tưởng bạn quan tâm.\n\n"+
			"\"%s\" hiện là: %s\n", title, label)
		if response != "" {
			body += fmt.Sprintf("\nNhóm %s cho biết:\n\n%s\n", site, response)
		}
		body += fmt.Sprintf("\nXem ý tưởng: %s\n", link)
		body += fmt.Sprintf("\nKhông muốn nhận email này? Huỷ đăng ký: %s\n", unsubscribe)
		return
	}
	subject = fmt.Sprintf("Update: \"%s\" is now %s", title, label)
	body = fmt.Sprintf("Good news: there's an update on an idea you care about.\n\n"+
		"\"%s\" is now: %s\n", title, label)
	if response != "" {
		body += fmt.Sprintf("\nThe %s team says:\n\n%s\n", site, response)
	}
	body += fmt.Sprintf("\nSee the idea: %s\n", link)
	body += fmt.Sprintf("\nDon't want these emails? Unsubscribe: %s\n", unsubscribe)
	return
}
