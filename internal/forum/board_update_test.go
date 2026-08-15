//go:build integration

package forum

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestUpdateBoard(t *testing.T) {
	svc := NewService(testRepo(t))
	ctx := context.Background()
	name := fmt.Sprintf("新版块_%d", time.Now().UnixNano()%100000)
	slug := fmt.Sprintf("nb_%d", time.Now().UnixNano()%100000)
	created, err := svc.CreateBoard(ctx, CreateBoardParams{
		Name: name, Slug: slug, Description: "初始描述", IsVisible: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	newName := name + "_改"
	updated, err := svc.UpdateBoard(ctx, created.ID, UpdateBoardParams{
		Name: &newName, Description: strPtr("新描述"),
	})
	if err != nil {
		t.Fatalf("UpdateBoard() error = %v", err)
	}
	if updated.Name != newName || updated.Description != "新描述" {
		t.Errorf("更新结果异常: %+v", updated)
	}
	if updated.Slug != slug {
		t.Errorf("未提供的字段不应被清空: slug=%q", updated.Slug)
	}
}

func TestUpdateBoardSlugConflict(t *testing.T) {
	svc := NewService(testRepo(t))
	ctx := context.Background()
	name := fmt.Sprintf("冲突版块_%d", time.Now().UnixNano()%100000)
	slugA := fmt.Sprintf("ca_%d", time.Now().UnixNano()%100000)
	slugB := fmt.Sprintf("cb_%d", time.Now().UnixNano()%100000)
	a, err := svc.CreateBoard(ctx, CreateBoardParams{Name: name + "A", Slug: slugA})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBoard(ctx, CreateBoardParams{Name: name + "B", Slug: slugB}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateBoard(ctx, a.ID, UpdateBoardParams{Slug: &slugB}); err == nil {
		t.Error("slug 冲突应返回错误")
	}
}

func strPtr(s string) *string { return &s }
