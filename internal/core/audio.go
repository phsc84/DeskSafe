package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // picture sizes (ED-6)
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
)

// The audio tools (docs/SPEC-audio.md) change files in place, but only their tags, through audio.Apply
// (section 4).

// The tools with an Undo of their last run (AU-9).
const (
	ToolClean = "tagclean"
	ToolGain  = "replaygain"
	ToolTags  = "tags"
)

// Audio is a listed MP3 or FLAC file (AU-13): the tag types found and warnings about them, and the track
// gain and peak it has, as written (RG-10).
type Audio struct {
	File
	Format     string
	Tags       []string
	Warnings   []string
	Gain, Peak string

	metaSize int64 // bytes outside the audio region, for Undo (AU-9)
}

// AudioRow is one file's result in a preview, run or undo.
type AudioRow struct {
	Done          bool // false: not reached, or discarded by a cancel
	Changed       bool
	Changes       []string
	Before, After int64
	Error         string
	// ReplayGain (RG-10): the measured values as written, and a note.
	Gain, Peak, Note string
}

// AudioResult is the outcome of an audio job, with one row per file.
type AudioResult struct {
	Rows            []AudioRow
	Changed, Failed int
	Before, After   int64 // sizes of the changed files
}

// undos keeps the last run of each tool.
type undos struct {
	mu sync.Mutex
	m  map[string]*audio.Undo
}

// CanUndo returns how many files Undo of a tool restores.
func (c *Core) CanUndo(tool string) int {
	c.undo.mu.Lock()
	defer c.undo.mu.Unlock()
	if u := c.undo.m[tool]; u != nil {
		return u.Len()
	}
	return 0
}

// Renamed keeps the Undo of the audio tools right after files have got other names.
func (c *Core) Renamed(moves Moves) {
	c.undo.mu.Lock()
	defer c.undo.mu.Unlock()
	for _, u := range c.undo.m {
		u.Renamed(moves.Of)
	}
}

// newUndo replaces the tool's Undo with a new one for files, or with none when their metadata would exceed
// audio.UndoLimit (AU-9).
func (c *Core) newUndo(tool string, files []*Audio) *audio.Undo {
	var meta int64
	for _, f := range files {
		meta += f.metaSize
	}
	c.undo.mu.Lock()
	defer c.undo.mu.Unlock()
	if old := c.undo.m[tool]; old != nil {
		old.Clear()
	}
	delete(c.undo.m, tool)
	if meta > audio.UndoLimit {
		return nil
	}
	dir := filepath.Join(c.tempDir, "undo-"+tool)
	os.RemoveAll(dir)
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	u := audio.NewUndo(dir)
	c.undo.m[tool] = u
	return u
}

// ListAudio finds the MP3 and FLAC files of the chosen files and folders, with all their subfolders, and
// reads them (AU-2): at most left.
func ListAudio(ctx context.Context, chosen []string, left int, report func(Progress)) ([]*Audio, error) {
	var found []audio.Entry
	for _, p := range chosen {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("%s can't be read.", filepath.Base(p)) //nolint:staticcheck // shown as it is
		}
		if !fi.IsDir() {
			if len(found) >= left {
				return nil, errors.New("More than 20,000 files. Choose fewer.") //nolint:staticcheck // shown as it is
			}
			found = append(found, audio.Entry{Path: p})
			continue
		}
		inner, err := audio.List(ctx, p, left-len(found))
		switch {
		case errors.Is(err, audio.ErrTooMany):
			return nil, errors.New("More than 20,000 files. Choose a smaller folder.") //nolint:staticcheck // shown as it is
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			return nil, fmt.Errorf("%s can't be read.", filepath.Base(p)) //nolint:staticcheck // shown as it is
		}
		found = append(found, inner...)
	}
	p := Progress{Total: len(found)}
	items, _ := batch.Run(ctx, len(found), batch.Task[*Audio]{
		Workers: 8, // reading tags is mostly waiting for the disk
		Do: func(_ context.Context, i int) (*Audio, bool) {
			if err := found[i].Err; err != nil { // a folder; its files aren't on the list, and the user should know
				f := newFile(found[i].Path)
				f.Error = "The folder can't be read: " + fsutil.Reason(err) + "."
				return &Audio{File: f}, true
			}
			return OpenAudio(found[i].Path), true
		},
		Failed: func(i int, err error) *Audio {
			f := newFile(found[i].Path)
			f.Error = sentence(err)
			return &Audio{File: f}
		},
		Finished: func(int, *Audio) { p.Done++; report(p) },
	})
	return items, ctx.Err()
}

