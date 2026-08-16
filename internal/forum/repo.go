package forum

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) ListBoards() ([]model.Board, error) {
	var boards []model.Board
	if err := r.db.Where("is_visible = ?", true).Order("sort_order ASC, id ASC").Find(&boards).Error; err != nil {
		return nil, err
	}
	return boards, nil
}

func (r *Repo) FindBoardBySlug(slug string) (*model.Board, error) {
	var b model.Board
	if err := r.db.Where("slug = ?", slug).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &b, nil
}

func (r *Repo) FindBoardByID(id int64) (*model.Board, error) {
	var b model.Board
	if err := r.db.First(&b, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &b, nil
}

func (r *Repo) CreateBoard(b *model.Board) error { return r.db.Create(b).Error }

func (r *Repo) UpdateBoard(b *model.Board) error {
	return r.db.Model(b).Updates(map[string]any{
		"name": b.Name, "slug": b.Slug, "description": b.Description,
		"icon": b.Icon, "sort_order": b.SortOrder, "is_visible": b.IsVisible,
	}).Error
}

func (r *Repo) CountThreadsByBoard(boardID int64) (int64, error) {
	var n int64
	if err := r.db.Model(&model.Thread{}).Where("board_id = ?", boardID).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repo) DeleteBoard(id int64) error {
	return r.db.Delete(&model.Board{}, id).Error
}

func (r *Repo) CreateThread(t *model.Thread) error { return r.db.Create(t).Error }

func (r *Repo) FindThreadByID(id int64) (*model.Thread, error) {
	var t model.Thread
	if err := r.db.Preload("Author").Preload("Board").First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

type ThreadFilter struct {
	BoardSlug string
	Sort      string // latest | hot
	Page      int
	PageSize  int
}

func (r *Repo) ListThreads(f ThreadFilter) ([]model.Thread, int64, error) {
	q := r.db.Model(&model.Thread{}).Preload("Author").Preload("Board").
		Where("status = ?", "normal")
	if f.BoardSlug != "" {
		sub := r.db.Model(&model.Board{}).Select("id").Where("slug = ?", f.BoardSlug)
		q = q.Where("board_id IN (?)", sub)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	switch f.Sort {
	case "hot":
		q = q.Order("view_count DESC, id DESC")
	default:
		q = q.Order("is_sticky DESC, last_replied_at DESC, id DESC")
	}
	var threads []model.Thread
	if err := q.Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&threads).Error; err != nil {
		return nil, 0, err
	}
	return threads, total, nil
}

func (r *Repo) UpdateThreadContent(id int64, title, content string) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "content": content}).Error
}

func (r *Repo) UpdateThreadContentTx(tx *gorm.DB, id int64, title, content string) error {
	return tx.Model(&model.Thread{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "content": content}).Error
}

func (r *Repo) Transaction(fn func(tx *gorm.DB) error) error {
	return r.db.Transaction(fn)
}

func (r *Repo) SoftDeleteThread(id int64) error {
	return r.db.Delete(&model.Thread{}, id).Error
}

func (r *Repo) IncrementView(id int64) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

func (r *Repo) AdjustThreadLikeCount(id int64, delta int) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).
		UpdateColumn("like_count", gorm.Expr("like_count + ?", delta)).Error
}

func (r *Repo) AdjustPostLikeCount(id int64, delta int) error {
	return r.db.Model(&model.Post{}).Where("id = ?", id).
		UpdateColumn("like_count", gorm.Expr("like_count + ?", delta)).Error
}

func (r *Repo) SetThreadSticky(id int64, sticky bool) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).Update("is_sticky", sticky).Error
}

func (r *Repo) SetThreadEssence(id int64, essence bool) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", id).Update("is_essence", essence).Error
}

func (r *Repo) CreatePost(p *model.Post) error { return r.db.Create(p).Error }

