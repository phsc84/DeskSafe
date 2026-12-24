package protonpass

import (
	"slices"
	"testing"
)

// TestUnknownForms: content in a form this version doesn't know is shown as it is, never left out without a
// word (PC-1, SF-7); what is only empty isn't shown.
func TestUnknownForms(t *testing.T) {
	e, err := parse([]byte(`{"version":"9","vaults":{"a":{"name":"V","items":[
		{"data":{"type":"login","metadata":{"name":"forms"},"content":{"urls":{"main":"a"},"passkeys":"k",
			"extraSections":[{"sectionName":"S","rows":[1]}],"extraThings":[{"fieldName":"F","value":2}]},
			"extraFields":[{"fieldName":"T","type":"text","data":{"richText":"r"}}]}},
		{"data":{"type":"note","metadata":{"name":"list"},"content":["x"]}},
		{"data":{"type":"login","metadata":{"name":"empty"},"content":{"urls":[""],"autofillUrls":null,"passkeys":[],
			"extraSections":[{"sectionName":"S","sectionFields":[]}],"extraFields":[{"fieldName":"F","type":"text","data":{"content":""}}]}}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for title, want := range map[string][]string{
		"forms": {`Urls=*{"main":"a"}`, "Passkeys=*k", `Extra sections=*[{"sectionName":"S","rows":[1]}]`,
			`Extra things=*[{"fieldName":"F","value":2}]`, `T=*{"richText":"r"}`},
		"list":  {`Content=*["x"]`},
		"empty": nil,
	} {
		if got := show(t, e, find(t, e, title)); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", title, got, want)
		}
	}
}

// TestUnknownListEntries: the same for lists whose entries have another form (PC-1, SF-41).
func TestUnknownListEntries(t *testing.T) {
	e, err := parse([]byte(`{"version":"9","vaults":{"a":{"name":"V","items":[
		{"data":{"type":"login","metadata":{"name":"lists"},"content":{"urls":[{"address":"a"}],"autofillUrls":[{"url":"https://b"},{"address":"c"}],
			"passkeys":[{"domain":"d"},{"site":"e"}]},"extraFields":[{"fieldName":"F","type":"new","value":"v"}]}},
		{"data":{"type":"login","metadata":{"name":"types"},"content":{"passkeys":[{"domain":7}]},"extraFields":{"F":"v"}}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for title, want := range map[string][]string{
		"lists": {"Websites=https://b", "Passkey=Stored for d", `Urls=*[{"address":"a"}]`, `Autofill urls=*[{"url":"https://b"},{"address":"c"}]`,
			`Passkeys=*[{"domain":"d"},{"site":"e"}]`, `Extra fields=*[{"fieldName":"F","type":"new","value":"v"}]`},
		"types": {`Passkeys=*[{"domain":7}]`, `Extra fields=*{"F":"v"}`},
	} {
		if got := show(t, e, find(t, e, title)); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", title, got, want)
		}
	}
}
