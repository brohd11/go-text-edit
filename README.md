# go-text-edit

The text editor screen for [bubblestack](https://github.com/brohd11/bubblestack) apps, and the
editor behind [gote](https://github.com/brohd11/gote). Package `editor` offers syntax highlighting,
undo, block indent, comment toggling, find/replace, LSP-shaped completion and edits, and host sign
columns, built from bubblestack's shared components (MenuScreen, LineEditScreen,
DialogScreen, Frame).

```go
import editor "github.com/brohd11/go-text-edit"
```

Start at `editor.New` and `editor.Opts`.

Undo groups consecutive typing, including spaces and punctuation, until a pause of
500 ms. Repeated backspaces and forward deletes group separately. Navigation,
selection changes, focus loss, and saving end the current group. Paste, completion,
indentation, comment toggles, selection replacement, and automatic pair insertion or
deletion each remain separate undo steps. Edits are recorded immediately; undo is
available while typing, and redo restores the same groups.

`Opts.Search` enables Ctrl+F find and Ctrl+R replace. Replace has Find and Replace fields;
Tab swaps them, Up/Down and Alt+-/= or Shift+F3/F3 select matches, and Enter selects a
candidate or replaces the selected match and advances. Esc returns to the buffer while
retaining both fields. Hosts can receive `BufferChangedMsg` broadcasts to refresh previews
and language tools after a replacement while the overlay remains focused.

Split out of `bubblestack/components/editor` on 2026-10-09; the API is unchanged, only the import
path moved.
