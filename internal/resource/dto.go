package resource

type ResourceInput struct {
	Type             string `json:"type"`
	Price            int    `json:"price"`
	FileAttachmentID *int64 `json:"file_attachment_id"`
	ExternalURL      string `json:"external_url"`
	TextContent      string `json:"text_content"`
}

type ResourceDTO struct {
	Type             string `json:"type"`
	Price            int    `json:"price"`
	Locked           bool   `json:"locked"`
	FileAttachmentID *int64 `json:"file_attachment_id,omitempty"`
	ExternalURL      string `json:"external_url,omitempty"`
	TextContent      string `json:"text_content,omitempty"`
}
