package editor

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/brohd11/bubblestack/components"
	"github.com/brohd11/bubblestack/core"
	"github.com/charmbracelet/x/ansi"
)

const editorReplaceBarH = 4 // two inputs and the rounded box's borders

// BufferChangedMsg notifies hosts after an editor-owned overlay changes a buffer.
// Ordinary editor keystrokes still refresh through the host's Update path; this
// broadcast lets a host refresh previews and language tools while an overlay stays up.
type BufferChangedMsg struct{ Editor *Screen }

// The overlay sends this directly through its owner's Update so replacement shares
// normal editing's highlight scheduling as well as its buffer/history machinery.
type editorReplaceMsg struct{}

var replaceHelp = []key.Binding{
	key.NewBinding(key.WithKeys("tab", "shift+tab"), key.WithHelp("tab", "swap fields")),
	key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "prev/next match")),
	editorSearchPrevKey, editorSearchNextKey,
	key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select/replace")),
	key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "done")),
}

// replaceScreen owns only input focus; the editor retains both values and matches.
// It replaces the find overlay rather than stacking another modal above it.
type replaceScreen struct {
	owner  *Screen
	sh     *core.Shared
	inputs [2]textinput.Model
	field  int
	termW  int
}

var _ core.Overlayer = (*replaceScreen)(nil)
var _ core.OverlayPositioner = (*replaceScreen)(nil)
var _ core.Filterer = (*replaceScreen)(nil)

func (s *Screen) buildReplaceEdit(sh *core.Shared, seedSelection bool, field int) *replaceScreen {
	s.endHistoryGroup()
	if selected := s.selectedText(); seedSelection && selected != "" && !strings.ContainsRune(selected, '\n') {
		s.searchQuery = selected
	}
	s.replaceMode, s.searchEditing = true, true
	p := &replaceScreen{owner: s, sh: sh, field: field}
	for i, prompt := range []string{"find: ", "replace: "} {
		input := textinput.New()
		input.Prompt = prompt
		styles := input.Styles()
		styles.Cursor.Blink = false
		input.SetStyles(styles)
		p.inputs[i] = input
	}
	p.inputs[0].SetValue(s.searchQuery)
	p.inputs[1].SetValue(s.replaceValue)
	for i := range p.inputs {
		p.inputs[i].SetCursor(len([]rune(p.inputs[i].Value())))
	}
	p.focus(field)
	return p
}

func (p *replaceScreen) focus(field int) {
	p.inputs[p.field].Blur()
	p.field = field
	p.inputs[field].Focus()
}

func (p *replaceScreen) Init(*core.Shared) tea.Cmd    { return nil }
func (p *replaceScreen) IsOverlay() bool              { return true }
func (p *replaceScreen) Filtering() bool              { return true }
func (p *replaceScreen) HelpView(*core.Shared) string { return "" }

func (p *replaceScreen) SetSize(sh *core.Shared, width, _ int) {
	p.sh, p.termW = sh, width
}

// Geometry follows the owner, which the router re-sizes before the overlay. That
// keeps both rendering and mouse targets pinned to the pane after a resize.
func (p *replaceScreen) geometry() (x, y, width int) {
	x, y, width, h := p.owner.paneGeometry(p.sh)
	if width == 0 {
		width = p.owner.paneW()
	}
	if p.termW > 0 {
		width = min(width, p.termW)
		x = max(0, min(x, p.termW-width))
	}
	y += max(h-editorReplaceBarH, 0)
	return x, y, width
}

func (p *replaceScreen) OverlayPos(int, int) (int, int) {
	x, y, _ := p.geometry()
	return x, y
}

