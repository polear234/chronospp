//go:build windows || js

package repl

import (
	"errors"
	"io"
	"os"
)

type lineEditor struct{}

func newLineEditor(f *os.File, out io.Writer) (*lineEditor, error) {
	return nil, errors.New("no terminal support")
}

func (le *lineEditor) Close()                             {}
func (le *lineEditor) SetCompleter(func(string) []string) {}
func (le *lineEditor) SetHistory([]string)                {}

func (le *lineEditor) ReadLine(prompt string) (string, bool) { return "", false }
