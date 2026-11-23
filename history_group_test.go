package editor

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/brohd11/bubblestack/core"

	tea "charm.land/bubbletea/v2"
)

func TestEditorHistoryGroupingWindow(t *testing.T) {
	for _, gap := range []time.Duration{499 * time.Millisecond, 500 * time.Millisecond, 501 * time.Millisecond} {
		t.Run(gap.String(), func(t *testing.T) {
			s, _ := newEditor(Opts{})
			advance := historyTestClock(s)
			typeRunes(s, 'a')
			advance(gap)
			typeRunes(s, 'b')
			undoEditor(s)
			want := "a"
			if gap < 500*time.Millisecond {
				want = ""
			}
			if s.Text() != want {
				t.Fatalf("undo after %v gap = %q, want %q", gap, s.Text(), want)
			}
			redoEditor(s)
			if s.Text() != "ab" || s.curX != 2 || !s.Dirty() {
				t.Fatalf("redo = %q cursor=%d dirty=%v", s.Text(), s.curX, s.Dirty())
			}
		})
	}
}

func TestEditorHistoryTypingWindowRollsAcrossSpacesAndUnicode(t *testing.T) {
	s, _ := newEditor(Opts{})
	advance := historyTestClock(s)
	for _, r := range "hello 世界!" {
		typeRunes(s, r)
		advance(400 * time.Millisecond)
	}
	if len(s.undoStack) != 1 {
		t.Fatalf("typing across words = %d groups, want 1", len(s.undoStack))
	}
	undoEditor(s)
	if s.Text() != "" || s.curX != 0 || s.Dirty() {
		t.Fatalf("undo = %q cursor=%d dirty=%v", s.Text(), s.curX, s.Dirty())
	}
	redoEditor(s)
	if s.Text() != "hello 世界!" || s.curX != 9 {
		t.Fatalf("redo = %q cursor=%d", s.Text(), s.curX)
	}
}

func TestEditorHistoryGroupsDirectionalDeletionAndLineJoins(t *testing.T) {
	for _, backward := range []bool{false, true} {
		s, _ := newEditor(Opts{})
		historyTestClock(s)
		s.SetText("ab\n世界")
		keys, want := []string{"delete", "ctrl+d", "delete"}, "世界"
		if backward {
			s.Reveal(Position{Line: 1, Column: 2})
			keys, want = []string{"backspace", "backspace", "backspace"}, "ab"
		}
		before := s.historyState()
		for _, k := range keys {
			s.key(nil, keyMsg(k))
		}
		if s.Text() != want || len(s.undoStack) != 1 {
			t.Fatalf("backward=%v: text=%q groups=%d", backward, s.Text(), len(s.undoStack))
		}
		after := s.historyState()
		undoEditor(s)
		if s.Text() != "ab\n世界" || s.historyState() != before || s.Dirty() {
			t.Fatalf("undo backward=%v: text=%q state=%+v", backward, s.Text(), s.historyState())
		}
		redoEditor(s)
		if s.Text() != want || s.historyState() != after {
			t.Fatalf("redo backward=%v: text=%q state=%+v", backward, s.Text(), s.historyState())
		}
	}
}

func TestEditorHistoryChangingEditKindSplitsGroups(t *testing.T) {
	s, _ := newEditor(Opts{})
	historyTestClock(s)
	s.SetText("abcd")
	s.Reveal(Position{Column: 2})
	for _, k := range []string{"backspace", "delete", "X"} {
		s.key(nil, keyMsg(k))
	}
	for _, want := range []string{"ad", "acd", "abcd"} {
		undoEditor(s)
		if s.Text() != want {
			t.Fatalf("undo = %q, want %q", s.Text(), want)
		}
	}
}

func TestEditorHistoryInteractionBoundaries(t *testing.T) {
	for name, boundary := range map[string]func(*Screen, *core.Shared){
		"navigation away and back": func(s *Screen, _ *core.Shared) {
			s.key(nil, keyMsg("left"))
			s.key(nil, keyMsg("right"))
		},
		"navigation at boundary": func(s *Screen, _ *core.Shared) { s.key(nil, keyMsg("end")) },
		"external reveal":        func(s *Screen, _ *core.Shared) { s.Reveal(Position{Column: 1}) },
		"external selection": func(s *Screen, _ *core.Shared) {
			s.SelectRange(Range{Start: Position{Column: 1}, End: Position{Column: 1}})
		},
		"pane blur":     func(s *Screen, _ *core.Shared) { s.SetFocused(false); s.SetFocused(true) },
		"terminal blur": func(s *Screen, sh *core.Shared) { s.Update(sh, tea.BlurMsg{}) },
		"click at caret": func(s *Screen, sh *core.Shared) {
			s.Update(sh, tea.MouseClickMsg{X: 1, Y: s.titleH(), Button: tea.MouseLeft})
		},
		"select and clear": func(s *Screen, _ *core.Shared) {
			s.key(nil, keyMsg("ctrl+a"))
			s.key(nil, keyMsg("end"))
		},
		"copy":          func(s *Screen, _ *core.Shared) { s.copyOrCut(false) },
		"paste request": func(s *Screen, _ *core.Shared) { pasteClipboardCmd(s) },
		"search open":   func(s *Screen, sh *core.Shared) { s.buildSearchEdit(sh, false) },
		"replace open":  func(s *Screen, sh *core.Shared) { s.buildReplaceEdit(sh, false, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			s, sh := newEditor(Opts{})
			historyTestClock(s)
			typeRunes(s, 'a')
			boundary(s, sh)
			typeRunes(s, 'b')
			undoEditor(s)
			if s.Text() != "a" {
				t.Fatalf("undo after boundary = %q, want a", s.Text())
			}
		})
	}
}

