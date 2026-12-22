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

// Export is the content of an export. Encoded as JSON it has no secrets:
// Field.value isn't exported, and Field.Value is empty for secret fields.
type Export struct {
	Version string   `json:"version"`
	Vaults  []string `json:"vaults"` // names, in the file's order
	Items   []Item   `json:"items"`  // by title

	fields []*Field // by Field.ID
}

// Item is one entry of a vault.
type Item struct {
	Type     string   `json:"type"` // as shown: "Login", "Note", …
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"` // user name, email, network, …
	Vault    string   `json:"vault"`
	Folder   string   `json:"folder,omitempty"`
	Trashed  bool     `json:"trashed,omitempty"`
	Modified int64    `json:"modified,omitempty"` // seconds since 1970
	Fields   []*Field `json:"fields"`
	// Files are the names of attachments; they are in the ZIP, unencrypted
	// by DeskSafe's reading and not shown.
	Files []string `json:"files,omitempty"`
}

// Field is one value of an item.
type Field struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Section string `json:"section,omitempty"`
	Kind    string `json:"kind"`
	Value   string `json:"value,omitempty"` // only for Text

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
			Extra   []rawExtra      `json:"extraFields"`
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
	add := func(section, name, kind, value string) {
		if value == "" {
			return
		}
		f := &Field{ID: len(e.fields), Name: name, Section: section, Kind: kind}
		if kind == Text {
			f.Value = value
		} else {
			f.secret = value
		}
		e.fields = append(e.fields, f)
		it.Fields = append(it.Fields, f)
	}
	extra := func(section string, xs []rawExtra) {
		for _, x := range xs {
			kind, value := extraValue(x)
			name := x.Name
			if name == "" {
				name = "Field"
			}
			add(section, name, kind, value)
		}
	}

	add("", "Alias address", Text, r.Alias)
	keys, content := object(r.Data.Content)
	done := map[string]bool{}
	for _, k := range known[r.Data.Type] {
		done[k.key] = true
		v := text(content[k.key])
		if names, ok := enums[k.key]; ok {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(names) {
				v = names[n]
			}
		}
		add("", k.name, k.kind, v)
	}
	if r.Data.Type == "login" {
		done["urls"], done["autofillUrls"], done["passkeys"] = true, true, true
		add("", "Websites", Text, strings.Join(urls(content), "\n"))
		add("", "Passkey", Text, passkeys(content["passkeys"]))
	}
	for _, k := range keys {
		if done[k] {
			continue
		}
		var secs []rawSection
		var xs []rawExtra
		switch {
		case strings.HasSuffix(strings.ToLower(k), "sections") && json.Unmarshal(content[k], &secs) == nil:
			for _, s := range secs {
				extra(s.Name, s.Fields)
			}
		case strings.HasPrefix(k, "extra") && json.Unmarshal(content[k], &xs) == nil:
			extra("", xs)
		default:
			add("", label(k), Secret, text(content[k]))
		}
	}
	extra("", r.Data.Extra)
	add("", "Note", Secret, r.Data.Metadata.Note) // PC-2

	it.Subtitle = subtitle(it.Fields)
	return it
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
	switch x.Type {
	case "text":
		return Text, text(x.Data["content"])
	case "hidden":
		return Secret, text(x.Data["content"])
	case "totp":
		return TOTP, text(x.Data["totpUri"])
	case "timestamp":
		v := text(x.Data["timestamp"])
		day, _, _ := strings.Cut(v, "T")
		return Text, day
	}
	b, err := json.Marshal(x.Data)
	if err != nil || len(x.Data) == 0 {
		return Secret, ""
	}
	return Secret, string(b)
}

// urls are the login's addresses, each once. New exports have them twice.
func urls(content map[string]json.RawMessage) []string {
	var plain []string
	var modes []struct{ URL string }
	json.Unmarshal(content["urls"], &plain)         //nolint:errcheck // none
	json.Unmarshal(content["autofillUrls"], &modes) //nolint:errcheck // none
	for _, m := range modes {
		plain = append(plain, m.URL)
	}
	var out []string
	for _, u := range plain {
		if u != "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// passkeys says for which sites there is one; they can't be used here (PC-3).
func passkeys(raw json.RawMessage) string {
	var ks []struct{ Domain, RpID, UserName string }
	if json.Unmarshal(raw, &ks) != nil {
		return ""
	}
	var out []string
	for _, k := range ks {
		site := k.Domain
		if site == "" {
			site = k.RpID
		}
		line := "Stored for " + site
		if k.UserName != "" {
			line += " (" + k.UserName + ")"
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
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