// OpenAudio reads what is shown of a file. What is wrong with it is in Error.
func OpenAudio(path string) *Audio {
	f := &Audio{File: newFile(path)}
	af, err := readAudio(path)
	if err != nil {
		f.Error = describeAudio(err)
		return f
	}
	f.Format, f.Tags, f.Warnings = af.Format.String(), af.Labels(), af.Warnings
	f.Gain, f.Peak = audio.Existing(af)
	f.metaSize = af.Size - (af.AudioEnd - af.AudioStart)
	return f
}

func readAudio(path string) (f *audiotag.File, err error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return nil, err
	}
	err = guard.Call(func() (err error) { f, err = audiotag.Read(in, fi.Size()); return err })
	return f, err
}

// describeAudio is the text of a failed row.
func describeAudio(err error) string {
	switch {
	case errors.Is(err, audiotag.ErrNotAudio):
		return "Not an MP3 or FLAC file."
	case errors.Is(err, audiotag.ErrDamaged):
		return "Damaged tags: " + strings.TrimPrefix(err.Error(), audiotag.ErrDamaged.Error()+": ") + "."
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	}
	return sentence(err)
}

// CheckTags makes Tag options valid (AU-8); they come from settings.json.
func CheckTags(o audio.TagOptions) audio.TagOptions {
	if o.ID3v2Version != 3 {
		o.ID3v2Version = 4
	}
	if o.Padding > audiotag.PadNone {
		o.Padding = audiotag.PadStandard
	}
	return o
}

// audioJob runs one function per file with up to four files at a time (AU-11).
func audioJob(ctx context.Context, files []*Audio, report func(Progress), one func(context.Context, *Audio) AudioRow) (AudioResult, error) {
	p := Progress{Total: len(files)}
	report(p)
	rows, done := batch.Run(ctx, len(files), batch.Task[AudioRow]{
		Workers: min(runtime.NumCPU(), 4),
		Do: func(ctx context.Context, i int) (AudioRow, bool) {
			r := one(ctx, files[i])
			return r, true
		},
		Failed:   func(i int, err error) AudioRow { return AudioRow{Error: describeAudio(err)} },
		Started:  func(i int) { p.Current = files[i].Name(); report(p) },
		Finished: func(int, AudioRow) { p.Done++; report(p) },
	})
	res := AudioResult{Rows: rows}
	for i := range rows {
		r := &rows[i]
		r.Done = done[i] && r.Error != "Cancelled."
		if !r.Done {
			*r = AudioRow{}
			continue
		}
		if r.Error != "" {
			res.Failed++
		}
		if r.Changed {
			res.Changed++
			res.Before += r.Before
			res.After += r.After
		}
	}
	return res, ctx.Err()
}

func applied(r audio.Result, err error) AudioRow {
	row := AudioRow{Changed: r.Changed, Before: r.Before, After: r.After}
	if err != nil {
		row.Error = describeAudio(err)
	}
	return row
}

// PreviewClean works out what Clean up tags would change, without writing (CL-6). Before and After are the
// padding then.
func (c *Core) PreviewClean(ctx context.Context, files []*Audio, o audio.CleanOptions, report func(Progress)) (AudioResult, error) {
	o.Tags = CheckTags(o.Tags)
	return audioJob(ctx, files, report, func(_ context.Context, f *Audio) AudioRow {
		af, err := readAudio(f.Path)
		if err != nil {
			return AudioRow{Error: describeAudio(err)}
		}
		r := audio.Clean(af, o)
		return AudioRow{Changed: r.Changed, Changes: r.Changes, Before: r.Before, After: r.After}
	})
}

