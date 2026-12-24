// Package view describes what a page of DeskSafe shows, as plain values (SPEC-gui AR-2). Pages
// (internal/app) return them, the window (internal/gui) draws them and calls the functions in them.
// It knows neither Windows nor the tools, so pages are tested without a window.
//
// Texts of buttons and labels mark their access key with &; Escape protects texts that come from
// files (SEC-7).
package view

import (
	"context"
	"image"
	"strings"
)

// Tone says how a text is meant; each has a color and a sign.
type Tone int

// The tones.
const (
	None Tone = iota
	OK
	Info
	Warning
	Problem
)

// Style is a font role.
type Style int

// The styles.
const (
	Body Style = iota
	Small
	Strong
	Title
	Mono
)

// Screen is all the window shows.
type Screen struct {
	Key     string // of the page; its scroll position is kept under it
	Nav     string // ID of the selected entry of the sidebar
	Title   string
	Caption string // of the window, if it isn't the title
	Desc    string
	Crumbs  []Crumb
	Blocks  []Block
	// Foot is the result line below the page (UI-5), nil for none.
	Foot *Foot
	// Keys are the shortcuts of the page: "Ctrl+O", "Del", "Alt+Up", "Esc", …
	Keys map[string]func()
	// Focus is the ID of the control that gets the focus when the page is shown.
	Focus string
	// Busy disables every control of the page; those of the result line stay (API-1).
	Busy bool
	// Drop takes files dropped on the window (DND-1).
	Drop func(paths []string)
}

// Crumb is a place above the title.
type Crumb struct {
	Text string
	Do   func()
}

// NavItem is an entry of the sidebar; one without ID is a heading.
type NavItem struct {
	ID, Text, Tip string
	Glyph         rune
	Do            func()
}

// Foot is the result line (UI-5).
type Foot struct {
	Tone Tone
	Text string
	Tip  string
	// Running shows a progress bar; Progress is 0 to 1, less than 0 while it isn't known.
	Running  bool
	Progress float64
	Buttons  []Button
}

// Block is a part of a page. Two pages with the same blocks and IDs are the same controls: they get
// new values, and focus, caret and selection stay (AR-3a).
type Block interface{ block() }

// Item is a part of a Row.
type Item interface{ item() }

// Button does something.
type Button struct {
	ID, Text, Tip string
	// Name is what screen readers say if Text doesn't tell enough.
	Name     string
	Do       func()
	Primary  bool
	Link     bool // looks like a link
	Disabled bool
}

// Label is a text between buttons and fields. Its access key leads to the field after it.
type Label struct {
	ID, Text, Tip string
	Quiet, Strong bool
	Tone          Tone
	// Fill lets it take the rest of the line; the text is then cut off with "…".
	Fill bool
}

// Space pushes what follows it to the right.
type Space struct{}

// Kind is what a field is.
type Kind int

// The kinds. A Secret's text is never read by the page: Front.Secret hands it over.
const (
	Edit Kind = iota
	Secret
	Choice
	Check
	Radio
)

// Option is a value of a Choice or Radio.
type Option struct{ Value, Text, Tip string }

// Field is something to fill in. The value of a Check is On or "".
type Field struct {
	ID       string
	Kind     Kind
	Text     string // of a Check
	Name     string // for screen readers, if no label stands before it
	Value    string
	Options  []Option
	Set      func(string)
	Enter    func() // Enter was pressed in it
	Cue, Tip string
	Width    int // in DIPs; 0 fills the line
	Disabled bool
}

// On is the value of a Check that is ticked.
const On = "1"

// Checked returns On or "".
func Checked(on bool) string {
	if on {
		return On
	}
	return ""
}

// Text is a paragraph; an empty one takes no room.
type Text struct {
	ID, Text string
	Tone     Tone
	Style    Style
	Quiet    bool
}

// Row is a line of items; they continue on the next line when there is no room.
type Row struct {
	ID    string
	Items []Item
}

// Form is a list of lines with their labels on the left.
type Form struct {
	ID    string
	Lines []Line
	Label int // width of the labels in DIPs, 0 for the usual
}

// Line is a line of a Form; Note stands below it.
type Line struct {
	Label string
	Items []Item
	Note  string
	Tone  Tone // of the note
}

// Facts are names and values that can be selected and copied.
type Facts struct {
	ID    string
	Items []Fact
}

