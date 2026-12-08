package picker

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func testModel(n int, preselect string) model {
	items := make([]item, n)
	for i := range items {
		name := fmt.Sprintf("profile-%03d", i)
		items[i] = item{name: name, label: name}
	}
	return newModel("title", "desc", items, preselect)
}

func resize(m model, rows int) model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: rows})
	return next.(model)
}

func TestListFitsTerminal(t *testing.T) {
	tests := []struct {
		name               string
		items, rows, wantH int
	}{
		{"tall terminal shows more than the default", 100, 50, 44},
		{"short terminal shows fewer", 100, 12, 6},
		{"never more rows than items", 5, 50, 5},
		{"tiny terminal keeps the minimum", 100, 4, minRows},
		{"unknown size keeps the default", 100, 0, defaultRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := resize(testModel(tt.items, ""), tt.rows)
			if m.height != tt.wantH {
				t.Errorf("height = %d, want %d", m.height, tt.wantH)
			}
			lines := strings.Count(m.View(), "\n") + 1
			if lines != tt.wantH+chromeRows {
				t.Errorf("view has %d lines, want %d", lines, tt.wantH+chromeRows)
			}
		})
	}
}

func TestResizeKeepsCursorVisible(t *testing.T) {
	m := testModel(100, "profile-060")
	for _, rows := range []int{50, 10, 30, 8, 120} {
		m = resize(m, rows)
		if got := m.items[m.shown[m.cursor]].name; got != "profile-060" {
			t.Fatalf("rows=%d: cursor on %s", rows, got)
		}
		if m.cursor < m.offset || m.cursor >= m.offset+m.height {
			t.Errorf("rows=%d: cursor %d outside [%d,%d)", rows, m.cursor, m.offset, m.offset+m.height)
		}
		if m.offset+m.height > len(m.shown) {
			t.Errorf("rows=%d: window runs past the end of the list", rows)
		}
	}
}
