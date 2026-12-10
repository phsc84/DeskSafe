package wasmrt

import (
	"context"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/third_party/libde265"
)

// TestReactor instantiates libde265 (a WASI reactor) twice from one
// compiled module and calls its ABI version function.
func TestReactor(t *testing.T) {
	m := New("libde265", libde265.Wasm, Options{MemoryLimit: 64 << 20})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		mod, err := m.Instantiate(ctx)
		if err != nil {
			t.Fatal(err)
		}
		res, err := mod.ExportedFunction("ds_abi_version").Call(ctx)
		if err != nil || res[0] != 2 {
			t.Fatalf("ds_abi_version = %v, %v", res, err)
		}
		mod.Close(ctx)
	}
}

func TestCompileError(t *testing.T) {
	m := New("broken", []byte("not wasm"), Options{})
	if err := m.Compile(); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("err = %v", err)
	}
	if _, err := m.Instantiate(context.Background()); err == nil {
		t.Fatal("instantiating a broken module worked")
	}
}

func TestTailBuffer(t *testing.T) {
	b := &tailBuffer{max: 8}
	b.Write([]byte("hello "))
	b.Write([]byte("world\n"))
	if got := b.String(); got != "o world" {
		t.Errorf("got %q", got)
	}
}
