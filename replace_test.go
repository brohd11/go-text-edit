package editor

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/brohd11/bubblestack/core"
	"github.com/charmbracelet/x/ansi"
)

func replaceKey(p *replaceScreen, sh *core.Shared, chord string) core.Action {
	_, act := p.Update(sh, keyMsg(chord))
	return act
}

func TestReplaceSelectThenReplaceAndUndo(t *testing.T) {
	s, sh := newEditor(Opts{Search: true})
	s.setContent("foo foo foo")
	p := s.buildReplaceEdit(sh, true, 0)
	replaceKey(p, sh, "foo")
	replaceKey(p, sh, "tab")
	replaceKey(p, sh, "bar")
	if p.field != 1 || s.searchQuery != "foo" || s.replaceValue != "bar" {
		t.Fatal("fields did not retain independent values")
	}
	if act := replaceKey(p, sh, "enter"); act.Msg != nil || s.Text() != "foo foo foo" || s.searchCurrent() != 0 || s.dirty || len(s.undoStack) != 0 {
		t.Fatal("first Enter must only select the candidate at the caret")
	}
	act := replaceKey(p, sh, "enter")
	var changed *Screen
	core.DrainBroadcasts(act, func(payload any) core.Action {
		if msg, ok := payload.(BufferChangedMsg); ok {
			changed = msg.Editor
		}
		return core.Action{}
	})
	if changed != s || s.Text() != "bar foo foo" || s.curX != 4 || s.selectedText() != "foo" || !s.searchEditing || p.field != 1 || len(s.undoStack) != 1 {
		t.Fatalf("replacement or advance failed: text=%q cursor=%d selection=%q history=%d", s.Text(), s.curX, s.selectedText(), len(s.undoStack))
	}
	if got := ansi.Strip(s.searchTrailer()); got != "1/2  ↑ ↓" {
		t.Fatalf("stale trailer after replace: %q", got)
	}
	replaceKey(p, sh, "esc")
	s.key(sh, keyMsg("ctrl+z"))
	if s.Text() != "foo foo foo" || s.dirty {
		t.Fatal("one undo must restore the clean buffer")
	}
	s.key(sh, keyMsg("ctrl+y"))
	if s.Text() != "bar foo foo" {
		t.Fatal("redo did not restore replacement")
	}
}

func TestReplaceFirstEnterCandidate(t *testing.T) {
	for _, tc := range []struct {
		name        string
		caret, want int
	}{{"at", 0, 0}, {"inside", 1, 0}, {"between", 3, 4}, {"wrap", 7, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			s, sh := newEditor(Opts{Search: true})
			s.setContent("foo foo")
			s.searchQuery = "foo"
			s.Reveal(Position{Column: tc.caret})
			p := s.buildReplaceEdit(sh, false, 0)
			replaceKey(p, sh, "enter")
			if s.curX != tc.want || s.selectedText() != "foo" || s.dirty {
				t.Fatalf("cursor=%d selection=%q dirty=%v", s.curX, s.selectedText(), s.dirty)
			}
		})
	}
}

func TestReplaceEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name, text, query, replacement, want string
		caret                                int
		selected                             bool
	}{
		{"adjacent deletion", "foofoo", "foo", "", "foo", 0, true},
		{"last deletion", "foo", "foo", "", "", 0, false},
		{"wrap", "foo foo", "foo", "bar", "foo bar", 0, true},
		{"unicode", "é界 é界", "É界", "😀", "😀 é界", 2, true},
		{"inserted query", "foo foo", "foo", "foofoo", "foofoo foo", 7, true},
		{"identical", "foo foo", "foo", "foo", "foo foo", 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, sh := newEditor(Opts{Search: true})
			s.setContent(tc.text)
			s.searchQuery, s.replaceValue = tc.query, tc.replacement
			p := s.buildReplaceEdit(sh, false, 1)
			if tc.name == "wrap" {
				s.Reveal(Position{Column: 4})
			}
			replaceKey(p, sh, "enter")
			beforeSeq := s.editSeq
			act := replaceKey(p, sh, "enter")
			if s.Text() != tc.want || s.curX != tc.caret || s.selectionActive() != tc.selected {
				t.Fatalf("text=%q caret=%d selection=%q", s.Text(), s.curX, s.selectedText())
			}
			if tc.name == "identical" && (s.dirty || len(s.undoStack) != 0 || act.Msg != nil || beforeSeq != s.editSeq) {
				t.Fatal("identical replacement changed content/history")
			}
		})
	}
}

