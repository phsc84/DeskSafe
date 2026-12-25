package protonpass

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Kinds of a field.
const (
	Text   = "text"
	Secret = "secret" // masked until revealed (PW-4)
	TOTP   = "totp"   // gives a code, never the key itself
)

// Export is the content of an export. No exported field has a secret: Field.Value is empty for secret ones,
// and only Reveal gives them.
type Export struct {
	Version string
	Vaults  []string // names, in the file's order
	Items   []Item   // by title

	fields []*Field // by Field.ID
}

// Item is one entry of a vault.
type Item struct {
	Type     string // as shown: "Login", "Note", …
	Title    string
	Subtitle string // user name, email, network, …
	Vault    string
	Folder   string
	Trashed  bool
	Modified int64 // seconds since 1970
	Fields   []*Field
	// Files are the names of attachments; they are in the ZIP, unencrypted
	// by DeskSafe's reading and not shown.
	Files []string
}

// Field is one value of an item.
type Field struct {
	ID      int
	Name    string
	Section string
	Kind    string
	Value   string // only for Text

	secret string
}

// Reveal returns the value of a secret field.
func (e *Export) Reveal(id int) (string, bool) {
	if id < 0 || id >= len(e.fields) || e.fields[id].Kind != Secret {
		return "", false
	}
	return e.fields[id].secret, true
}

// Code returns the current code of a TOTP field and how many seconds it is
// still valid.
func (e *Export) Code(id int, now time.Time) (code string, remaining int, err error) {
	if id < 0 || id >= len(e.fields) || e.fields[id].Kind != TOTP {
		return "", 0, errKey
	}
	return Code(e.fields[id].secret, now)
}

// The JSON of an export (Proton's packages/pass/lib/export/types.ts, as of
// 2026-12). Only what is needed is named; content and extra fields are read
// key by key, so that nothing in them gets lost (PC-1).
type (
	rawExport struct {
		Version string          `json:"version"`
		Vaults  json.RawMessage `json:"vaults"`
	}
	rawVault struct {
		Name    string      `json:"name"`
		Folders []rawFolder `json:"folders"`
		Items   []rawItem   `json:"items"`
	}
	rawFolder struct {
		ID     string `json:"folderId"`
		Parent string `json:"parentFolderId"`
		Name   string `json:"name"`
	}
	rawItem struct {
		State    int      `json:"state"`
		Folder   string   `json:"folderId"`
		Alias    string   `json:"aliasEmail"`
		Modified int64    `json:"modifyTime"`
		Files    []string `json:"files"`
		Data     struct {
			Type     string `json:"type"`
			Metadata struct {
				Name string `json:"name"`
				Note string `json:"note"`
			} `json:"metadata"`
			Content json.RawMessage `json:"content"`
			Extra   json.RawMessage `json:"extraFields"`
		} `json:"data"`
	}
	rawExtra struct {
		Name string                     `json:"fieldName"`
		Type string                     `json:"type"`
		Data map[string]json.RawMessage `json:"data"`
	}
	rawSection struct {
		Name   string     `json:"sectionName"`
		Fields []rawExtra `json:"sectionFields"`
	}
)

const trashed = 2 // Proton's ItemState

// known are the content fields with a name and kind of their own, per type,
// in the order shown (section 5). Every other one is secret, with a name made
// from its key.
var known = map[string][]struct{ key, name, kind string }{
	"login": {
		{"itemUsername", "Username", Text}, {"itemEmail", "Email", Text},
		{"username", "Username", Text}, // exports before version 1.18
		{"password", "Password", Secret}, {"totpUri", "2FA code", TOTP},
	},
	"creditCard": {
		{"cardholderName", "Cardholder", Text}, {"cardType", "Card type", Text}, {"number", "Number", Secret},
		{"expirationDate", "Expires", Text}, {"verificationNumber", "Security code", Secret}, {"pin", "PIN", Secret},
	},
	"identity": {{"fullName", "Full name", Text}},
	"wifi":     {{"ssid", "Network", Text}, {"password", "Password", Secret}, {"security", "Security", Text}},
	"sshKey":   {{"publicKey", "Public key", Text}, {"privateKey", "Private key", Secret}},
}

var typeNames = map[string]string{
	"login": "Login", "note": "Note", "creditCard": "Credit card", "identity": "Identity", "alias": "Alias",
	"wifi": "Wi-Fi", "sshKey": "SSH key", "custom": "Custom",
}

// Numbers Proton uses for names.
var enums = map[string][]string{
	"cardType": {"", "Other", "Visa", "Mastercard", "American Express"},
	"security": {"", "WPA", "WPA2", "WPA3", "WEP"},
}

