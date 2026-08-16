package attachment

import (
	"strconv"
	"time"

	"bbs/internal/model"
)

type AttachmentDTO struct {
	ID           int64     `json:"id"`
	UploaderID   int64     `json:"uploader_id"`
	UploaderName string    `json:"uploader_name,omitempty"`
	TargetType   string    `json:"target_type"`
	TargetID     int64     `json:"target_id"`
	OriginalName string    `json:"original_name"`
	ContentType  string    `json:"content_type"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	Width        *int      `json:"width"`
	Height       *int      `json:"height"`
	Kind         string    `json:"kind"`
	Status       string    `json:"status"`
	URL          string    `json:"url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func ToAttachmentDTO(a *model.Attachment) AttachmentDTO {
	return AttachmentDTO{
		ID: a.ID, UploaderID: a.UploaderID, TargetType: a.TargetType, TargetID: a.TargetID,
		OriginalName: a.OriginalName, ContentType: a.ContentType, Size: a.Size,
		SHA256: a.SHA256, Width: a.Width, Height: a.Height, Kind: a.Kind, Status: a.Status,
		URL:       "/api/v2/attachments/" + strconv.FormatInt(a.ID, 10) + "/file",
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}
