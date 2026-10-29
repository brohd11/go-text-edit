package editor

import "testing"

func TestEditorWordNavExpression(t *testing.T) {
	const line = `var marg = ui.margin_container().name("M").margin(20).full_rect().node()`
	for _, tc := range []struct {
		name     string
		keys     []string
		backward bool
		prefixes []string
	}{
		{
			name: "forward",
			keys: []string{"alt+right", "ctrl+right", "alt+f", "ctrl+shift+right"},
			prefixes: []string{
				`var`,
				`var marg`,
				`var marg = ui`,
				`var marg = ui.margin_container`,
				`var marg = ui.margin_container().name`,
				`var marg = ui.margin_container().name("M`,
				`var marg = ui.margin_container().name("M").margin`,
				`var marg = ui.margin_container().name("M").margin(20`,
				`var marg = ui.margin_container().name("M").margin(20).full_rect`,
				`var marg = ui.margin_container().name("M").margin(20).full_rect().node`,
				line,
			},
		},
		{
			name:     "backward",
			keys:     []string{"alt+left", "ctrl+left", "alt+b", "ctrl+shift+left"},
			backward: true,
			prefixes: []string{
				`var marg = ui.margin_container().name("M").margin(20).full_rect().`,
				`var marg = ui.margin_container().name("M").margin(20).`,
				`var marg = ui.margin_container().name("M").margin(`,
				`var marg = ui.margin_container().name("M").`,
				`var marg = ui.margin_container().name("`,
				`var marg = ui.margin_container().`,
				`var marg = ui.`,
				`var marg = `,
				`var `,
				``,
			},
		},
	} {
		for _, chord := range tc.keys {
			t.Run(tc.name+"/"+chord, func(t *testing.T) {
				s, _ := newEditor(Opts{})
				s.setContent(line)
				if tc.backward {
					s.curX = len([]rune(line))
				}
				for i, prefix := range tc.prefixes {
					s.key(nil, keyMsg(chord))
					if want := len([]rune(prefix)); s.curY != 0 || s.curX != want || s.wantX != want {
						t.Fatalf("step %d: cursor (%d,%d), goal %d; want (0,%d)", i+1, s.curY, s.curX, s.wantX, want)
					}
					wantSelection := ""
					if chord == "ctrl+shift+right" {
						wantSelection = prefix
					} else if chord == "ctrl+shift+left" {
						wantSelection = line[len(prefix):]
					}
					if got := s.selectedText(); got != wantSelection {
						t.Fatalf("step %d: selected %q, want %q", i+1, got, wantSelection)
					}
				}
				if got := s.Text(); got != line || s.dirty {
					t.Fatalf("movement changed the buffer: %q, dirty=%v", got, s.dirty)
				}
			})
		}
	}
}

func TestEditorWordNavBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name              string
		text              string
		from, left, right textPos
	}{
		{"inside word", "foo.bar", textPos{0, 1}, textPos{0, 0}, textPos{0, 3}},
		{"inside punctuation", "foo...bar", textPos{0, 4}, textPos{0, 0}, textPos{0, 9}},
		{"mixed separators", " foo ...\t bar ", textPos{0, 7}, textPos{0, 1}, textPos{0, 13}},
		{"unicode identifier", "_id2_é猫.foo", textPos{0, 4}, textPos{0, 0}, textPos{0, 7}},
		{"unicode whitespace", "é\u00a0\u2003猫", textPos{0, 2}, textPos{0, 0}, textPos{0, 4}},
		{"symbols delimit", "foo-#bar", textPos{0, 4}, textPos{0, 0}, textPos{0, 8}},
		{"only separators", " .()\t ", textPos{0, 3}, textPos{0, 0}, textPos{0, 6}},
		{"leading separators", " .foo", textPos{0, 1}, textPos{0, 0}, textPos{0, 5}},
		{"trailing separators", "foo. ", textPos{0, 4}, textPos{0, 0}, textPos{0, 5}},
		{"buffer start", "foo.bar", textPos{0, 0}, textPos{0, 0}, textPos{0, 3}},
		{"buffer end", "foo.bar", textPos{0, 7}, textPos{0, 4}, textPos{0, 7}},
		{"line start", "one\n  two", textPos{1, 0}, textPos{0, 3}, textPos{1, 5}},
		{"line end", "one \n  two", textPos{0, 4}, textPos{0, 0}, textPos{1, 0}},
		{"stop before newline", "one. \n  two", textPos{0, 3}, textPos{0, 0}, textPos{0, 5}},
		{"stop after newline", "one\n .two", textPos{1, 2}, textPos{1, 0}, textPos{1, 5}},
		{"empty middle line", "one\n\ntwo", textPos{1, 0}, textPos{0, 3}, textPos{2, 0}},
		{"empty buffer", "", textPos{}, textPos{}, textPos{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, direction := range []struct {
				key  string
				want textPos
			}{{"alt+b", tc.left}, {"alt+f", tc.right}} {
				s, _ := newEditor(Opts{})
				s.setContent(tc.text)
				s.curY, s.curX = tc.from.y, tc.from.x
				s.key(nil, keyMsg(direction.key))
				if got := (textPos{s.curY, s.curX}); got != direction.want {
					t.Errorf("%s: cursor %v, want %v", direction.key, got, direction.want)
				}
			}
		})
	}
}

func TestEditorForwardWordDeleteBoundaries(t *testing.T) {
	for _, chord := range []string{"alt+delete", "alt+d"} {
		for _, tc := range []struct {
			name string
			text string
			from textPos
			want string
		}{
			{"word", "foo.bar baz", textPos{0, 0}, ".bar baz"},
			{"punctuation and word", "foo().bar baz", textPos{0, 3}, "foo baz"},
			{"inside word", "foo.bar baz", textPos{0, 5}, "foo.b baz"},
			{"spaces and word", "foo \t bar baz", textPos{0, 3}, "foo baz"},
			{"mixed separators", "foo .\t() bar baz", textPos{0, 4}, "foo  baz"},
			{"unicode", "é.\u2003猫_2 end", textPos{0, 1}, "é end"},
			{"trailing separators", "foo(). ", textPos{0, 3}, "foo"},
			{"only separators", " .()\t ", textPos{}, ""},
			{"stop before newline", "foo(). \nbar", textPos{0, 3}, "foo\nbar"},
			{"join newline", "foo\n  bar", textPos{0, 3}, "foo  bar"},
			{"empty line", "foo\n\nbar", textPos{1, 0}, "foo\nbar"},
			{"buffer end", "foo", textPos{0, 3}, "foo"},
			{"empty buffer", "", textPos{}, ""},
		} {
			t.Run(chord+"/"+tc.name, func(t *testing.T) {
				s, _ := newEditor(Opts{})
				s.setContent(tc.text)
				s.curY, s.curX = tc.from.y, tc.from.x
				s.key(nil, keyMsg(chord))
				if got := s.Text(); got != tc.want {
					t.Fatalf("buffer %q, want %q", got, tc.want)
				}
				if got := (textPos{s.curY, s.curX}); got != tc.from {
					t.Fatalf("cursor %v, want %v", got, tc.from)
				}
				s.key(nil, keyMsg("ctrl+z"))
				if got := s.Text(); got != tc.text || (textPos{s.curY, s.curX}) != tc.from {
					t.Fatalf("undo: buffer %q, cursor (%d,%d); want %q, %v", got, s.curY, s.curX, tc.text, tc.from)
				}
				s.key(nil, keyMsg("ctrl+y"))
				if got := s.Text(); got != tc.want {
					t.Fatalf("redo: buffer %q, want %q", got, tc.want)
				}
			})
		}
	}
}
