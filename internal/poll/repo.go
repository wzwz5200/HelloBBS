package poll

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateTx(tx *gorm.DB, threadID int64, options []string) (*model.Poll, error) {
	p := &model.Poll{ThreadID: threadID, Status: "open"}
	if err := tx.Create(p).Error; err != nil {
		return nil, err
	}
	for i, opt := range options {
		if err := tx.Create(&model.PollOption{PollID: p.ID, Content: opt, SortOrder: i}).Error; err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (r *Repo) FindByID(id int64) (*model.Poll, error) {
	var p model.Poll
	if err := r.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *Repo) FindByThreadID(threadID int64) (*model.Poll, error) {
	var p model.Poll
	if err := r.db.Where("thread_id = ?", threadID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *Repo) Options(pollID int64) ([]model.PollOption, error) {
	var items []model.PollOption
	if err := r.db.Where("poll_id = ?", pollID).Order("sort_order ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) MyVote(pollID, userID int64) (*model.PollVote, error) {
	var v model.PollVote
	if err := r.db.Where("poll_id = ? AND user_id = ?", pollID, userID).First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &v, nil
}

func (r *Repo) VoteTx(tx *gorm.DB, pollID, optionID, userID int64) error {
	if err := tx.Create(&model.PollVote{PollID: pollID, OptionID: optionID, UserID: userID}).Error; err != nil {
		return err
	}
	return tx.Model(&model.PollOption{}).Where("id = ?", optionID).
		UpdateColumn("vote_count", gorm.Expr("vote_count + 1")).Error
}

func (r *Repo) Close(id int64) error {
	return r.db.Model(&model.Poll{}).Where("id = ?", id).Update("status", "closed").Error
}

func (r *Repo) ThreadAuthor(threadID int64) (int64, error) {
	var t model.Thread
	if err := r.db.First(&t, threadID).Error; err != nil {
		return 0, err
	}
	return t.AuthorID, nil
}