func TestEditorHistoryAtomicEditsSeparateSurroundingTyping(t *testing.T) {
	for name, atomic := range map[string]func(*Screen, *core.Shared){
		"enter":           func(s *Screen, _ *core.Shared) { s.key(nil, keyMsg("enter")) },
		"tab":             func(s *Screen, _ *core.Shared) { s.key(nil, keyMsg("tab")) },
		"bracketed paste": func(s *Screen, sh *core.Shared) { s.Update(sh, tea.PasteMsg{Content: "X"}) },
		"clipboard paste": func(s *Screen, sh *core.Shared) {
			s.Update(sh, editorPastedMsg{target: s, text: "X"})
		},
		"external edit": func(s *Screen, _ *core.Shared) {
			s.ReplaceRange(Range{Start: Position{Column: 1}, End: Position{Column: 1}}, "X")
		},
		"completion": func(s *Screen, _ *core.Shared) {
			s.ApplyCompletion(CompletionEdit{Range: Range{Start: Position{Column: 1}, End: Position{Column: 1}}, Text: "X"})
		},
		"auto pair":   func(s *Screen, _ *core.Shared) { typeRunes(s, '(') },
		"word delete": func(s *Screen, _ *core.Shared) { s.key(nil, keyMsg("ctrl+w")) },
		"selection replacement": func(s *Screen, _ *core.Shared) {
			s.SelectRange(Range{End: Position{Column: 1}})
			typeRunes(s, 'X')
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, sh := newEditor(editorTestPairOpts("x.go"))
			historyTestClock(s)
			typeRunes(s, 'a')
			atomic(s, sh)
			middle := s.Text()
			typeRunes(s, 'b')
			if len(s.undoStack) != 3 {
				t.Fatalf("history = %d groups, want 3", len(s.undoStack))
			}
			undoEditor(s)
			if s.Text() != middle {
				t.Fatalf("undo typing = %q, want %q", s.Text(), middle)
			}
			undoEditor(s)
			if s.Text() != "a" {
				t.Fatalf("undo atomic edit = %q, want a", s.Text())
			}
			undoEditor(s)
			if s.Text() != "" {
				t.Fatalf("undo initial typing = %q", s.Text())
			}
		})
	}
}

func TestEditorHistoryPairedDeletionSeparatesBackspaces(t *testing.T) {
	s, _ := newEditor(editorTestPairOpts("x.go"))
	historyTestClock(s)
	s.SetText("ab(cd)")
	s.Reveal(Position{Column: 5})
	s.key(nil, keyMsg("backspace")) // d
	s.key(nil, keyMsg("backspace")) // c, grouped with d
	s.key(nil, keyMsg("backspace")) // ()
	s.key(nil, keyMsg("backspace")) // b
	for _, want := range []string{"ab", "ab()", "ab(cd)"} {
		undoEditor(s)
		if s.Text() != want {
			t.Fatalf("undo = %q, want %q", s.Text(), want)
		}
	}
}

func TestEditorHistorySnippetNavigationEndsGroup(t *testing.T) {
	s, _ := newEditor(Opts{})
	historyTestClock(s)
	if !s.ApplyCompletion(CompletionEdit{
		Text: "ab",
		Stops: []CompletionStop{
			{Index: 1, Start: 1, End: 1},
			{Index: 0, Start: 1, End: 1},
		},
	}) {
		t.Fatal("snippet rejected")
	}
	typeRunes(s, 'X')
	s.key(nil, keyMsg("tab")) // final stop rebases to the current caret, but still ends the group
	typeRunes(s, 'Y')
	undoEditor(s)
	if s.Text() != "aXb" {
		t.Fatalf("snippet navigation joined typing groups: %q", s.Text())
	}
	undoEditor(s)
	if s.Text() != "ab" {
		t.Fatalf("undo first stop = %q, want ab", s.Text())
	}
}

