package editor

import (
	"image/color"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
)

// SetScrollbarSignColumn projects an enabled sign column's foreground colors onto
// the scrollbar track with heavy vertical strokes. An empty id disables it. The
// focused thumb keeps its color and thin stroke.
// Wrapped lines color their full display-row range; when signs share a track cell,
// the earliest buffer line wins. Sign glyphs and other style attributes are ignored.
func (s *Screen) SetScrollbarSignColumn(id string) {
	s.scrollbarSignColumn = id
}

// scrollbarSignColors builds the track once per render from the existing sign map
// and settled display rows. It does not scan unmarked buffer lines or run host work.
func (s *Screen) scrollbarSignColors() []color.Color {
	if s.scrollbarSignColumn == "" || s.h <= 0 {
		return nil
	}
	col := s.signColumns[s.scrollbarSignColumn]
	if col == nil || !col.shown || len(col.signs) == 0 {
		return nil
	}
	total := s.rowCount()
	if total <= s.h {
		return nil
	}
	colors := make([]color.Color, s.h)
	firstLine := make([]int, s.h)
	for line, sign := range col.signs {
		if line < 0 || line >= len(s.lines) || strings.TrimSpace(sign.Text) == "" {
			continue
		}
		fg := sign.Style.GetForeground()
		if _, unset := fg.(lipgloss.NoColor); fg == nil || unset {
			continue
		}
		start, end := line, line+1
		if s.wrap {
			start = sort.Search(len(s.wrapRows), func(i int) bool { return s.wrapRows[i].line >= line })
			end = sort.Search(len(s.wrapRows), func(i int) bool { return s.wrapRows[i].line > line })
		}
		if start == end {
			continue
		}
		for row, last := start*s.h/total, (end-1)*s.h/total; row <= last; row++ {
			if colors[row] == nil || line < firstLine[row] {
				colors[row], firstLine[row] = fg, line
			}
		}
	}
	return colors
}
