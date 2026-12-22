package protonpass

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// The files in testdata were made with OpenPGP.js 6.3.3 and client-zip, the
// libraries Proton Pass exports with, and invented content: proton.zip with
// Proton's settings (armored, iterated S2K with count byte 255), umlaut.pgp
// binary and with a passphrase beyond ASCII, argon2.pgp with Argon2 and AEAD,
// which Proton plans.
const pass = "correct horse"

func load(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := Extract(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(name, err)
	}
	return m
}

func open(t testing.TB) *Export {
	t.Helper()
	e, err := Open(load(t, "proton.zip"), pass)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestOpenAll(t *testing.T) {
	for name, p := range map[string]string{"proton.zip": pass, "umlaut.pgp": "Grüezi-ß😀 wohl", "argon2.pgp": pass} {
		m := load(t, name)
		if e, err := Open(m, p); err != nil || len(e.Items) != 10 {
			t.Errorf("%s: %v, %v", name, e, err)
		}
		if _, err := Open(m, p+"x"); !errors.Is(err, ErrPassphrase) {
			t.Errorf("%s, wrong passphrase: %v", name, err)
		}
	}
}

// Some wrong passphrases give a key that looks valid (about 1 in 25).
func TestWrongPassphrases(t *testing.T) {
	m := load(t, "proton.zip")
	n := 60
	if testing.Short() {
		n = 5
	}
	for i := range n {
		if _, err := Open(m, fmt.Sprint("wrong ", i)); !errors.Is(err, ErrPassphrase) {
			t.Fatalf("wrong %d: %v", i, err)
		}
	}
	if _, err := Open(m, ""); !errors.Is(err, ErrPassphrase) {
		t.Errorf("empty: %v", err)
	}
}

func TestDate(t *testing.T) { // PIN-4
	b, _ := os.ReadFile("testdata/proton.zip")
	_, made, err := Extract(bytes.NewReader(b), int64(len(b)))
	if err != nil || made.Format("2006-01-02") != "2026-10-12" {
		t.Errorf("%v %v", made, err)
	}
}

// Changed or cut off content must not be shown.
func TestDamaged(t *testing.T) {
	m := load(t, "umlaut.pgp")
	for name, b := range map[string][]byte{"cut": m[:len(m)-100], "head only": m[:60]} {
		if e, err := Open(b, "Grüezi-ß😀 wohl"); err == nil {
			t.Errorf("%s: %v", name, e)
		}
	}
	for _, at := range []int{len(m) / 2, len(m) - 5} {
		b := bytes.Clone(m)
		b[at] ^= 1
		if e, err := Open(b, "Grüezi-ß😀 wohl"); err == nil {
			t.Errorf("changed at %d: %v", at, e)
		}
	}
}

func TestExtractRefuses(t *testing.T) { // PIN-3
	z := func(names ...string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for _, n := range names {
			f, _ := w.Create(n)
			f.Write([]byte(`{"vaults":{}}`))
		}
		w.Close()
		return b.Bytes()
	}
	for name, c := range map[string]struct {
		b    []byte
		want error
	}{
		"unencrypted ZIP":     {z("Proton Pass/data.json"), ErrNotEncrypted},
		"unencrypted JSON":    {[]byte(`{"version":"1","vaults":{}}`), ErrNotEncrypted},
		"CSV":                 {[]byte("type,name,url,email\r\n"), ErrNotEncrypted},
		"attachment data.pgp": {z("Proton Pass/files/data.pgp"), ErrNotExport},
		"other ZIP":           {z("a.txt"), ErrNotExport},
		"PDF":                 {[]byte("%PDF-1.7"), ErrNotExport},
		"empty":               {nil, ErrNotExport},
		"half a ZIP":          {z("Proton Pass/data.pgp")[:40], ErrNotExport},
		"no message inside":   {z("Proton Pass/data.pgp"), ErrNotEncrypted},
	} {
		if _, _, err := Extract(bytes.NewReader(c.b), int64(len(c.b))); err != c.want {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// find returns an item by title.
func find(t *testing.T, e *Export, title string) Item {
	t.Helper()
	i := slices.IndexFunc(e.Items, func(it Item) bool { return it.Title == title })
	if i < 0 {
		t.Fatalf("no item %q", title)
	}
	return e.Items[i]
}

// show writes an item's fields as "name=value", secrets as "name=*value".
func show(t *testing.T, e *Export, it Item) []string {
	t.Helper()
	var out []string
	for _, f := range it.Fields {
		v := f.Value
		if f.Kind != Text {
			v = "*" + f.secret
			if f.Value != "" {
				t.Errorf("%s: %s shows its value", it.Title, f.Name)
			}
		}
		name := f.Name
		if f.Section != "" {
			name = f.Section + "/" + name
		}
		out = append(out, name+"="+v)
	}
	return out
}

func TestContent(t *testing.T) { // section 5
	e := open(t)
	if !slices.Equal(e.Vaults, []string{"Personal", "Work"}) || e.Version != "1.40.2" {
		t.Errorf("vaults %q, version %q", e.Vaults, e.Version)
	}
	for title, want := range map[string][]string{
		"Galaxus": {"Username=philip", "Email=philip@example.com", "Password=*pw-Galaxus-ä€😀",
			"2FA code=*otpauth://totp/Galaxus:philip?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&algorithm=SHA1&digits=8&period=30",
			"Websites=https://www.galaxus.ch/\nhttps://digitec.ch/", "Passkey=Stored for galaxus.ch (philip)",
			"Customer no.=4711", "Recovery=*hidden-secret", "Backup 2FA=*JBSW Y3DP-EHPK3PXP", "Since=2024-02-29",
			`New kind=*{"x":"future-secret"}`, "Note=*note-secret\nline 2"},
		"Door code":       {"Note=*door-secret"},
		"Visa":            {"Cardholder=Philip Test", "Card type=Visa", "Number=*4111111111111111", "Expires=2028-05", "Security code=*987", "PIN=*4321"},
		"Me":              {"Full name=Philip Test", "Email=*id-secret@example.com", "First name=*Philip", "City=*Vaduz", "Passport number=*P-secret", "Nick=Phil", "Club/Member=*club-secret"},
		"Shop alias":      {"Alias address=shop.x7k2@passmail.net"},
		"Home Wi-Fi":      {"Network=home", "Password=*wifi-secret", "Security=WPA3"},
		"Server key":      {"Public key=ssh-ed25519 AAAA", "Private key=*-----BEGIN KEY-----\nssh-secret\n-----END KEY-----"},
		"Licence":         {"Windows/Key=*lic-secret"},
		"From the future": {"Beam=*beam-secret", "Level=*3"},
	} {
		if got := show(t, e, find(t, e, title)); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", title, got, want)
		}
	}
	g := find(t, e, "Galaxus")
	if g.Type != "Login" || g.Subtitle != "philip" || g.Vault != "Personal" || g.Folder != "Shopping / Online" || g.Trashed || !slices.Equal(g.Files, []string{"receipt.s1.pdf"}) {
		t.Errorf("%+v", g)
	}
	if o := find(t, e, "Old bank"); !o.Trashed {
		t.Error("Old bank isn't in the trash")
	}
	if o := find(t, e, "From the future"); o.Type != "Other" || o.Vault != "Work" {
		t.Errorf("%+v", o)
	}
}

// PW-4: the list the page gets has no secret in it, in any form.
func TestListHasNoSecrets(t *testing.T) {
	e := open(t)
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	all := string(b) + fmt.Sprintf("%v %+v %#v", e, e, e)
	for _, s := range []string{"-secret", "pw-", "4111", "987", "4321", "GEZDG", "JBSW", "Vaduz"} {
		if strings.Contains(all, s) {
			t.Errorf("%q is in the list", s)
		}
	}
	for _, f := range find(t, e, "Galaxus").Fields {
		v, ok := e.Reveal(f.ID)
		if ok != (f.Kind == Secret) || f.Name == "Password" && v != "pw-Galaxus-ä€😀" {
			t.Errorf("%s: %q %v", f.Name, v, ok)
		}
	}
	if _, ok := e.Reveal(-1); ok {
		t.Error("field -1")
	}
	if _, ok := e.Reveal(1 << 20); ok {
		t.Error("field out of range")
	}
}

func TestOldAndOddFiles(t *testing.T) { // PC-1
	e, err := parse([]byte(`{"version":"1.17.0","vaults":{"a":{"name":"V","items":[
		{"data":{"type":"login","metadata":{"name":"old"},"content":{"username":"u@x","password":"p","urls":["a","a"],"passkeys":null}}},
		{"data":{"type":"login","metadata":{},"content":null}},
		{"data":{"type":"custom","content":{"sections":"odd","n":7,"o":{"k":true}}}}],
		"folders":[{"folderId":"x","parentFolderId":"y","name":"X"},{"folderId":"y","parentFolderId":"x","name":"Y"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := show(t, e, find(t, e, "old")), []string{"Username=u@x", "Password=*p", "Websites=a"}; !slices.Equal(got, want) {
		t.Errorf("old: %q", got)
	}
	var odd []string
	for _, it := range e.Items {
		if it.Type == "Custom" {
			odd = show(t, e, it)
		}
	}
	if want := []string{"Sections=*odd", "N=*7", `O=*{"k":true}`}; !slices.Equal(odd, want) {
		t.Errorf("odd: %q", odd)
	}
	for _, bad := range []string{"", "[]", "{}", `{"vaults":[]}`, `{"vaults":{"a":{"items":5}}}`} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"version":"1","vaults":{"a":{"name":"V","folders":[],"items":[{"data":{"type":"login","content":{"urls":[""]},"extraFields":[{"type":"totp","data":{}}]}}]}}}`))
	f.Fuzz(func(_ *testing.T, b []byte) {
		if e, err := parse(b); err == nil {
			for i := range e.fields {
				e.Reveal(i)
				e.Code(i, time.Unix(0, 0))
			}
		}
	})
}

func TestCodeRFC6238(t *testing.T) { // appendix B
	b32 := map[string]string{
		"SHA1":   "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ",
		"SHA256": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZA",
		"SHA512": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNA",
	}
	for _, c := range []struct {
		at   int64
		alg  string
		want string
	}{
		{59, "SHA1", "94287082"}, {59, "SHA256", "46119246"}, {59, "SHA512", "90693936"},
		{1111111109, "SHA1", "07081804"}, {1111111109, "SHA256", "68084774"}, {1111111109, "SHA512", "25091201"},
		{20000000000, "SHA1", "65353130"}, {20000000000, "SHA256", "77737706"}, {20000000000, "SHA512", "47863826"},
	} {
		got, left, err := Code("otpauth://totp/x?digits=8&algorithm="+c.alg+"&secret="+b32[c.alg], time.Unix(c.at, 0))
		if err != nil || got != c.want || left != int(30-c.at%30) {
			t.Errorf("%d %s: %s, %d, %v, want %s", c.at, c.alg, got, left, err, c.want)
		}
	}
	// A bare key as people paste it: 6 digits, SHA-1.
	if got, _, err := Code(" gezd gnbv-gy3t qojq gezd gnbv gy3t qojq= ", time.Unix(59, 0)); err != nil || got != "287082" {
		t.Errorf("bare key: %s %v", got, err)
	}
	for _, bad := range []string{"", "1", "otpauth://hotp/x?secret=GEZDGNBV", "otpauth://totp/x", "otpauth://totp/x?secret=GEZDGNBV&digits=99",
		"otpauth://totp/x?secret=GEZDGNBV&period=0", "otpauth://totp/x?secret=GEZDGNBV&algorithm=MD5"} {
		if got, _, err := Code(bad, time.Unix(59, 0)); err == nil {
			t.Errorf("%q: %s", bad, got)
		}
	}
}
