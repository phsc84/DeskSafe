//go:build !windows

package gui

import "errors"

// Run needs Windows.
func Run(Options) error { return errors.New("the window is only available on Windows") }