func TestReplaceRejectsUnrelatedSelectionAndMissingQueries(t *testing.T) {
	for _, query := range []string{"", "absent", "foo"} {
		s, sh := newEditor(Opts{Search: true})
		s.setContent("foo bar")
		s.searchQuery, s.replaceValue = query, "baz"
		selectRange(s, 0, 4, 0, 7)
		p := s.buildReplaceEdit(sh, false, 1)
		replaceKey(p, sh, "enter")
		if s.Text() != "foo bar" || s.dirty || len(s.undoStack) != 0 {
			t.Fatalf("query %q replaced an unrelated selection", query)
		}
		if query == "foo" && s.selectedText() != "foo" {
			t.Fatal("Enter should select a current match")
		}
	}
}

func TestReplaceNavigationAndFieldEditing(t *testing.T) {
	for _, field := range []int{0, 1} {
		s, sh := newEditor(Opts{Search: true})
		s.setContent("foo foo")
		s.searchQuery, s.replaceValue = "foo", "bar"
		p := s.buildReplaceEdit(sh, false, field)
		for _, chord := range []string{"down", "up", "alt+=", "alt+-", "f3", "shift+f3"} {
			replaceKey(p, sh, chord)
			if s.searchCurrent() < 0 || p.field != field || s.searchQuery != "foo" || s.replaceValue != "bar" || s.dirty || len(s.undoStack) != 0 {
				t.Fatalf("%s changed values/focus/history", chord)
			}
		}
		before := s.CursorPosition()
		replaceKey(p, sh, "left")
		replaceKey(p, sh, "X")
		if s.CursorPosition() != before || p.inputs[field].Value() != []string{"foXo", "baXr"}[field] {
			t.Fatal("left/right must edit the input, not move candidates")
		}
		replaceKey(p, sh, "shift+tab")
		if p.field != 1-field {
			t.Fatal("shift+tab did not swap fields")
		}
	}
}

func TestReplaceSelectionSeedRetentionAndOptIn(t *testing.T) {
	s, sh := newEditor(Opts{Search: true})
	s.setContent("foo bar")
	selectRange(s, 0, 4, 0, 7)
	p := s.buildReplaceEdit(sh, true, 0)
	if s.searchQuery != "bar" || p.field != 0 {
		t.Fatal("direct opening must seed a one-line selection and focus Find")
	}
	replaceKey(p, sh, "tab")
	replaceKey(p, sh, "baz")
	replaceKey(p, sh, "esc")
	if s.searchEditing || !s.replaceMode || s.searchBarHeight() != editorReplaceBarH || !strings.Contains(ansi.Strip(s.searchBar()), "replace: baz") {
		t.Fatal("Escape did not retain the two-row bar")
	}
	find := s.buildSearchEdit(sh, false)
	if s.replaceMode || find.Value() != "bar" || s.replaceValue != "baz" {
		t.Fatal("Find conversion lost values")
	}
	s.searchQuery = ""
	p = s.buildReplaceEdit(sh, false, 0)
	replaceKey(p, sh, "esc")
	if s.searchBarVisible() || s.replaceValue != "baz" {
		t.Fatal("an empty query must hide the unfocused bar, retaining the replacement")
	}
	disabled, _ := newEditor(Opts{})
	if act := editorSearchKey(disabled, sh, "ctrl+r"); act.Msg != nil || act.Cmd != nil {
		t.Fatal("replace must be opt-in with Search")
	}
	for _, binding := range disabled.HelpBindings() {
		if core.MatchKey("ctrl+r", binding) {
			t.Fatal("disabled search advertises replace")
		}
	}
}

