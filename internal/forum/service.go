package forum

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"gorm.io/gorm"

	"bbs/internal/attachment"
	"bbs/internal/model"
	"bbs/internal/points"
	"bbs/internal/poll"
	"bbs/internal/resource"
	"bbs/internal/response"
	"bbs/internal/task"
	"bbs/internal/validation"
	"bbs/pkg/filter"
)

type Service struct {
	repo        *Repo
	task        *asynq.Client
	filter      *filter.Machine
	attachments *attachment.Service
	points      *points.Service
	polls       *poll.Service
	resources   *resource.Service
}

func NewService(repo *Repo, deps ...any) *Service {
	s := &Service{repo: repo}
	for _, dep := range deps {
		switch v := dep.(type) {
		case *asynq.Client:
			s.task = v
		case *attachment.Service:
			s.attachments = v
		case *points.Service:
			s.points = v
		case *poll.Service:
			s.polls = v
		case *resource.Service:
			s.resources = v
		}
	}
	return s
}

func NewServiceWithFilter(repo *Repo, taskClient *asynq.Client, f *filter.Machine) *Service {
	return &Service{repo: repo, task: taskClient, filter: f}
}

func firstAttachmentIDs(v ...[]int64) []int64 {
	if len(v) == 0 {
		return nil
	}
	return v[0]
}

var mentionRegexp = regexp.MustCompile(`@([a-zA-Z0-9_]{3,20})`)

func (s *Service) enqueueNotification(recipientID, actorID int64, typ, refType string, refID int64) {
	if s.task == nil || recipientID == actorID {
		return
	}
	_ = task.EnqueueCreateNotification(s.task, task.CreateNotificationPayload{
		RecipientID: recipientID, ActorID: actorID,
		Type: typ, RefType: refType, RefID: refID,
	})
}

func toAuthorDTO(u *model.User) AuthorDTO {
	if u == nil {
		return AuthorDTO{}
	}
	return AuthorDTO{ID: u.ID, Username: u.Username, AvatarURL: u.AvatarURL}
}

func toBoardDTO(b *model.Board) BoardDTO {
	return BoardDTO{
		ID: b.ID, Name: b.Name, Slug: b.Slug, Description: b.Description,
		Icon: b.Icon, SortOrder: b.SortOrder, CreatedAt: b.CreatedAt,
	}
}

func ThreadToDTO(t *model.Thread, liked, favorited bool) ThreadDTO {
	return ThreadDTO{
		ID: t.ID, Board: toBoardDTO(t.Board), Author: toAuthorDTO(t.Author),
		Title: t.Title, Content: t.Content, Status: t.Status,
		IsSticky: t.IsSticky, IsEssence: t.IsEssence,
		ViewCount: t.ViewCount, ReplyCount: t.ReplyCount, LikeCount: t.LikeCount,
		IsLiked: liked, IsFavorited: favorited,
		LastRepliedAt: t.LastRepliedAt, LastReplierID: t.LastReplierID, CreatedAt: t.CreatedAt,
	}
}

func (s *Service) ListBoards() ([]BoardDTO, error) {
	boards, err := s.repo.ListBoards()
	if err != nil {
		return nil, err
	}
	out := make([]BoardDTO, 0, len(boards))
	for i := range boards {
		out = append(out, toBoardDTO(&boards[i]))
	}
	return out, nil
}

