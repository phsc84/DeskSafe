//go:build js && wasm

// Command passview is the engine of the Proton Pass export viewer
// (docs/SPEC-passwords.md PW-3, PW-4), compiled to WebAssembly and run by
// web/passwords/ in the browser window. The decrypted export stays in its
// memory; the page gets the list without secrets, and single secrets when the
// user asks for them.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"syscall/js"
	"time"

	"github.com/phsc84/desksafe/internal/protonpass"
)

func main() {
	var msg []byte
	var open *protonpass.Export
	quit := make(chan struct{})

	result := func(f func() (map[string]any, error)) any {
		var r map[string]any
		err := protonpass.Recover(func() (err error) { r, err = f(); return err })
		if err != nil {
			return map[string]any{"error": err.Error(), "passphrase": errors.Is(err, protonpass.ErrPassphrase)}
		}
		return r
	}
	api := map[string]any{
		// load(bytes) takes an export; {made} is when it was exported (ms), or 0.
		"load": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return result(func() (map[string]any, error) {
				b := make([]byte, a[0].Get("length").Int())
				js.CopyBytesToGo(b, a[0])
				m, made, err := protonpass.Extract(bytes.NewReader(b), int64(len(b)))
				if err != nil {
					return nil, err
				}
				msg, open = m, nil
				ms := 0.0
				if !made.IsZero() {
					ms = float64(made.UnixMilli())
				}
				return map[string]any{"made": ms}, nil
			})
		}),
		// unlock(passphrase) returns the list as JSON, without secrets.
		"unlock": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return result(func() (map[string]any, error) {
				e, err := protonpass.Open(msg, a[0].String())
				if err != nil {
					return nil, err
				}
				b, err := json.Marshal(e)
				if err != nil {
					return nil, err
				}
				open = e
				return map[string]any{"list": string(b)}, nil
			})
		}),
		// secret(id) returns the value of one secret field.
		"secret": js.FuncOf(func(_ js.Value, a []js.Value) any {
			if open == nil {
				return nil
			}
			if v, ok := open.Reveal(a[0].Int()); ok {
				return v
			}
			return nil
		}),
		// totp(id) returns the current code and its remaining seconds.
		"totp": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return result(func() (map[string]any, error) {
				if open == nil {
					return nil, errors.New("Locked.")
				}
				code, left, err := open.Code(a[0].Int(), time.Now())
				return map[string]any{"code": code, "remaining": left}, err
			})
		}),
		// quit ends the program, so that its memory can be freed.
		"quit": js.FuncOf(func(js.Value, []js.Value) any {
			msg, open = nil, nil
			close(quit)
			return nil
		}),
	}
	js.Global().Call("passviewReady", js.ValueOf(api))
	<-quit
}
