package forum

import (
	"time"

	"bbs/internal/attachment"
	"bbs/internal/poll"
	"bbs/internal/resource"
)

type BoardDTO struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Icon        string    `json:"icon"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
}

type AuthorDTO struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type ThreadDTO struct {
	ID            int64     `json:"id"`
	Board         BoardDTO  `json:"board"`
	Author        AuthorDTO `json:"author"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	Status        string    `json:"status"`
	IsSticky      bool      `json:"is_sticky"`
	IsEssence     bool      `json:"is_essence"`
	ViewCount     int64     `json:"view_count"`
	ReplyCount    int       `json:"reply_count"`
	LikeCount     int       `json:"like_count"`
	IsLiked       bool      `json:"is_liked"`
	IsFavorited   bool      `json:"is_favorited"`
	LastRepliedAt time.Time `json:"last_replied_at"`
	LastReplierID *int64    `json:"last_replier_id"`
	CreatedAt     time.Time `json:"created_at"`
	Attachments   []attachment.AttachmentDTO `json:"attachments"`
	Poll          *poll.PollDTO `json:"poll,omitempty"`
	Resource      *resource.ResourceDTO `json:"resource,omitempty"`
}

type PostDTO struct {
	ID        int64     `json:"id"`
	ThreadID  int64     `json:"thread_id"`
	Author    AuthorDTO `json:"author"`
	ParentID  *int64    `json:"parent_id"`
	Content   string    `json:"content"`
	LikeCount int       `json:"like_count"`
	CreatedAt time.Time `json:"created_at"`
	Attachments []attachment.AttachmentDTO `json:"attachments"`
}

type CreateThreadParams struct {
	BoardSlug     string
	AuthorID      int64
	Title         string
	Content       string
	AttachmentIDs []int64
	Resource      *resource.ResourceInput
}

type CreatePollParams struct {
	BoardSlug string
	AuthorID  int64
	Title     string
	Content   string
	Options   []string
}

type ThreadQuery struct {
	BoardSlug string
	Sort      string
	Page      int
	PageSize  int
	UserID    int64
}

type PageResult[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

type CreatePostParams struct {
	ThreadID      int64
	AuthorID      int64
	ParentID      int64
	Content       string
	AttachmentIDs []int64
}

type CreateBoardParams struct {
	Name        string
	Slug        string
	Description string
	Icon        string
	SortOrder   int
	IsVisible   bool
}

type UpdateBoardParams struct {
	Name        *string
	Slug        *string
	Description *string
	Icon        *string
	SortOrder   *int
	IsVisible   *bool
}