func (s *Service) BoardBySlug(slug string) (*BoardDTO, error) {
	b, err := s.repo.FindBoardBySlug(slug)
	if err == ErrNotFound {
		return nil, response.NewError("board_not_found", "版块不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	dto := toBoardDTO(b)
	return &dto, nil
}

func (s *Service) CreateThread(ctx context.Context, p CreateThreadParams) (*ThreadDTO, error) {
	board, err := s.repo.FindBoardBySlug(p.BoardSlug)
	if err == ErrNotFound {
		return nil, response.NewError("board_not_found", "版块不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if !board.IsVisible {
		return nil, response.NewError("board_hidden", "版块不可用", 404)
	}
	title := strings.TrimSpace(p.Title)
	content := strings.TrimSpace(p.Content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	if matched := s.checkSensitive(content); len(matched) > 0 {
		return nil, response.NewError("content_blocked", "内容包含违规词:"+matched[0], 400)
	}
	t := &model.Thread{
		BoardID: board.ID, AuthorID: p.AuthorID, Title: title, Content: content,
		Status: "normal", LastRepliedAt: time.Now(),
	}
	ids := p.AttachmentIDs
	needsTx := (s.attachments != nil && len(ids) > 0) || (s.resources != nil && p.Resource != nil)
	if needsTx {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(t).Error; err != nil {
				return err
			}
			if len(ids) > 0 && s.attachments != nil {
				if err := s.attachments.BindTx(tx, ids, p.AuthorID, "thread", t.ID); err != nil {
					return err
				}
			}
			if p.Resource != nil && s.resources != nil {
				if p.Resource.Type == "file" && p.Resource.FileAttachmentID != nil && s.attachments != nil {
					if err := s.attachments.BindTx(tx, []int64{*p.Resource.FileAttachmentID}, p.AuthorID, "resource", t.ID); err != nil {
						return err
					}
				}
				if err := s.resources.SaveTx(tx, t.ID, p.Resource); err != nil {
					return err
				}
			}
			if s.points != nil {
				if err := s.points.AwardTx(tx, p.AuthorID, "thread_create", "thread", t.ID); err != nil {
					return err
				}
			}
			return nil
		})
	} else {
		err = s.repo.CreateThread(t)
		if err == nil && s.points != nil {
			err = s.points.Award(ctx, p.AuthorID, "thread_create", "thread", t.ID)
		}
	}
	if err != nil {
		return nil, err
	}
	thread, err := s.repo.FindThreadByID(t.ID)
	if err != nil {
		return nil, err
	}
	dto := ThreadToDTO(thread, false, false)
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{t.ID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[t.ID]
	}
	if s.resources != nil {
		if r, err := s.resources.DTO(ctx, t.ID, p.AuthorID, true); err == nil {
			dto.Resource = r
		}
	}
	return &dto, nil
}

func (s *Service) CreatePollThread(ctx context.Context, p CreatePollParams) (*ThreadDTO, error) {
	if len(p.Options) < 2 || len(p.Options) > 10 {
		return nil, response.NewError("poll_invalid", "投票选项需为 2-10 个", 400)
	}
	for i := range p.Options {
		p.Options[i] = strings.TrimSpace(p.Options[i])
		if p.Options[i] == "" || len([]rune(p.Options[i])) > 255 {
			return nil, response.NewError("poll_invalid", "投票选项内容无效", 400)
		}
	}
	board, err := s.repo.FindBoardBySlug(p.BoardSlug)
	if err == ErrNotFound {
		return nil, response.NewError("board_not_found", "版块不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(p.Title)
	content := strings.TrimSpace(p.Content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	t := &model.Thread{
		BoardID: board.ID, AuthorID: p.AuthorID, Title: title, Content: content,
		Status: "normal", ThreadType: "poll", LastRepliedAt: time.Now(),
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		return s.polls.CreateTx(tx, t.ID, p.Options)
	})
	if err != nil {
		return nil, err
	}
	thread, err := s.repo.FindThreadByID(t.ID)
	if err != nil {
		return nil, err
	}
	dto := ThreadToDTO(thread, false, false)
	if s.polls != nil {
		pollDTO, err := s.polls.SummaryByThread(ctx, t.ID, p.AuthorID)
		if err == nil {
			dto.Poll = pollDTO
		}
	}
	return &dto, nil
}

func (s *Service) ListThreads(ctx context.Context, q ThreadQuery) ([]ThreadDTO, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 || q.PageSize > 50 {
		q.PageSize = 20
	}
	if q.Sort == "" {
		q.Sort = "latest"
	}
	threads, total, err := s.repo.ListThreads(ThreadFilter{
		BoardSlug: q.BoardSlug, Sort: q.Sort, Page: q.Page, PageSize: q.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	ids := threadIDs(threads)
	likedMap, err := s.repo.BatchLiked(q.UserID, "thread", ids)
	if err != nil {
		return nil, 0, err
	}
	favMap, err := s.repo.BatchFavorited(q.UserID, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ThreadDTO, 0, len(threads))
	for i := range threads {
		id := threads[i].ID
		out = append(out, ThreadToDTO(&threads[i], likedMap[id], favMap[id]))
	}
	return out, total, nil
}

func (s *Service) ThreadDetail(ctx context.Context, id, userID int64) (*ThreadDTO, error) {
	thread, err := s.repo.FindThreadByID(id)
	if err == ErrNotFound {
		return nil, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if thread.Status != "normal" {
		return nil, response.NewError("thread_hidden", "帖子不存在", 404)
	}
	if err := s.repo.IncrementView(id); err != nil {
		return nil, err
	}
	liked, _ := s.repo.LikeExists(userID, "thread", id)
	favorited, _ := s.repo.FavoriteExists(userID, id)
	dto := ThreadToDTO(thread, liked, favorited)
	dto.ViewCount++
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{id})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[id]
	}
	if thread.ThreadType == "poll" && s.polls != nil {
		pollDTO, err := s.polls.SummaryByThread(ctx, id, userID)
		if err == nil {
			dto.Poll = pollDTO
		}
	}
	if s.resources != nil {
		if r, err := s.resources.DTO(ctx, id, userID, thread.AuthorID == userID); err == nil {
			dto.Resource = r
		}
	}
	return &dto, nil
}

func (s *Service) UpdateThread(ctx context.Context, id, userID int64, title, content string, attachmentIDs ...[]int64) (*ThreadDTO, error) {
	thread, err := s.repo.FindThreadByID(id)
	if err == ErrNotFound {
		return nil, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if thread.AuthorID != userID {
		return nil, response.NewError("forbidden", "只能编辑自己的帖子", 403)
	}
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	ids := firstAttachmentIDs(attachmentIDs...)
	if s.attachments != nil {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := s.repo.UpdateThreadContentTx(tx, id, title, content); err != nil {
				return err
			}
			if err := s.attachments.UnbindTargetTx(tx, "thread", id); err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, userID, "thread", id)
		})
	} else {
		err = s.repo.UpdateThreadContent(id, title, content)
	}
	if err != nil {
		return nil, err
	}
	thread.Title, thread.Content = title, content
	dto := ThreadToDTO(thread, false, false)
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{id})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[id]
	}
	return &dto, nil
}

func (s *Service) UpdateThreadWithResource(ctx context.Context, id, userID int64, title, content string, attachmentIDs []int64, res *resource.ResourceInput, resourceSet bool) (*ThreadDTO, error) {
	thread, err := s.repo.FindThreadByID(id)
	if err == ErrNotFound {
		return nil, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if thread.AuthorID != userID {
		return nil, response.NewError("forbidden", "只能编辑自己的帖子", 403)
	}
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if len([]rune(title)) < 3 || len([]rune(title)) > 100 {
		return nil, response.NewError("title_invalid", "标题需为 3-100 字", 400)
	}
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateThreadContentTx(tx, id, title, content); err != nil {
			return err
		}
		if s.attachments != nil {
			if err := s.attachments.UnbindTargetTx(tx, "thread", id); err != nil {
				return err
			}
			if err := s.attachments.BindTx(tx, attachmentIDs, userID, "thread", id); err != nil {
				return err
			}
		}
		if s.resources != nil && resourceSet {
			if s.attachments != nil {
				_ = s.attachments.UnbindTargetTx(tx, "resource", id)
			}
			if res == nil {
				return s.resources.DeleteTx(tx, id)
			}
			if res.Type == "file" && res.FileAttachmentID != nil && s.attachments != nil {
				if err := s.attachments.BindTx(tx, []int64{*res.FileAttachmentID}, userID, "resource", id); err != nil {
					return err
				}
			}
			return s.resources.SaveTx(tx, id, res)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.FindThreadByID(id)
	if err != nil {
		return nil, err
	}
	dto := ThreadToDTO(updated, false, false)
	if s.resources != nil {
		if r, err := s.resources.DTO(ctx, id, userID, true); err == nil {
			dto.Resource = r
		}
	}
	return &dto, nil
}

func (s *Service) DeleteThread(ctx context.Context, id, userID int64) error {
	thread, err := s.repo.FindThreadByID(id)
	if err == ErrNotFound {
		return response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return err
	}
	if thread.AuthorID != userID {
		return response.NewError("forbidden", "只能删除自己的帖子", 403)
	}
	if err := s.repo.SoftDeleteThread(id); err != nil {
		return err
	}
	return s.CleanupThread(ctx, id)
}

func (s *Service) CleanupThread(ctx context.Context, threadID int64) error {
	return s.repo.Transaction(func(tx *gorm.DB) error {
		if s.polls != nil {
			if err := s.polls.DeleteByThreadTx(tx, threadID); err != nil {
				return err
			}
		}
		if s.resources != nil {
			if err := s.resources.DeleteTx(tx, threadID); err != nil {
				return err
			}
		}
		if s.attachments != nil {
			if err := s.attachments.UnbindTargetTx(tx, "thread", threadID); err != nil {
				return err
			}
			if err := s.attachments.UnbindTargetTx(tx, "resource", threadID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) DeletePollThread(ctx context.Context, threadID, userID int64, role string) error {
	thread, err := s.repo.FindThreadByID(threadID)
	if err == ErrNotFound {
		return response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return err
	}
	if thread.AuthorID != userID && role != "admin" {
		return response.NewError("forbidden", "没有权限", 403)
	}
	if err := s.repo.SoftDeleteThread(threadID); err != nil {
		return err
	}
	return s.CleanupThread(ctx, threadID)
}

func (s *Service) CreatePost(ctx context.Context, threadID, authorID, parentID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error) {
	thread, err := s.repo.FindThreadByID(threadID)
	if err == ErrNotFound {
		return nil, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if thread.Status != "normal" {
		return nil, response.NewError("thread_hidden", "帖子不可回复", 404)
	}
	content = strings.TrimSpace(content)
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	if matched := s.checkSensitive(content); len(matched) > 0 {
		return nil, response.NewError("content_blocked", "内容包含违规词:"+matched[0], 400)
	}
	var parent *int64
	if parentID > 0 {
		parentPost, err := s.repo.FindPostByID(parentID)
		if err == ErrNotFound || parentPost.ThreadID != threadID {
			return nil, response.NewError("parent_invalid", "楼中楼父回复无效", 400)
		}
		if err != nil {
			return nil, err
		}
		parent = &parentID
	}
	p := &model.Post{
		ThreadID: threadID, AuthorID: authorID, ParentID: parent,
		Content: content, Status: "normal",
	}
	ids := firstAttachmentIDs(attachmentIDs...)
	if s.attachments != nil && len(ids) > 0 {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(p).Error; err != nil {
				return err
			}
			if err := s.attachments.BindTx(tx, ids, authorID, "post", p.ID); err != nil {
				return err
			}
			if s.points != nil {
				if err := s.points.AwardTx(tx, authorID, "post_create", "post", p.ID); err != nil {
					return err
				}
			}
			return nil
		})
	} else {
		err = s.repo.CreatePost(p)
		if err == nil && s.points != nil {
			err = s.points.Award(ctx, authorID, "post_create", "post", p.ID)
		}
	}
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateThreadReplyMeta(threadID, thread.ReplyCount+1, authorID); err != nil {
		return nil, err
	}
	s.enqueueNotification(thread.AuthorID, authorID, "reply", "thread", threadID)
	for _, name := range s.mentionUsers(content, authorID) {
		if user, err := s.repo.FindUserByUsername(name); err == nil && user.ID != thread.AuthorID {
			s.enqueueNotification(user.ID, authorID, "mention", "post", p.ID)
		}
	}
	created, err := s.repo.FindPostByID(p.ID)
	if err != nil {
		return nil, err
	}
	dto := toPostDTO(created)
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", []int64{p.ID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[p.ID]
	}
	return &dto, nil
}

func (s *Service) mentionUsers(content string, actorID int64) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mentionRegexp.FindAllStringSubmatch(content, -1) {
		name := m[1]
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func (s *Service) checkSensitive(content string) []string {
	if s.filter == nil {
		return nil
	}
	return s.filter.Matches(content)
}

func toPostDTO(p *model.Post) PostDTO {
	return PostDTO{
		ID: p.ID, ThreadID: p.ThreadID, Author: toAuthorDTO(p.Author),
		ParentID: p.ParentID, Content: p.Content, LikeCount: p.LikeCount, CreatedAt: p.CreatedAt,
	}
}

func (s *Service) ListPosts(ctx context.Context, threadID int64, page, pageSize int) ([]PostDTO, int64, error) {
	thread, err := s.repo.FindThreadByID(threadID)
	if err == ErrNotFound {
		return nil, 0, response.NewError("thread_not_found", "帖子不存在", 404)
	}
	if err != nil {
		return nil, 0, err
	}
	if thread.Status != "normal" {
		return nil, 0, response.NewError("thread_hidden", "帖子不存在", 404)
	}
	posts, total, err := s.repo.ListPostsByThread(threadID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]PostDTO, 0, len(posts))
	postIDs := make([]int64, 0, len(posts))
	for i := range posts {
		out = append(out, toPostDTO(&posts[i]))
		postIDs = append(postIDs, posts[i].ID)
	}
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", postIDs)
		if err != nil {
			return nil, 0, err
		}
		for i := range out {
			out[i].Attachments = byTarget[out[i].ID]
		}
	}
	return out, total, nil
}

func (s *Service) ListThreadsByAuthor(ctx context.Context, authorID, viewerID int64, page, pageSize int) ([]ThreadDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	threads, total, err := s.repo.ListThreadsByAuthor(authorID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	ids := threadIDs(threads)
	likedMap, err := s.repo.BatchLiked(viewerID, "thread", ids)
	if err != nil {
		return nil, 0, err
	}
	favMap, err := s.repo.BatchFavorited(viewerID, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ThreadDTO, 0, len(threads))
	for i := range threads {
		id := threads[i].ID
		out = append(out, ThreadToDTO(&threads[i], likedMap[id], favMap[id]))
	}
	return out, total, nil
}

func (s *Service) ListPostsByAuthor(ctx context.Context, authorID int64, page, pageSize int) ([]PostDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	posts, total, err := s.repo.ListPostsByAuthor(authorID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]PostDTO, 0, len(posts))
	for i := range posts {
		out = append(out, toPostDTO(&posts[i]))
	}
	return out, total, nil
}

func (s *Service) DeletePost(ctx context.Context, postID, userID int64) error {
	post, err := s.repo.FindPostByID(postID)
	if err == ErrNotFound {
		return response.NewError("post_not_found", "回复不存在", 404)
	}
	if err != nil {
		return err
	}
	if post.AuthorID != userID {
		return response.NewError("forbidden", "只能删除自己的回复", 403)
	}
	if err := s.repo.SoftDeletePost(postID); err != nil {
		return err
	}
	if s.attachments != nil {
		_ = s.attachments.UnbindTarget(ctx, "post", postID)
	}
	return nil
}

func (s *Service) UpdatePost(ctx context.Context, postID, userID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error) {
	post, err := s.repo.FindPostByID(postID)
	if err == ErrNotFound {
		return nil, response.NewError("post_not_found", "回复不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if post.AuthorID != userID {
		return nil, response.NewError("forbidden", "只能编辑自己的回复", 403)
	}
	content = strings.TrimSpace(content)
	if len([]rune(content)) < 1 || len([]rune(content)) > 50000 {
		return nil, response.NewError("content_invalid", "内容需为 1-50000 字", 400)
	}
	if matched := s.checkSensitive(content); len(matched) > 0 {
		return nil, response.NewError("content_blocked", "内容包含违规词:"+matched[0], 400)
	}
	ids := firstAttachmentIDs(attachmentIDs...)
	if s.attachments != nil {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Post{}).Where("id = ?", postID).Update("content", content).Error; err != nil {
				return err
			}
			if err := s.attachments.UnbindTargetTx(tx, "post", postID); err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, userID, "post", postID)
		})
	} else {
		err = s.repo.UpdatePostContent(postID, content)
	}
	if err != nil {
		return nil, err
	}
	post.Content = content
	dto := toPostDTO(post)
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", []int64{postID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[postID]
	}
	return &dto, nil
}

