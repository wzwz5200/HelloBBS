package filter

import "testing"

func TestMatches(t *testing.T) {
	m := New()
	m.Build([]string{"赌博", "诈骗", "彩票"})
	got := m.Matches("这里提到赌博相关内容")
	if len(got) != 1 || got[0] != "赌博" {
		t.Errorf("Matches() = %v, want [赌博]", got)
	}
	if got := m.Matches("完全正常的内容"); len(got) != 0 {
		t.Errorf("正常内容误判: %v", got)
	}
	if got := m.Matches("买彩票吗"); len(got) != 1 || got[0] != "彩票" {
		t.Errorf("彩票匹配失败: %v", got)
	}
}

func TestRebuild(t *testing.T) {
	m := New()
	m.Build([]string{"旧词"})
	m.Build([]string{"新词"})
	if len(m.Matches("旧词")) != 0 {
		t.Error("重建后旧词不应再命中")
	}
	if len(m.Matches("新词")) != 1 {
		t.Error("重建后新词应命中")
	}
}
