package message

import (
	"context"
	"sort"
	"strings"

	"bbs/internal/model"
)

type Service struct{ repo *Repo }

func NewService(repo *Repo) *Service { return &Service{repo: repo} }

func (s *Service) Send(ctx context.Context, senderID, recipientID int64, content string) (*model.Message, error) {
	content = strings.TrimSpace(content)
	if len([]rune(content)) < 1 || len([]rune(content)) > 5000 {
		return nil, NewMsgError("content_invalid", "私信内容需为 1-5000 字")
	}
	if senderID == recipientID {
		return nil, NewMsgError("self_message", "不能给自己发私信")
	}
	m := &model.Message{SenderID: senderID, RecipientID: recipientID, Content: content}
	if err := s.repo.Create(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Service) Conversation(ctx context.Context, userID, otherID int64, page, pageSize int) ([]model.Message, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	return s.repo.Conversation(userID, otherID, page, pageSize)
}

func (s *Service) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	return s.repo.CountUnread(userID)
}

func (s *Service) MarkRead(ctx context.Context, id, userID int64) error {
	return s.repo.MarkRead(id, userID)
}

func (s *Service) DeleteConversation(ctx context.Context, userID, otherID int64) error {
	if otherID <= 0 {
		return NewMsgError("invalid_id", "用户 ID 无效")
	}
	return s.repo.DeleteConversation(userID, otherID)
}

type ConversationDTO struct {
	OtherID     int64  `json:"other_id"`
	LastContent string `json:"last_content"`
	LastAt      string `json:"last_at"`
	Unread      int    `json:"unread"`
}

func (s *Service) Conversations(ctx context.Context, userID int64, page, pageSize int) ([]ConversationDTO, error) {
	_ = page
	_ = pageSize
	items, err := s.repo.Recent(userID, 200)
	if err != nil {
		return nil, err
	}
	byOther := map[int64][]model.Message{}
	for _, m := range items {
		other := m.SenderID
		if other == userID {
			other = m.RecipientID
		}
		byOther[other] = append(byOther[other], m)
	}
	out := make([]ConversationDTO, 0, len(byOther))
	for other, msgs := range byOther {
		last := msgs[0]
		unread := 0
		for _, m := range msgs {
			if m.RecipientID == userID && !m.IsRead {
				unread++
			}
		}
		out = append(out, ConversationDTO{
			OtherID: other, LastContent: last.Content,
			LastAt: last.CreatedAt.Format("2006-01-02T15:04:05Z07:00"), Unread: unread,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAt > out[j].LastAt })
	return out, nil
}
