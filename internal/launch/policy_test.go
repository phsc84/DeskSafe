package launch

import "testing"

func TestForces(t *testing.T) { // SPEC-passwords PSEC-6
	for s, want := range map[string]bool{
		"":                                      false,
		"{}":                                    false,
		`{"*":{"installation_mode":"blocked"}}`: false,
		`{"*":{"installation_mode":"allowed"},"abc":{"installation_mode":"force_installed"}}`:   true,
		`{"abc":{"installation_mode":"normal_installed","update_url":"https://example.com/x"}}`: true,
		`not JSON`: false,
	} {
		if got := forces(s); got != want {
			t.Errorf("%s: %v", s, got)
		}
	}
}