func parse(plain []byte) (*Export, error) {
	var raw rawExport
	if err := json.Unmarshal(plain, &raw); err != nil || len(raw.Vaults) == 0 {
		return nil, ErrNotExport
	}
	e := &Export{Version: raw.Version, Vaults: []string{}, Items: []Item{}}
	// Read token by token: an object, whose order a Go map would lose.
	d := json.NewDecoder(bytes.NewReader(raw.Vaults))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, ErrNotExport
	}
	for d.More() {
		var v rawVault
		if _, err := d.Token(); err != nil {
			return nil, ErrNotExport
		}
		if err := d.Decode(&v); err != nil {
			return nil, ErrNotExport
		}
		if !slices.Contains(e.Vaults, v.Name) {
			e.Vaults = append(e.Vaults, v.Name)
		}
		folders := folderPaths(v.Folders)
		for i := range v.Items {
			it := e.item(&v.Items[i])
			it.Vault, it.Folder = v.Name, folders[v.Items[i].Folder]
			e.Items = append(e.Items, it)
		}
	}
	slices.SortStableFunc(e.Items, func(a, b Item) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return e, nil
}

// folderPaths names every folder with its parents: "Shopping / Online".
func folderPaths(fs []rawFolder) map[string]string {
	byID := map[string]rawFolder{}
	for _, f := range fs {
		byID[f.ID] = f
	}
	paths := map[string]string{}
	for _, f := range fs {
		path, p := f.Name, f
		for range 32 { // a damaged file may have a loop
			up, ok := byID[p.Parent]
			if !ok {
				break
			}
			path, p = up.Name+" / "+path, up
		}
		paths[f.ID] = path
	}
	return paths
}

// item turns one entry into what is shown. It never fails: what it doesn't
// know is shown as a secret (PC-1).
func (e *Export) item(r *rawItem) Item {
	it := Item{Type: typeNames[r.Data.Type], Title: r.Data.Metadata.Name, Trashed: r.State == trashed,
		Modified: r.Modified, Files: r.Files, Fields: []*Field{}}
	if it.Type == "" {
		it.Type = "Other"
	}
	if it.Title == "" {
		it.Title = "(no title)"
	}
	s := &shown{e: e, it: &it}
	s.add("", "Alias address", Text, r.Alias)
	s.content(r.Data.Type, r.Data.Content)
	if !s.fields("extraFields", r.Data.Extra) {
		s.add("", "Extra fields", Secret, text(r.Data.Extra))
	}
	s.add("", "Note", Secret, r.Data.Metadata.Note) // PC-2

	it.Subtitle = subtitle(it.Fields)
	return it
}

// shown collects the fields of one entry.
type shown struct {
	e  *Export
	it *Item
}

// add adds a field that isn't empty.
func (s *shown) add(section, name, kind, value string) {
	if value == "" {
		return
	}
	f := &Field{ID: len(s.e.fields), Name: name, Section: section, Kind: kind}
	if kind == Text {
		f.Value = value
	} else {
		f.secret = value
	}
	s.e.fields = append(s.e.fields, f)
	s.it.Fields = append(s.it.Fields, f)
}

func (s *shown) extra(section string, xs []rawExtra) {
	for _, x := range xs {
		kind, value := extraValue(x)
		name := x.Name
		if name == "" {
			name = "Field"
		}
		s.add(section, name, kind, value)
	}
}

// content adds the fields of an entry's content: first those with a name of their own, then the others.
func (s *shown) content(typ string, raw json.RawMessage) {
	keys, content := object(raw)
	if content == nil {
		s.add("", "Content", Secret, text(raw))
	}
	done := map[string]bool{}
	for _, k := range known[typ] {
		done[k.key] = true
		v := text(content[k.key])
		if names, ok := enums[k.key]; ok {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(names) {
				v = names[n]
			}
		}
		s.add("", k.name, k.kind, v)
	}
	if typ == "login" {
		s.add("", "Websites", Text, strings.Join(urls(content, done), "\n"))
		keys, all := passkeys(content["passkeys"])
		s.add("", "Passkey", Text, strings.Join(keys, "\n"))
		done["passkeys"] = all
	}
	for _, k := range keys {
		if !done[k] && !s.fields(k, content[k]) {
			s.add("", label(k), Secret, text(content[k]))
		}
	}
}