// Clean runs Clean up tags (CL-6), saving the old metadata for Undo (AU-9) when it fits.
func (c *Core) Clean(ctx context.Context, files []*Audio, o audio.CleanOptions, keepTime bool, report func(Progress)) (AudioResult, error) {
	o.Tags = CheckTags(o.Tags)
	undo := c.newUndo(ToolClean, files)
	return audioJob(ctx, files, report, func(ctx context.Context, f *Audio) AudioRow {
		var changes []string
		row := applied(audio.Apply(ctx, f.Path, func(_ context.Context, _ io.ReaderAt, af *audiotag.File) (audiotag.Plan, bool, error) {
			r := audio.Clean(af, o)
			changes = r.Changes
			return r.Plan, r.Changed, nil
		}, keepTime, undo))
		if row.Changed {
			row.Changes = changes
		}
		return row
	})
}

// Gain measures each file on its own (track gain only, RG-2) and writes its gain and peak.
func (c *Core) Gain(ctx context.Context, files []*Audio, t audio.TagOptions, skipExisting, keepTime bool, report func(Progress)) (AudioResult, error) {
	undo := c.newUndo(ToolGain, files)
	return audioJob(ctx, files, report, func(ctx context.Context, f *Audio) AudioRow {
		var gr audio.GainResult
		row := applied(audio.Apply(ctx, f.Path, audio.ScanAndWrite(t, skipExisting, &gr), keepTime, undo))
		switch {
		case row.Error != "":
		case gr.Skipped:
			row.Note = "skipped: has ReplayGain"
		case gr.Measured:
			row.Gain, row.Peak = gr.Measurement.GainText(), gr.Measurement.PeakText()
			if gr.Measurement.NoMD5 {
				row.Note = "no MD5 to check"
			}
			row.Changes = []string{"track gain " + row.Gain, "track peak " + row.Peak}
			if !row.Changed {
				row.Changes = append(row.Changes, "the file already had these values")
			}
		}
		return row
	})
}

// RemoveGain removes all ReplayGain values (RG-1).
func (c *Core) RemoveGain(ctx context.Context, files []*Audio, t audio.TagOptions, keepTime bool, report func(Progress)) (AudioResult, error) {
	undo := c.newUndo(ToolGain, files)
	return audioJob(ctx, files, report, func(ctx context.Context, f *Audio) AudioRow {
		var removed []string
		row := applied(audio.Apply(ctx, f.Path, audio.RemoveGain(t, &removed), keepTime, undo))
		switch {
		case row.Error != "":
		case row.Changed:
			row.Changes = []string{"removed: " + strings.Join(removed, ", ")}
		default:
			row.Note = "no ReplayGain"
		}
		return row
	})
}

// SaveTags writes the edits of files (ED-7), with Undo.
func (c *Core) SaveTags(ctx context.Context, files []*Audio, edits []audio.Edit, t audio.TagOptions, keepTime bool, report func(Progress)) (AudioResult, error) {
	index := map[*Audio]int{}
	for i, f := range files {
		index[f] = i
	}
	undo := c.newUndo(ToolTags, files)
	return audioJob(ctx, files, report, func(ctx context.Context, f *Audio) AudioRow {
		row := applied(audio.Apply(ctx, f.Path, audio.EditTags(edits[index[f]], t), keepTime, undo))
		if row.Error == "" && !row.Changed {
			row.Note = "the file already had these tags"
		}
		return row
	})
}

// Undo restores the files of a tool's last run (AU-9) and returns the outcome by path.
func (c *Core) Undo(ctx context.Context, tool string, report func(Progress)) ([]audio.Restored, error) {
	c.undo.mu.Lock()
	u := c.undo.m[tool]
	c.undo.mu.Unlock()
	if u == nil || u.Len() == 0 {
		return nil, errors.New("There is nothing to undo.") //nolint:staticcheck // shown as it is
	}
	return u.Restore(ctx, func(done, total int) { report(Progress{Done: done, Total: total}) }), ctx.Err()
}

// --- Edit tags -------------------------------------------------------------------

// Tags is what the editor shows of one file (ED-1, ED-2, ED-6).
type Tags struct {
	Fields   []audio.FieldEdit
	Pictures []TagPicture
	ID3v2    int  // MP3: the ID3v2 version a save writes (ED-4)
	ID3v1    bool // MP3: a save writes ID3v1 (ED-4)
	Error    string
}

// TagPicture describes a picture in a file, without its bytes.
type TagPicture struct {
	Index         int
	Type          uint8
	MIME          string
	Description   string
	Size          int
	Width, Height int
	Hash          string // tells equal pictures of several files apart (ED-6)
}