func (s *Service) ToggleLike(ctx context.Context, userID int64, targetType string, targetID int64) (bool, int, error) {
	if targetType != "thread" && targetType != "post" {
		return false, 0, response.NewError("target_type_invalid", "点赞目标类型无效", 400)
	}
	if targetType == "thread" {
		if _, err := s.repo.FindThreadByID(targetID); err == ErrNotFound {
			return false, 0, response.NewError("thread_not_found", "帖子不存在", 404)
		} else if err != nil {
			return false, 0, err
		}
	} else {
		if _, err := s.repo.FindPostByID(targetID); err == ErrNotFound {
			return false, 0, response.NewError("post_not_found", "回复不存在", 404)
		} else if err != nil {
			return false, 0, err
		}
	}
	exists, err := s.repo.LikeExists(userID, targetType, targetID)
	if err != nil {
		return false, 0, err
	}
	if exists {
		if err := s.repo.DeleteLike(userID, targetType, targetID); err != nil {
			return false, 0, err
		}
		if err := s.adjustLikeCount(targetType, targetID, -1); err != nil {
			return false, 0, err
		}
	} else {
		if err := s.repo.CreateLike(&model.Like{UserID: userID, TargetType: targetType, TargetID: targetID}); err != nil {
			return false, 0, err
		}
		if err := s.adjustLikeCount(targetType, targetID, 1); err != nil {
			return false, 0, err
		}
		if targetType == "thread" {
			if t, err := s.repo.FindThreadByID(targetID); err == nil {
				s.enqueueNotification(t.AuthorID, userID, "like", "thread", targetID)
				if s.points != nil {
					if err := s.points.Award(ctx, t.AuthorID, "like_received", "thread", targetID); err != nil {
						return false, 0, err
					}
				}
			}
		} else {
			if p, err := s.repo.FindPostByID(targetID); err == nil {
				s.enqueueNotification(p.AuthorID, userID, "like", "post", targetID)
				if s.points != nil {
					if err := s.points.Award(ctx, p.AuthorID, "like_received", "post", targetID); err != nil {
						return false, 0, err
					}
				}
			}
		}
	}
	count, err := s.likeCount(targetType, targetID)
	if err != nil {
		return false, 0, err
	}
	return !exists, count, nil
}