// fields adds the fields that the user made, alone or in sections. It returns false when key holds something
// else, or holds them in a form that this version doesn't know.
func (s *shown) fields(key string, raw json.RawMessage) bool {
	var secs []rawSection
	var xs []rawExtra
	switch {
	case strings.HasSuffix(strings.ToLower(key), "sections") && json.Unmarshal(raw, &secs) == nil:
		for _, sec := range secs {
			s.extra(sec.Name, sec.Fields)
		}
		return !slices.ContainsFunc(secs, func(sec rawSection) bool { return sec.Fields == nil })
	case strings.HasPrefix(key, "extra") && json.Unmarshal(raw, &xs) == nil:
		s.extra("", xs)
		return !slices.ContainsFunc(xs, func(x rawExtra) bool { return x.Data == nil })
	}
	return false
}

// subtitle is the first of the values that tell entries of the same title
// apart.
func subtitle(fs []*Field) string {
	for _, name := range []string{"Username", "Email", "Alias address", "Network", "Cardholder", "Full name"} {
		for _, f := range fs {
			if f.Name == name && f.Section == "" && f.Value != "" {
				return f.Value
			}
		}
	}
	return ""
}

func extraValue(x rawExtra) (kind, value string) {
	kinds := map[string]struct{ kind, key string }{
		"text": {Text, "content"}, "hidden": {Secret, "content"}, "totp": {TOTP, "totpUri"}, "timestamp": {Text, "timestamp"},
	}
	if k, ok := kinds[x.Type]; ok {
		if v, there := x.Data[k.key]; there {
			value = text(v)
			if x.Type == "timestamp" {
				if day, clock, ok := strings.Cut(value, "T"); ok && strings.HasPrefix(clock, "00:00") { // a date
					value = day
				}
			}
			return k.kind, value
		}
	}
	b, err := json.Marshal(x.Data)
	if err != nil || len(x.Data) == 0 {
		return Secret, ""
	}
	return Secret, string(b)
}

// urls are the login's addresses, each once. New exports have them twice. It notes in done which of the two
// lists has the form that this version knows; the other is shown as it is (PC-1).
func urls(content map[string]json.RawMessage, done map[string]bool) []string {
	var out []string
	add := func(u string) {
		if u != "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	var plain []string
	done["urls"] = readList(content["urls"], &plain)
	for _, u := range plain {
		add(u)
	}
	var modes []struct{ URL *string }
	done["autofillUrls"] = readList(content["autofillUrls"], &modes)
	for _, m := range modes {
		if m.URL == nil {
			done["autofillUrls"] = false
			continue
		}
		add(*m.URL)
	}
	return out
}

// readList reads a list that may be missing. It returns false for something else.
func readList(raw json.RawMessage, to any) bool {
	return len(raw) == 0 || json.Unmarshal(raw, to) == nil
}

// passkeys says for which sites there is one; they can't be used here (PC-3).
// known is false when one of them has a form that this version doesn't know.
func passkeys(raw json.RawMessage) (out []string, known bool) {
	var ks []struct{ Domain, RpID, UserName string }
	if !readList(raw, &ks) {
		return nil, false
	}
	known = true
	for _, k := range ks {
		site := k.Domain
		if site == "" {
			site = k.RpID
		}
		if site == "" {
			known = false
			continue
		}
		line := "Stored for " + site
		if k.UserName != "" {
			line += " (" + k.UserName + ")"
		}
		out = append(out, line)
	}
	return out, known
}

// object reads a JSON object and returns its keys in order.
func object(raw json.RawMessage) (keys []string, m map[string]json.RawMessage) {
	if json.Unmarshal(raw, &m) != nil {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.Token() //nolint:errcheck // the opening brace
	for d.More() {
		k, err := d.Token()
		if err != nil {
			break
		}
		var skip json.RawMessage
		if d.Decode(&skip) != nil {
			break
		}
		if s, ok := k.(string); ok && !slices.Contains(keys, s) {
			keys = append(keys, s)
		}
	}
	return keys, m
}

// text is a JSON value as shown: strings and numbers as they are, nothing
// for empty ones, everything else as JSON.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	switch t := strings.TrimSpace(string(raw)); t {
	case "", "null", "[]", "{}", `""`:
		return ""
	default:
		return t
	}
}

// label makes a name from a key: "socialSecurityNumber" → "Social security
// number".
func label(key string) string {
	var b strings.Builder
	for i, r := range key {
		switch {
		case i == 0:
			b.WriteRune(unicode.ToUpper(r))
		case unicode.IsUpper(r):
			b.WriteByte(' ')
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// String keeps an export out of logs and error messages.
func (e *Export) String() string { return fmt.Sprintf("Proton Pass export, %d items", len(e.Items)) }

// GoString does the same for %#v.
func (e *Export) GoString() string { return e.String() }
