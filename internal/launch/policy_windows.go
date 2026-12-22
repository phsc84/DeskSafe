//go:build windows

package launch

import "golang.org/x/sys/windows/registry"

// ForcedExtensions reports whether a policy on this PC makes Chrome install
// extensions. They may load despite --disable-extensions (SPEC-passwords
// PSEC-6).
func ForcedExtensions() bool {
	const base = `SOFTWARE\Policies\Google\Chrome`
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if k, err := registry.OpenKey(root, base+`\ExtensionInstallForcelist`, registry.QUERY_VALUE); err == nil {
			names, _ := k.ReadValueNames(-1)
			k.Close()
			if len(names) > 0 {
				return true
			}
		}
		if k, err := registry.OpenKey(root, base, registry.QUERY_VALUE); err == nil {
			s, _, _ := k.GetStringValue("ExtensionSettings")
			k.Close()
			if forces(s) {
				return true
			}
		}
		// The same policy written as one key per extension.
		if k, err := registry.OpenKey(root, base+`\ExtensionSettings`, registry.ENUMERATE_SUB_KEYS); err == nil {
			ids, _ := k.ReadSubKeyNames(-1)
			k.Close()
			for _, id := range ids {
				e, err := registry.OpenKey(root, base+`\ExtensionSettings\`+id, registry.QUERY_VALUE)
				if err != nil {
					continue
				}
				mode, _, _ := e.GetStringValue("installation_mode")
				e.Close()
				if forced(mode) {
					return true
				}
			}
		}
	}
	return false
}