func TestReplaceLayoutResizeAndMouse(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		for _, border := range []bool{false, true} {
			s, sh := newEditor(Opts{Search: true, Border: border})
			s.SetEmbedded(embedded)
			s.SetPaneOrigin(7, 4)
			s.setContent("foo foo")
			s.searchQuery, s.replaceValue = "foo", strings.Repeat("long", 20)
			p := s.buildReplaceEdit(sh, false, 0)
			for _, width := range []int{60, 24, 12} {
				s.SetSize(sh, width, 10)
				p.SetSize(sh, 100, 20)
				for _, view := range []string{s.View(sh), p.View(sh)} {
					if got := lipgloss.Width(view); got != width {
						t.Fatalf("width=%d want %d embedded=%v border=%v", got, width, embedded, border)
					}
				}
				if lipgloss.Height(s.View(sh)) != 10 || lipgloss.Height(p.View(sh)) != 4 || s.lastSearchBarH != 4 {
					t.Fatal("replace changed outer geometry or reserved the wrong height")
				}
				x, y := p.OverlayPos(width, 4)
				if x != 7 || y != 10 {
					t.Fatalf("resized anchor=(%d,%d), want (7,10)", x, y)
				}
				p.Update(sh, tea.MouseClickMsg{X: x + 2, Y: y + 2, Button: tea.MouseLeft})
				if p.field != 1 {
					t.Fatal("click did not focus Replace")
				}
				replaceKey(p, sh, "esc")
				mx, my := x+2, y+2
				if embedded {
					mx, my = mx-7, my-4
				}
				_, act := s.Update(sh, tea.MouseClickMsg{X: mx, Y: my, Button: tea.MouseLeft})
				if act.Msg == nil || !s.searchEditing || !s.replaceMode {
					t.Fatal("click did not reopen retained replace")
				}
			}
		}
	}
}

func TestReplaceRevealsCandidateAndSchedulesHighlight(t *testing.T) {
	hl := &countingHL{}
	s, sh := newEditor(Opts{Search: true, Highlighter: hl, Wrap: true})
	s.setContent(strings.Repeat("long line that wraps to several display rows\n", 30) + "foo foo")
	s.SetSize(sh, 20, 12)
	s.searchQuery, s.replaceValue = "foo", "bar"
	p := s.buildReplaceEdit(sh, false, 1)
	s.SetSize(sh, 20, 12)
	replaceKey(p, sh, "enter")
	if row := s.wrapRowForCursor(); s.curY != 30 || row < s.scrY || row >= s.scrY+s.h {
		t.Fatal("first Enter did not reveal the off-screen candidate")
	}
	act := replaceKey(p, sh, "enter")
	if act.Cmd == nil || s.curX != 4 || !s.wrap || !s.searchEditing {
		t.Fatal("replacement did not advance and schedule highlight while keeping focus")
	}
	// Let the scheduled wake parse immediately when its broadcast is delivered.
	s.hlChanged = time.Now().Add(-s.highlightDelay())
	msg := act.Cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			if cmd != nil {
				msg = cmd()
			}
		}
	}
	action, ok := msg.(core.Action)
	if !ok {
		t.Fatalf("highlight wake = %T, want broadcast action", msg)
	}
	core.DrainBroadcasts(action, func(payload any) core.Action { return s.Receive(sh, payload) })
	if hl.last != s.Text() || s.hlSeq != s.editSeq {
		t.Fatal("highlight did not catch up beneath the replace overlay")
	}
	assertRowGeometry(t, s, "replace under soft wrapping")
}
