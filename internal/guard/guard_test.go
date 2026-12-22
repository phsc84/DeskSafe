package guard

import (
	"errors"
	"strings"
	"testing"
)

func TestCall(t *testing.T) {
	if err := Call(func() error { return nil }); err != nil {
		t.Errorf("no error: %v", err)
	}
	want := errors.New("x")
	if err := Call(func() error { return want }); err != want {
		t.Errorf("own error: %v", err)
	}
	err := Call(func() error { var b []byte; _ = b[len(b)+1]; return nil })
	if !errors.Is(err, ErrPanic) || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("panic: %v", err)
	}
	if !strings.Contains(string(Stack(err)), "guard_test.go") {
		t.Error("the stack doesn't name the place")
	}
	if Stack(want) != nil {
		t.Error("a stack for an ordinary error")
	}
}
