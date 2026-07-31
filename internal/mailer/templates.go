package mailer

import "fmt"

func VerifyEmailHTML(appBaseURL, token string) string {
	link := fmt.Sprintf("%s/api/v1/auth/verify-email?token=%s", appBaseURL, token)
	return fmt.Sprintf("<p>请点击以下链接验证邮箱:</p><p><a href=\"%s\">%s</a></p>", link, link)
}

func ResetPasswordHTML(appBaseURL, token string) string {
	link := fmt.Sprintf("%s/api/v1/auth/reset-password?token=%s", appBaseURL, token)
	return fmt.Sprintf("<p>请点击以下链接重置密码(30 分钟内有效):</p><p><a href=\"%s\">%s</a></p>", link, link)
}