func TestEditorHistorySaveRequestsEndGroupBeforeSnapshot(t *testing.T) {
	for _, saveAs := range []bool{false, true} {
		s, sh := newEditor(Opts{Path: filepath.Join(t.TempDir(), "pending.txt"), TrackDiskChanges: true})
		historyTestClock(s)
		typeRunes(s, 'a')
		if saveAs {
			s.SaveAs(sh)
		} else {
			s.Save(sh) // leave the disk check pending, before any snapshot is captured
		}
		typeRunes(s, 'b')
		undoEditor(s)
		if s.Text() != "a" {
			t.Fatalf("saveAs=%v: request failed to split typing: %q", saveAs, s.Text())
		}
	}
}

func TestEditorHistorySaveBoundaryAndInFlightEdits(t *testing.T) {
	s, sh := newEditor(Opts{Path: filepath.Join(t.TempDir(), "group.txt")})
	historyTestClock(s)
	typeRunes(s, 'a')
	typeRunes(s, 'b')
	cmd := s.saveCmd()
	typeRunes(s, 'c')
	s.Update(sh, cmd())
	typeRunes(s, 'd') // save-result delivery must not split c and d
	undoEditor(s)
	if s.Text() != "ab" || s.Dirty() {
		t.Fatalf("undo to save = %q dirty=%v", s.Text(), s.Dirty())
	}
	undoEditor(s)
	if s.Text() != "" || !s.Dirty() {
		t.Fatalf("undo past save = %q dirty=%v", s.Text(), s.Dirty())
	}
	redoEditor(s)
	if s.Text() != "ab" || s.Dirty() {
		t.Fatalf("redo to save = %q dirty=%v", s.Text(), s.Dirty())
	}
	redoEditor(s)
	if s.Text() != "abcd" || !s.Dirty() {
		t.Fatalf("redo after save = %q dirty=%v", s.Text(), s.Dirty())
	}
}

func TestEditorHistoryRedoEndsGroup(t *testing.T) {
	s, _ := newEditor(Opts{})
	historyTestClock(s)
	typeRunes(s, 'a')
	undoEditor(s)
	redoEditor(s)
	typeRunes(s, 'b')
	undoEditor(s)
	if s.Text() != "a" {
		t.Fatalf("new typing joined redone group: %q", s.Text())
	}
}

func TestEditorHistoryNoOpDoesNotRefreshTimestamp(t *testing.T) {
	s, _ := newEditor(Opts{})
	advance := historyTestClock(s)
	s.SetText("x")
	s.key(nil, keyMsg("delete"))
	advance(400 * time.Millisecond)
	s.key(nil, keyMsg("delete"))
	if len(s.undoStack) != 1 || s.historyLastEdit != time.Unix(1000, 0) {
		t.Fatal("a no-op delete created history or refreshed the last edit time")
	}
}

func TestEditorHistoryBackgroundAndViewportChangesKeepGroup(t *testing.T) {
	s, sh := newEditor(Opts{})
	historyTestClock(s)
	typeRunes(s, 'a')
	s.Update(sh, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	s.Update(sh, tea.MouseMotionMsg{X: 1, Y: 1})
	s.SetSize(sh, 60, 15)
	s.View(sh)
	s.Update(sh, editorPastedMsg{target: &Screen{}, text: "ignored"})
	typeRunes(s, 'b')
	undoEditor(s)
	if s.Text() != "" {
		t.Fatalf("background/viewport changes split typing: %q", s.Text())
	}
}

func TestEditorHistoryGroupFoldsIntoOneChange(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		at   Position
		keys []string
		want string
	}{
		"typing":    {"", Position{}, []string{"a", "b", "c"}, "abc"},
		"backspace": {"ab\ncd", Position{Line: 1, Column: 2}, []string{"backspace", "backspace", "backspace", "backspace"}, "a"},
		"delete":    {"ab\ncd", Position{}, []string{"delete", "ctrl+d", "delete", "delete"}, "d"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newEditor(Opts{})
			historyTestClock(s)
			s.SetText(tc.text)
			s.Reveal(tc.at)
			before := s.historyState()
			for _, k := range tc.keys {
				s.key(nil, keyMsg(k))
			}
			if s.Text() != tc.want || len(s.undoStack) != 1 || len(s.undoStack[0].changes) != 1 {
				t.Fatalf("text=%q groups=%d changes=%d", s.Text(), len(s.undoStack), len(s.undoStack[0].changes))
			}
			after := s.historyState()
			undoEditor(s)
			if s.Text() != tc.text || s.historyState() != before {
				t.Fatalf("undo = %q state=%+v", s.Text(), s.historyState())
			}
			redoEditor(s)
			if s.Text() != tc.want || s.historyState() != after {
				t.Fatalf("redo = %q state=%+v", s.Text(), s.historyState())
			}
		})
	}
}
