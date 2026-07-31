package message

import "bbs/internal/response"

func NewMsgError(code, msg string) error {
	return response.NewError(code, msg, 400)
}