func describePicture(i int, p audiotag.Picture) TagPicture {
	h := sha256.Sum256(p.Data)
	info := TagPicture{Index: i, Type: p.Type, MIME: p.MIME, Description: p.Description, Size: len(p.Data),
		Width: int(p.Width), Height: int(p.Height), Hash: hex.EncodeToString(h[:8])}
	if c, _, err := image.DecodeConfig(bytes.NewReader(p.Data)); err == nil {
		info.Width, info.Height = c.Width, c.Height // the stored size may be wrong
	}
	return info
}

// ReadTags returns the fields and pictures of a file.
func ReadTags(path string, t audio.TagOptions) *Tags {
	it := &Tags{}
	af, err := readAudio(path)
	if err != nil {
		it.Error = describeAudio(err)
		return it
	}
	m, _ := af.Merged()
	for _, fl := range m.Fields {
		it.Fields = append(it.Fields, audio.FieldEdit{Name: fl.Name, Values: fl.Values})
	}
	for k, p := range m.Pictures {
		it.Pictures = append(it.Pictures, describePicture(k, p))
	}
	if af.Format == audiotag.MP3 {
		p, _, _ := audio.EditPlan(af, audio.Edit{}, t)
		it.ID3v2, it.ID3v1 = p.ID3v2Version, p.ID3v1
	}
	return it
}

// TagPictureData returns the bytes of picture i of a file.
func TagPictureData(path string, i int) (*audio.Picture, error) {
	af, err := readAudio(path)
	if err != nil {
		return nil, errors.New(describeAudio(err))
	}
	m, _ := af.Merged()
	if i < 0 || i >= len(m.Pictures) {
		return nil, errors.New("The picture can't be read.") //nolint:staticcheck // shown as it is
	}
	return &m.Pictures[i], nil
}

// maxShown is the most pixels of a picture in a tag that is decoded to be shown.
const maxShown = 50_000_000

// DecodePicture decodes a picture of a tag for showing it.
func DecodePicture(data []byte) (im image.Image, err error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width*c.Height > maxShown {
		return nil, errors.New("This picture can't be shown.") //nolint:staticcheck // shown as it is
	}
	err = guard.Call(func() (err error) { im, _, err = image.Decode(bytes.NewReader(data)); return err })
	return im, err
}

// Cover is a picture chosen for Edit tags (ED-6).
type Cover struct {
	Name    string
	Picture *audio.Picture
	Info    TagPicture
}

// OpenCover reads a JPEG or PNG picture that is to become the cover.
func OpenCover(path string) (*Cover, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > audio.MaxPicture {
		return nil, errors.New("The picture is larger than 16 MB or can't be read.") //nolint:staticcheck // shown as it is
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s can't be read.", filepath.Base(path)) //nolint:staticcheck // shown as it is
	}
	p, err := audio.LoadCover(data)
	if err != nil {
		return nil, errors.New(sentence(err))
	}
	return &Cover{Name: filepath.Base(path), Picture: p, Info: describePicture(0, *p)}, nil
}

// pictureNames are the names Save as… proposes per picture type.
var pictureNames = map[uint8]string{0: "Picture", 3: "Front cover", 4: "Back cover", 5: "Leaflet", 6: "Media", 8: "Artist"}

// PictureName is where Save as… proposes to save a picture of the file path, and the extension.
func PictureName(path string, p *audio.Picture) (suggested, ext string, err error) {
	_, format, _ := image.DecodeConfig(bytes.NewReader(p.Data))
	switch format {
	case "jpeg":
		ext = "jpg"
	case "png":
		ext = "png"
	default:
		return "", "", errors.New("Only JPEG and PNG pictures can be saved.") //nolint:staticcheck // shown as it is
	}
	kind := pictureNames[p.Type]
	if kind == "" {
		kind = "Picture"
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return filepath.Join(filepath.Dir(path), base+" - "+kind+"."+ext), ext, nil
}

// SavePicture writes a picture of a tag to a file. The Save dialog asked before overwriting (DLG-3).
func SavePicture(path string, p *audio.Picture) error {
	return fsutil.WriteAtomic(path, func(tmp string) error { return os.WriteFile(tmp, p.Data, 0o644) })
}