// Fact is a value with its name.
type Fact struct {
	Name, Text string
	Mono       bool
	Tone       Tone
	Buttons    []Button
}

// Column is a column of a Table: Width in DIPs, and its share of what is left.
type Column struct {
	Title string
	Width int
	Grow  int
	Right bool
	Sort  bool
}

// Cell is a field of a Table. Path cuts it off at the start.
type Cell struct {
	Text   string
	Tone   Tone
	Quiet  bool
	Strong bool
	Path   bool
}

// Rec is a row of a Table.
type Rec struct {
	Cells []Cell
	Tip   string
}

// Table is a list of up to any number of rows: Row is asked only for those in sight (UI-8).
type Table struct {
	ID, Name string
	Columns  []Column
	Count    int
	Row      func(i int) Rec
	Selected []int
	Select   func([]int)
	Open     func(i int) // double click or Enter
	Sort     func(col int)
	SortCol  int // the column it is sorted by, -1 for none
	Desc     bool
	Single   bool
	Empty    string // shown while there are no rows
	Rows     int    // the least height in rows, 0 for the usual
}

// Tile is an entry of Tiles: a picture with its caption.
type Tile struct {
	Key     string // the same key is the same picture; "" for none
	W, H    int    // proportions of the picture, 0 if not known
	Rotate  int    // degrees it is shown turned
	Caption string
	Sub     string
	Badge   string
	Mark    Tone
	Name    string // for screen readers
	Tip     string
	Error   string // why there is no picture
}

// Tiles are pictures side by side (SPEC-preview section 7).
type Tiles struct {
	ID, Name string
	Count    int
	Tile     func(i int) Tile
	// Load returns what loads the picture of tile i; that runs beside the window's thread.
	Load     func(i int) func(ctx context.Context) (image.Image, error)
	Selected []int
	Select   func([]int)
	Open     func(i int)
	Move     func(to int) // the selection was dragged before tile to; nil if tiles can't be moved
	Size     int          // width of a tile in DIPs
	Empty    string
}

// Picture is one picture, fit into its place. A new Key loads a new one.
type Picture struct {
	ID, Key string
	Name    string
	Load    func(ctx context.Context) (image.Image, error)
	First   string // the key of a Tile whose picture is shown until this one is there
	Rotate  int
	Text    string // instead of a picture
	Height  int    // in DIPs, 0 to fill the page
}

// Card is an entry of Cards: a large button (DB-2).
type Card struct {
	ID, Title, Desc string
	Glyph           rune
	Do              func()
}

// Cards are cards side by side, in as many columns as fit.
type Cards struct {
	ID    string
	Cards []Card
}

// Beside puts Side in a narrow column at the right of Main. One table or picture that fills
// the page may be in Main.
type Beside struct {
	Main, Side []Block
	Width      int // of Side in DIPs, 0 for the usual
}

// Buttons are buttons below each other; those of one row share the width, an empty row is a gap.
type Buttons struct{ Rows [][]Button }

// Box is a border around blocks.
type Box struct {
	ID     string
	Blocks []Block
}

// Fold is a part that opens and closes.
type Fold struct {
	ID, Title string
	Open      bool
	Toggle    func()
	Blocks    []Block
}

// Progress is a bar with a value from 0 to 1, less than 0 while it isn't known.
type Progress struct {
	ID, Name string
	Value    float64
}

func (Text) block()     {}
func (Row) block()      {}
func (Form) block()     {}
func (Facts) block()    {}
func (Table) block()    {}
func (Tiles) block()    {}
func (Picture) block()  {}
func (Cards) block()    {}
func (Beside) block()   {}
func (Buttons) block()  {}
func (Box) block()      {}
func (Fold) block()     {}
func (Progress) block() {}

func (Button) item() {}
func (Label) item()  {}
func (Space) item()  {}
func (Field) item()  {}

// Question is asked in a dialog of its own.
type Question struct {
	Title, Text string
	// Buttons are the answers; Notes, if any, explain them. The answer is the index.
	Buttons, Notes []string
	Default        int
	// Cancel is the text of the button that answers -1, as Esc does; "" for none, Esc then answers -1 all the same.
	Cancel  string
	Warning bool
}

