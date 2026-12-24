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
