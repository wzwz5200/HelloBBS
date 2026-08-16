package poll

import "bbs/internal/model"

type PollOptionDTO struct {
	ID        int64  `json:"id"`
	Content   string `json:"content"`
	VoteCount int    `json:"vote_count"`
	SortOrder int    `json:"sort_order"`
}

type PollDTO struct {
	ID          int64           `json:"id"`
	ThreadID    int64           `json:"thread_id"`
	Status      string          `json:"status"`
	Options     []PollOptionDTO `json:"options"`
	TotalVotes  int             `json:"total_votes"`
	MyOptionID  *int64          `json:"my_option_id"`
	ShowResults bool            `json:"show_results"`
}

func toOptionDTO(o *model.PollOption) PollOptionDTO {
	return PollOptionDTO{ID: o.ID, Content: o.Content, VoteCount: o.VoteCount, SortOrder: o.SortOrder}
}