func (s *Service) adjustLikeCount(targetType string, targetID int64, delta int) error {
	if targetType == "thread" {
		return s.repo.AdjustThreadLikeCount(targetID, delta)
	}
	return s.repo.AdjustPostLikeCount(targetID, delta)
}

func (s *Service) likeCount(targetType string, targetID int64) (int, error) {
	if targetType == "thread" {
		t, err := s.repo.FindThreadByID(targetID)
		if err != nil {
			return 0, err
		}
		return t.LikeCount, nil
	}
	p, err := s.repo.FindPostByID(targetID)
	if err != nil {
		return 0, err
	}
	return p.LikeCount, nil
}

func (s *Service) ToggleFavorite(ctx context.Context, userID, threadID int64) (bool, error) {
	if _, err := s.repo.FindThreadByID(threadID); err == ErrNotFound {
		return false, response.NewError("thread_not_found", "帖子不存在", 404)
	} else if err != nil {
		return false, err
	}
	exists, err := s.repo.FavoriteExists(userID, threadID)
	if err != nil {
		return false, err
	}
	if exists {
		if err := s.repo.DeleteFavorite(userID, threadID); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := s.repo.CreateFavorite(&model.Favorite{UserID: userID, ThreadID: threadID}); err != nil {
		return false, err
	}
	if s.points != nil {
		if t, err := s.repo.FindThreadByID(threadID); err == nil {
			if err := s.points.Award(ctx, t.AuthorID, "favorite_received", "thread", threadID); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

func (s *Service) MyFavorites(ctx context.Context, userID int64, page, pageSize int) ([]ThreadDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	threads, total, err := s.repo.ListFavoriteThreads(userID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ThreadDTO, 0, len(threads))
	for i := range threads {
		out = append(out, ThreadToDTO(&threads[i], false, true))
	}
	return out, total, nil
}

func (s *Service) CreateBoard(ctx context.Context, p CreateBoardParams) (*BoardDTO, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Slug = strings.TrimSpace(p.Slug)
	if len([]rune(p.Name)) < 1 || len([]rune(p.Name)) > 32 {
		return nil, response.NewError("name_invalid", "版块名称需为 1-32 字", 400)
	}
	if !validation.IsUsernameValid(p.Slug) {
		return nil, response.NewError("slug_invalid", "slug 需为 3-20 位字母数字下划线", 400)
	}
	b := &model.Board{Name: p.Name, Slug: p.Slug, Description: p.Description, Icon: p.Icon, SortOrder: p.SortOrder, IsVisible: p.IsVisible}
	if err := s.repo.CreateBoard(b); err != nil {
		return nil, response.NewError("slug_taken", "slug 已被使用", 409)
	}
	dto := toBoardDTO(b)
	return &dto, nil
}

func (s *Service) UpdateBoard(ctx context.Context, id int64, p UpdateBoardParams) (*BoardDTO, error) {
	board, err := s.repo.FindBoardByID(id)
	if err == ErrNotFound {
		return nil, response.NewError("board_not_found", "版块不存在", 404)
	}
	if err != nil {
		return nil, err
	}
	if p.Name != nil {
		board.Name = strings.TrimSpace(*p.Name)
	}
	if p.Slug != nil {
		board.Slug = strings.TrimSpace(*p.Slug)
	}
	if p.Description != nil {
		board.Description = *p.Description
	}
	if p.Icon != nil {
		board.Icon = *p.Icon
	}
	if p.SortOrder != nil {
		board.SortOrder = *p.SortOrder
	}
	if p.IsVisible != nil {
		board.IsVisible = *p.IsVisible
	}
	if len([]rune(board.Name)) < 1 || len([]rune(board.Name)) > 32 {
		return nil, response.NewError("name_invalid", "版块名称需为 1-32 字", 400)
	}
	if !validation.IsUsernameValid(board.Slug) {
		return nil, response.NewError("slug_invalid", "slug 需为 3-20 位字母数字下划线", 400)
	}
	existing, err := s.repo.FindBoardBySlug(board.Slug)
	if err == nil && existing.ID != id {
		return nil, response.NewError("slug_taken", "slug 已被使用", 409)
	} else if err != nil && err != ErrNotFound {
		return nil, err
	}
	if err := s.repo.UpdateBoard(board); err != nil {
		return nil, err
	}
	dto := toBoardDTO(board)
	return &dto, nil
}

func (s *Service) DeleteBoard(ctx context.Context, id int64) error {
	if _, err := s.repo.FindBoardByID(id); err == ErrNotFound {
		return response.NewError("board_not_found", "版块不存在", 404)
	} else if err != nil {
		return err
	}
	n, err := s.repo.CountThreadsByBoard(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return response.NewError("board_not_empty", "版块下还有帖子,不能删除", 400)
	}
	return s.repo.DeleteBoard(id)
}

func (s *Service) SetThreadSticky(ctx context.Context, threadID int64, sticky bool) error {
	if _, err := s.repo.FindThreadByID(threadID); err == ErrNotFound {
		return response.NewError("thread_not_found", "帖子不存在", 404)
	} else if err != nil {
		return err
	}
	return s.repo.SetThreadSticky(threadID, sticky)
}

func (s *Service) SetThreadEssence(ctx context.Context, threadID int64, essence bool) error {
	thread, err := s.repo.FindThreadByID(threadID)
	if err == ErrNotFound {
		return response.NewError("thread_not_found", "帖子不存在", 404)
	} else if err != nil {
		return err
	}
	if err := s.repo.SetThreadEssence(threadID, essence); err != nil {
		return err
	}
	if essence && s.points != nil {
		if err := s.points.Award(ctx, thread.AuthorID, "essence", "thread", threadID); err != nil {
			return err
		}
	}
	return nil
}
