package audiotag

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// rawAPE is an APEv2 tag of items with flags, which at.APE doesn't have.
func rawAPE(items ...APEItem) []byte {
	var body []byte
	for _, it := range items {
		body = binary.LittleEndian.AppendUint32(body, uint32(len(it.Value)))
		body = binary.LittleEndian.AppendUint32(body, it.Flags)
		body = append(append(append(body, it.Key...), 0), it.Value...)
	}
	b := at.APE()
	b = slices.Insert(b, 32, body...)
	for _, h := range [][]byte{b[:32], b[len(b)-32:]} {
		binary.LittleEndian.PutUint32(h[12:], uint32(len(body)+32))
		binary.LittleEndian.PutUint32(h[16:], uint32(len(items)))
	}
	return b
}

// TestPlanKeepingCopies: what a change doesn't touch at the end of an MP3 is
// copied byte for byte (AT-11, SF-2).
func TestPlanKeepingCopies(t *testing.T) {
	jpg := func(s string) []byte { return []byte("my name.jpg\x00\xFF\xD8\xFF" + s) }
	items := []APEItem{
		{"title", 0, []byte("Lower case key")},
		{"Track", 0, []byte("03 / 12")},
		{"Cover Art (Back)", apeBinary, jpg("back")},
		{"Cover Art (Front)", apeBinary, jpg("front")},
		{"Cover Art (Artist)", apeBinary, jpg("artist")},
		{"Related", 4, []byte("https://example.org")},
		{"Dump", apeBinary, []byte{1, 0, 2}},
		{"Mood", 0, []byte("calm")},
	}
	ape := rawAPE(items...)
	v1 := at.ID3v1("Title", "Artist", "", "1999", "", 0, 200) // a genre without a name
	copy(v1[97:127], "a comment of thirty characters")
	head := cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "T"))), at.MP3Audio(5))
	src := cat(head, ape, v1)
	f := mustRead(t, src)

	run := func(change func(*Metadata)) []byte {
		t.Helper()
		p := f.PlanKeeping(change)
		p.APE, p.ID3v1, p.Padding = true, true, PadNone
		out := write(t, src, f, p)
		if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, hash(t, src, f), p); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if !bytes.Equal(run(func(*Metadata) {}), src) {
		t.Error("a write without a change isn't the same file")
	}
	// An added field comes last.
	got := run(func(m *Metadata) { m.Set("X", "y") })
	if want := rawAPE(append(slices.Clone(items), APEItem{"X", 0, []byte("y")})...); !bytes.HasSuffix(got, cat(want, v1)) {
		t.Error("adding a field changed another item")
	}
	// A changed one, a removed one and another cover stay in their places.
	got = run(func(m *Metadata) {
		m.Set(FieldTotalTracks, "13")
		m.Delete("MOOD")
		m.Set(FieldArtist, "Other")
		m.Pictures = slices.DeleteFunc(m.Pictures, func(p Picture) bool { return p.Type == PictureFront })
		m.Pictures = append(m.Pictures, Picture{Type: PictureFront, MIME: "image/png", Data: []byte("new")})
	})
	want := []APEItem{items[0], {"Track", 0, []byte("03/13")}, items[2], items[4], items[5], items[6],
		{"Artist", 0, []byte("Other")}, {"Cover Art (Front)", apeBinary, []byte("cover.png\x00new")}}
	v1b := slices.Clone(v1)
	copy(v1b[33:63], make([]byte, 30))
	copy(v1b[33:], "Other")
	if !bytes.HasSuffix(got, cat(rawAPE(want...), v1b)) {
		t.Errorf("tags\n%q\nwant\n%q", got[len(head):], cat(rawAPE(want...), v1b))
	}
	// Tags the file doesn't have yet get the content of all the others.
	only := cat(at.MP3Audio(5), at.APE("Mood=calm"), at.ID3v1("Title", "", "", "", "", 0, 255))
	g := mustRead(t, only)
	p := g.PlanKeeping(func(*Metadata) {})
	if s := fieldsString(p.Meta); !strings.Contains(s, "calm") || !strings.Contains(s, "Title") {
		t.Errorf("the new ID3v2 tag has %s", s)
	}
}

// TestLosses: a plan says what its tags can't hold (CL-6, SF-3).
func TestLosses(t *testing.T) {
	m := &Metadata{
		Fields: []Field{{FieldDate, []string{"2020-05"}}, {FieldArtist, []string{"A", "B"}}, {FieldTitle, []string{"T"}}},
		Frames: []Frame{{ID: "TIPL", Data: []byte("\x03producer\x00P"), Version: 4}, {ID: "PRIV", Data: []byte("x\x00y"), Version: 4},
			{ID: "AENC", Data: []byte("e"), Version: 4, Encrypted: true}},
		Items: []APEItem{{"Related", 4, []byte("link")}},
	}
	names := func(p Plan, format Format) (out []string) {
		for _, l := range p.Losses(format) {
			out = append(out, l.Name+strings.Join(l.After, "+"))
		}
		return out
	}
	for _, c := range []struct {
		name   string
		plan   Plan
		format Format
		want   []string
	}{
		{"v2.3", Plan{Meta: m, ID3v2Version: 3}, MP3, []string{"DATE2020", "ARTISTA; B", "TIPL", "AENC", "Related"}},
		{"v2.4", Plan{Meta: m, ID3v2Version: 4}, MP3, []string{"Related"}},
		{"v2.4 and APE", Plan{Meta: m, ID3v2Version: 4, APE: true}, MP3, nil},
		{"FLAC", Plan{Meta: m}, FLAC, []string{"TIPL", "PRIV", "AENC", "Related"}},
	} {
		if got := names(c.plan, c.format); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestMergedPictures: pictures of another type are added, another picture of
// the same type is a conflict (CL-3, SF-3).
func TestMergedPictures(t *testing.T) {
	front, back := "\xFF\xD8\xFFfront", "\xFF\xD8\xFFback"
	id3 := func(data string) []byte {
		return cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "APIC", 0, at.APIC("image/jpeg", PictureFront, "", []byte(data)))), at.MP3Audio(5))
	}
	ape := rawAPE(APEItem{"Cover Art (Front)", apeBinary, []byte("a\x00" + front)}, APEItem{"Cover Art (Back)", apeBinary, []byte("b\x00" + back)})
	for data, conflicts := range map[string]int{front: 0, "\xFF\xD8\xFFother": 1} {
		m, c := mustRead(t, cat(id3(data), ape)).Merged()
		if len(m.Pictures) != 2 || string(m.Pictures[0].Data) != data || string(m.Pictures[1].Data) != back {
			t.Errorf("pictures %+v", m.Pictures)
		}
		if len(c) != conflicts || conflicts > 0 && (!c[0].Picture || c[0].KeptIn != "ID3v2.4" || c[0].DroppedIn != "APE") {
			t.Errorf("conflicts %+v", c)
		}
	}
}
