package launch

import "encoding/json"

// forces reports whether Chrome's ExtensionSettings policy (JSON: extension
// ids with their settings) installs extensions.
func forces(settings string) bool {
	var m map[string]struct {
		Mode string `json:"installation_mode"`
	}
	if json.Unmarshal([]byte(settings), &m) != nil {
		return false
	}
	for _, s := range m {
		if forced(s.Mode) {
			return true
		}
	}
	return false
}

func forced(mode string) bool { return mode == "force_installed" || mode == "normal_installed" }