func (r *Repo) FindPostByID(id int64) (*model.Post, error) {
	var p model.Post
	if err := r.db.Preload("Author").First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *Repo) FindUserByUsername(username string) (*model.User, error) {
	var u model.User
	if err := r.db.Where("username = ?", username).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *Repo) ListPostsByThread(threadID int64, page, pageSize int) ([]model.Post, int64, error) {
	q := r.db.Model(&model.Post{}).Preload("Author").
		Where("thread_id = ? AND status = ?", threadID, "normal")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var posts []model.Post
	if err := q.Order("created_at ASC, id ASC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

func (r *Repo) ListThreadsByAuthor(authorID int64, page, pageSize int) ([]model.Thread, int64, error) {
	q := r.db.Model(&model.Thread{}).Preload("Author").Preload("Board").
		Where("author_id = ? AND status = ?", authorID, "normal")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var threads []model.Thread
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&threads).Error; err != nil {
		return nil, 0, err
	}
	return threads, total, nil
}

func (r *Repo) ListPostsByAuthor(authorID int64, page, pageSize int) ([]model.Post, int64, error) {
	q := r.db.Model(&model.Post{}).Preload("Author").
		Where("author_id = ? AND status = ?", authorID, "normal")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var posts []model.Post
	if err := q.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

func (r *Repo) SoftDeletePost(id int64) error {
	return r.db.Delete(&model.Post{}, id).Error
}

func (r *Repo) UpdatePostContent(id int64, content string) error {
	return r.db.Model(&model.Post{}).Where("id = ?", id).Update("content", content).Error
}

func (r *Repo) UpdateThreadReplyMeta(threadID int64, replyCount int, lastReplierID int64) error {
	return r.db.Model(&model.Thread{}).Where("id = ?", threadID).
		Updates(map[string]any{
			"reply_count":     replyCount,
			"last_replier_id": lastReplierID,
			"last_replied_at": time.Now(),
		}).Error
}

func (r *Repo) LikeExists(userID int64, targetType string, targetID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.Like{}).
		Where("user_id = ? AND target_type = ? AND target_id = ?", userID, targetType, targetID).
		Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) CreateLike(l *model.Like) error { return r.db.Create(l).Error }

func (r *Repo) DeleteLike(userID int64, targetType string, targetID int64) error {
	return r.db.Where("user_id = ? AND target_type = ? AND target_id = ?", userID, targetType, targetID).
		Delete(&model.Like{}).Error
}

func (r *Repo) FavoriteExists(userID, threadID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.Favorite{}).
		Where("user_id = ? AND thread_id = ?", userID, threadID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) CreateFavorite(f *model.Favorite) error { return r.db.Create(f).Error }

func (r *Repo) DeleteFavorite(userID, threadID int64) error {
	return r.db.Where("user_id = ? AND thread_id = ?", userID, threadID).
		Delete(&model.Favorite{}).Error
}

func (r *Repo) ListFavoriteThreads(userID int64, page, pageSize int) ([]model.Thread, int64, error) {
	sub := r.db.Model(&model.Favorite{}).Select("thread_id").Where("user_id = ?", userID)
	q := r.db.Model(&model.Thread{}).Preload("Author").Preload("Board").
		Where("id IN (?)", sub).Where("status = ?", "normal")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var threads []model.Thread
	if err := q.Order("last_replied_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&threads).Error; err != nil {
		return nil, 0, err
	}
	return threads, total, nil
}

func threadIDs(threads []model.Thread) []int64 {
	ids := make([]int64, 0, len(threads))
	for _, t := range threads {
		ids = append(ids, t.ID)
	}
	return ids
}

func (r *Repo) BatchLiked(userID int64, targetType string, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if userID == 0 || len(ids) == 0 {
		return out, nil
	}
	var likes []model.Like
	if err := r.db.Where("user_id = ? AND target_type = ? AND target_id IN ?", userID, targetType, ids).Find(&likes).Error; err != nil {
		return nil, err
	}
	for _, l := range likes {
		out[l.TargetID] = true
	}
	return out, nil
}

func (r *Repo) BatchFavorited(userID int64, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if userID == 0 || len(ids) == 0 {
		return out, nil
	}
	var favs []model.Favorite
	if err := r.db.Where("user_id = ? AND thread_id IN ?", userID, ids).Find(&favs).Error; err != nil {
		return nil, err
	}
	for _, f := range favs {
		out[f.ThreadID] = true
	}
	return out, nil
}