func (p *replaceScreen) Update(sh *core.Shared, msg tea.Msg) (core.Screen, core.Action) {
	if km, ok := msg.(tea.KeyPressMsg); ok {
		k := p.owner.KeyName(km)
		switch k {
		case "esc":
			p.owner.searchEditing = false
			return p, core.Pop()
		case "ctrl+f":
			return p, core.Replace(p.owner.buildSearchEdit(sh, false))
		case "ctrl+r":
			return p, core.Action{}
		case "tab", "shift+tab":
			p.focus(1 - p.field)
			return p, core.Action{}
		case "enter":
			_, act := p.owner.Update(sh, editorReplaceMsg{})
			return p, act
		case "up":
			p.owner.searchStep(-1)
			return p, core.Action{}
		case "down":
			p.owner.searchStep(1)
			return p, core.Action{}
		}
		if p.owner.searchNavigationKey(k) {
			return p, core.Action{}
		}
	}
	if mc, ok := msg.(tea.MouseClickMsg); ok && mc.Button == tea.MouseLeft {
		x, y, width := p.geometry()
		if mc.X >= x && mc.X < x+width {
			row := mc.Y - y - 1
			if row == 0 || row == 1 {
				contentW := max(width-4, 0)
				trailerW := p.owner.searchTrailerFit(contentW)
				left := x + 2 + contentW - trailerW
				if row == 0 && trailerW > 0 && mc.X >= left && mc.X < left+trailerW {
					p.owner.searchStep(p.owner.searchButtonAt(mc.X - left))
				} else {
					p.focus(row)
				}
				return p, core.Action{}
			}
		}
	}
	var cmd tea.Cmd
	p.inputs[p.field], cmd = p.inputs[p.field].Update(msg)
	p.owner.searchQuery = p.inputs[0].Value()
	p.owner.replaceValue = p.inputs[1].Value()
	return p, core.Async(cmd)
}

func (p *replaceScreen) View(*core.Shared) string {
	_, _, width := p.geometry()
	contentW := max(width-4, 0)
	trailerW := p.owner.searchTrailerFit(contentW)
	rows := make([]string, 2)
	for i := range p.inputs {
		inputW := contentW
		if i == 0 && trailerW > 0 {
			inputW -= trailerW + 1
		}
		inner := max(inputW-lipgloss.Width(p.inputs[i].Prompt)-1, 1)
		if p.inputs[i].Width() != inner {
			p.inputs[i].SetWidth(inner)
			p.inputs[i].SetCursor(p.inputs[i].Position())
		}
		rows[i] = ansi.Truncate(p.inputs[i].View(), inputW, "…")
		if i == 0 && trailerW > 0 {
			rows[i] += strings.Repeat(" ", max(inputW-lipgloss.Width(rows[i]), 0)+1) + p.owner.searchTrailer()
		}
	}
	return components.LineEditBox().Width(contentW + 4).Render(strings.Join(rows, "\n"))
}

func (s *Screen) replaceCurrent() core.Action {
	current := s.searchCurrent()
	if current < 0 {
		s.selectSearchAt(textPos{s.curY, s.curX}, true)
		return core.Action{}
	}
	hit := s.searchHits[current]
	r := Range{Start: Position{hit.row, hit.from}, End: Position{hit.row, hit.to}}
	// An identical replacement is navigation, not a dirty buffer or undo entry.
	if s.selectedText() == s.replaceValue {
		s.selectSearchAt(textPos{hit.row, hit.to}, false)
		return core.Action{}
	}
	s.ReplaceRange(r, s.replaceValue)
	s.selectSearchAt(textPos{s.curY, s.curX}, false)
	return core.PropagateAll(BufferChangedMsg{Editor: s})
}

// selectSearchAt includes a match containing at only for Enter's first selection.
// After a replacement it starts at the insertion end, skipping newly inserted hits
// until navigation wraps. Unlike searchStep it includes a match starting at at.
func (s *Screen) selectSearchAt(at textPos, containing bool) {
	s.rebuildSearchMatches()
	if len(s.searchHits) == 0 {
		return
	}
	pick := s.searchHits[0]
	for _, hit := range s.searchHits {
		start, end := textPos{hit.row, hit.from}, textPos{hit.row, hit.to}
		if !posLess(start, at) || containing && !posLess(at, start) && posLess(at, end) {
			pick = hit
			break
		}
	}
	s.SelectRange(Range{Start: Position{pick.row, pick.from}, End: Position{pick.row, pick.to}})
}
