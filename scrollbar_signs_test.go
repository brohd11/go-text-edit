package editor

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/brohd11/bubblestack/core"
)

func assertScrollbarColors(t *testing.T, s *Screen, want []color.Color) {
	t.Helper()
	rows := strings.Split(s.body(), "\n")
	if len(rows) != len(want) {
		t.Fatalf("body has %d rows, want %d", len(rows), len(want))
	}
	for row, fg := range want {
		glyph := "┃"
		if fg == nil {
			fg = core.MutedColor
			glyph = "│"
		} else if fg == core.FocusedColor {
			glyph = "│"
		}
		cell := lipgloss.NewStyle().Foreground(fg).Render(glyph)
		if !strings.HasSuffix(rows[row], cell) {
			t.Fatalf("row %d = %q, want track suffix %q", row, rows[row], cell)
		}
		if got := lipgloss.Width(rows[row]); got != s.w+s.gutter() {
			t.Fatalf("row %d width = %d, want %d", row, got, s.w+s.gutter())
		}
	}
}

func TestScrollbarSignProjection(t *testing.T) {
	s, sh := newEditor(Opts{HideTitle: true})
	s.SetSize(sh, 20, 10)
	s.setContent(strings.Repeat("a\n", 99) + "a")
	s.SetFocused(false)
	green, yellow, red := lipgloss.Color("2"), lipgloss.Color("3"), lipgloss.Color("1")
	sign := func(fg color.Color) Sign { return Sign{Text: "┃", Style: lipgloss.NewStyle().Foreground(fg)} }
	s.SetSignColumn("git", map[int]Sign{
		-1: sign(red), 0: sign(green), 1: sign(red), 50: sign(yellow), 99: sign(red), 100: sign(red),
		20: {Text: " ", Style: lipgloss.NewStyle().Foreground(red)},
		30: {Text: "┃"}, // no foreground should leave the track muted
	})
	s.ShowSignColumn("git", true)
	s.SetSignColumn("diagnostics", map[int]Sign{70: sign(red)})
	s.ShowSignColumn("diagnostics", true)
	muted := make([]color.Color, 10)
	assertScrollbarColors(t, s, muted) // opt-in only
	s.SetScrollbarSignColumn("git")
	want := []color.Color{green, nil, nil, nil, nil, yellow, nil, nil, nil, red}
	for range 20 { // map iteration must never change the winner of the first cell
		assertScrollbarColors(t, s, want)
	}
	s.SetFocused(true)
	want[0] = core.FocusedColor
	assertScrollbarColors(t, s, want)
	s.scrollLines(100)
	want[0], want[9] = green, core.FocusedColor
	assertScrollbarColors(t, s, want)
	s.SetFocused(false)
	s.ShowSignColumn("git", false)
	assertScrollbarColors(t, s, muted)
	s.ShowSignColumn("git", true)
	want[9] = red
	assertScrollbarColors(t, s, want)
	s.SetScrollbarSignColumn("")
	assertScrollbarColors(t, s, muted)
	s.SetScrollbarSignColumn("git")
	s.SetSignColumn("git", nil)
	assertScrollbarColors(t, s, muted)
	s.SetSignColumn("git", map[int]Sign{99: sign(red)})
	want = make([]color.Color, 10)
	want[9] = red
	assertScrollbarColors(t, s, want)
	s.SetSignColumn("git", map[int]Sign{99: sign(core.MutedColor)})
	want[9] = core.MutedColor // a muted marker still uses the heavy stroke
	assertScrollbarColors(t, s, want)
	s.RemoveSignColumn("git")
	assertScrollbarColors(t, s, muted)
}

func TestScrollbarSignProjectionWrappedResize(t *testing.T) {
	s, sh := newEditor(Opts{HideTitle: true, Wrap: true})
	s.SetSize(sh, 8, 5)
	s.setContent(strings.Repeat("a", 41) + "\nb\n" + strings.Repeat("c", 23) + "\nd\n" + strings.Repeat("e", 11))
	s.SetFocused(false)
	green, yellow, red := lipgloss.Color("2"), lipgloss.Color("3"), lipgloss.Color("1")
	s.SetSignColumn("git", map[int]Sign{
		0: {Text: "┃", Style: lipgloss.NewStyle().Foreground(green)},
		2: {Text: "┃", Style: lipgloss.NewStyle().Foreground(yellow)},
		4: {Text: "▁", Style: lipgloss.NewStyle().Foreground(red)},
	})
	s.ShowSignColumn("git", true)
	s.SetScrollbarSignColumn("git")
	assertScrollbarColors(t, s, []color.Color{green, green, green, yellow, red})
	s.SetSize(sh, 14, 5)
	assertScrollbarColors(t, s, []color.Color{green, green, yellow, yellow, red})
	s.SetSize(sh, 60, 5)
	if s.barVisible() || strings.Contains(s.body(), "│") {
		t.Fatal("a document that fits should have no scrollbar")
	}
	// Shrinking the buffer drops out-of-range signs without a stale projection.
	s.SetSize(sh, 8, 5)
	s.setContent(strings.Repeat("a", 41))
	assertScrollbarColors(t, s, []color.Color{green, green, green, green, green})
}