// Front is what pages need from the window. Its functions are called on the window's thread, except Post.
type Front interface {
	// Post runs f on the window's thread; any goroutine may call it.
	Post(f func())
	// Render shows the screen anew, soon.
	Render()
	// Ask shows q and calls answer later.
	Ask(q Question, answer func(int))
	// Menu shows a menu below the button id and calls chosen with an index, unless it is closed.
	Menu(id string, entries []string, chosen func(int))
	// Focus gives the control id the focus with the next Render.
	Focus(id string)
	// Secret returns what is typed in a Secret field and empties the field.
	Secret(id string) []byte
	// Copy puts text on the clipboard; a secret stays out of the clipboard history. It returns false if it
	// couldn't.
	Copy(text string, secret bool) bool
	// Close closes the window without asking.
	Close()
}

// Source is what the window shows and tells; internal/app implements it.
type Source interface {
	Nav() []NavItem
	Foot() []Button // at the bottom of the sidebar
	Screen() Screen
	// Closing is called when the user closes the window; the source calls Front.Close if it may.
	Closing()
	// Closed is called when the window is gone, also at the end of the Windows session.
	Closed()
	// Used is called when the user does something, Hidden when the window is minimized or shown again.
	Used()
	Hidden(hidden bool)
}

// Escape protects a text that comes from a file: its & are shown, not taken for access keys.
func Escape(s string) string { return strings.ReplaceAll(s, "&", "&&") }

// Plain is a text as it is shown, without the marks of access keys, and its access key in lower case, 0 for none.
func Plain(s string) (string, rune) {
	var out strings.Builder
	key, amp := rune(0), false
	for _, r := range s {
		if r == '&' && !amp {
			amp = true
			continue
		}
		if amp && r != '&' {
			key = []rune(strings.ToLower(string(r)))[0]
		}
		amp = false
		out.WriteRune(r)
	}
	return out.String(), key
}

// Walk calls f for every block, also those inside others, in the order they are shown. What is in a closed
// Fold isn't shown.
func Walk(blocks []Block, f func(Block)) {
	for _, b := range blocks {
		f(b)
		switch b := b.(type) {
		case Beside:
			Walk(b.Main, f)
			Walk(b.Side, f)
		case Box:
			Walk(b.Blocks, f)
		case Fold:
			if b.Open {
				Walk(b.Blocks, f)
			}
		}
	}
}

// ItemsOf returns all buttons, labels and fields of blocks.
func ItemsOf(blocks []Block) []Item {
	var out []Item
	Walk(blocks, func(b Block) {
		switch b := b.(type) {
		case Row:
			out = append(out, b.Items...)
		case Form:
			for _, l := range b.Lines {
				if l.Label != "" {
					out = append(out, Label{Text: l.Label})
				}
				out = append(out, l.Items...)
			}
		case Facts:
			for _, l := range b.Items {
				for _, x := range l.Buttons {
					out = append(out, x)
				}
			}
		case Buttons:
			for _, r := range b.Rows {
				for _, x := range r {
					out = append(out, x)
				}
			}
		}
	})
	return out
}

// ButtonOf finds a button of the screen.
func (s Screen) ButtonOf(id string) (Button, bool) {
	items := ItemsOf(s.Blocks)
	if s.Foot != nil {
		for _, b := range s.Foot.Buttons {
			items = append(items, b)
		}
	}
	for _, it := range items {
		if b, ok := it.(Button); ok && b.ID == id {
			return b, true
		}
	}
	return Button{}, false
}

// FieldOf finds a field of the screen.
func (s Screen) FieldOf(id string) (Field, bool) {
	for _, it := range ItemsOf(s.Blocks) {
		if f, ok := it.(Field); ok && f.ID == id {
			return f, true
		}
	}
	return Field{}, false
}

// BlockOf finds a block of the screen by its type and ID.
func BlockOf[T Block](s Screen, id string) (T, bool) {
	var found T
	ok := false
	Walk(s.Blocks, func(b Block) {
		if x, is := b.(T); is && !ok && idOf(b) == id {
			found, ok = x, true
		}
	})
	return found, ok
}

func idOf(b Block) string {
	switch b := b.(type) {
	case Text:
		return b.ID
	case Row:
		return b.ID
	case Form:
		return b.ID
	case Facts:
		return b.ID
	case Table:
		return b.ID
	case Tiles:
		return b.ID
	case Picture:
		return b.ID
	case Cards:
		return b.ID
	case Box:
		return b.ID
	case Fold:
		return b.ID
	case Progress:
		return b.ID
	}
	return ""
}
