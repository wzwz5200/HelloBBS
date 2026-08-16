package resource

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) SaveTx(tx *gorm.DB, threadID int64, in *ResourceInput) error {
	res := &model.ThreadResource{
		ThreadID: threadID, ResourceType: in.Type, Price: in.Price,
		FileAttachmentID: in.FileAttachmentID, ExternalURL: in.ExternalURL, TextContent: in.TextContent,
	}
	var existing model.ThreadResource
	err := tx.Where("thread_id = ?", threadID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(res).Error
	}
	if err != nil {
		return err
	}
	return tx.Model(&model.ThreadResource{}).Where("thread_id = ?", threadID).
		Updates(map[string]any{
			"resource_type": in.Type, "price": in.Price,
			"file_attachment_id": in.FileAttachmentID, "external_url": in.ExternalURL,
			"text_content": in.TextContent,
		}).Error
}

func (r *Repo) DeleteTx(tx *gorm.DB, threadID int64) error {
	return tx.Where("thread_id = ?", threadID).Delete(&model.ThreadResource{}).Error
}

func (r *Repo) FindByThreadID(threadID int64) (*model.ThreadResource, error) {
	var res model.ThreadResource
	if err := r.db.Where("thread_id = ?", threadID).First(&res).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *Repo) FindByAttachmentID(attachmentID int64) (*model.ThreadResource, error) {
	var res model.ThreadResource
	if err := r.db.Where("file_attachment_id = ?", attachmentID).First(&res).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *Repo) PurchaseExists(threadID, userID int64) (bool, error) {
	var n int64
	if err := r.db.Model(&model.AttachmentPurchase{}).
		Where("thread_id = ? AND user_id = ?", threadID, userID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repo) CreatePurchaseTx(tx *gorm.DB, threadID int64, attachmentID *int64, userID int64, price int) error {
	return tx.Create(&model.AttachmentPurchase{
		ThreadID: threadID, AttachmentID: attachmentID, UserID: userID, PricePaid: price,
	}).Error
}

func (r *Repo) ThreadAuthor(threadID int64) (int64, error) {
	var t model.Thread
	if err := r.db.First(&t, threadID).Error; err != nil {
		return 0, err
	}
	return t.AuthorID, nil
}
