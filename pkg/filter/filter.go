package filter

import "sync"

type node struct {
	children map[rune]*node
	fail     *node
	word     string
}

type Machine struct {
	mu   sync.RWMutex
	root *node
}

func New() *Machine { return &Machine{root: newNode()} }

func newNode() *node { return &node{children: map[rune]*node{}} }

func (m *Machine) Build(words []string) {
	root := newNode()
	for _, w := range words {
		if w == "" {
			continue
		}
		cur := root
		for _, r := range []rune(w) {
			if cur.children[r] == nil {
				cur.children[r] = newNode()
			}
			cur = cur.children[r]
		}
		cur.word = w
	}
	queue := []*node{}
	for _, child := range root.children {
		child.fail = root
		queue = append(queue, child)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for r, child := range cur.children {
			fail := cur.fail
			for fail != nil && fail.children[r] == nil {
				fail = fail.fail
			}
			if fail == nil {
				child.fail = root
			} else if fail.children[r] != child {
				child.fail = fail.children[r]
			} else {
				child.fail = root
			}
			queue = append(queue, child)
		}
	}
	m.mu.Lock()
	m.root = root
	m.mu.Unlock()
}

func (m *Machine) Matches(content string) []string {
	m.mu.RLock()
	root := m.root
	m.mu.RUnlock()
	var out []string
	seen := map[string]bool{}
	cur := root
	for _, r := range []rune(content) {
		for cur != root && cur.children[r] == nil {
			cur = cur.fail
		}
		if cur.children[r] != nil {
			cur = cur.children[r]
			for tmp := cur; tmp != root; tmp = tmp.fail {
				if tmp.word != "" && !seen[tmp.word] {
					seen[tmp.word] = true
					out = append(out, tmp.word)
				}
			}
		}
	}
	return out
}
