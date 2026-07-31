package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"bbs/internal/forum"
	"bbs/internal/response"
)

const cacheTTL = 60 * time.Second

type Service struct {
	repo *Repo
	rdb  *redis.Client
}

func NewService(repo *Repo, rdb *redis.Client) *Service {
	return &Service{repo: repo, rdb: rdb}
}

type Result struct {
	Items    []forum.ThreadDTO `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

func (s *Service) Search(ctx context.Context, keyword string, page, pageSize int) ([]forum.ThreadDTO, int64, error) {
	keyword = strings.TrimSpace(keyword)
	if len([]rune(keyword)) < 2 || len([]rune(keyword)) > 50 {
		return nil, 0, response.NewError("keyword_invalid", "关键词需为 2-50 字", 400)
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	cacheKey := cacheKeyFor(keyword, page, pageSize)
	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, cacheKey).Bytes(); err == nil {
			var r Result
			if json.Unmarshal(cached, &r) == nil {
				return r.Items, r.Total, nil
			}
		}
	}
	threads, total, err := s.repo.SearchThreads(Query{
		Keyword: keyword, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]forum.ThreadDTO, 0, len(threads))
	for i := range threads {
		items = append(items, forum.ThreadToDTO(&threads[i], false, false))
	}
	if s.rdb != nil {
		if b, err := json.Marshal(Result{Items: items, Total: total, Page: page, PageSize: pageSize}); err == nil {
			_ = s.rdb.Set(ctx, cacheKey, b, cacheTTL).Err()
		}
	}
	return items, total, nil
}

func cacheKeyFor(keyword string, page, pageSize int) string {
	sum := sha256.Sum256([]byte(keyword))
	return fmt.Sprintf("search:%s:%d:%d", hex.EncodeToString(sum[:8]), page, pageSize)
}
