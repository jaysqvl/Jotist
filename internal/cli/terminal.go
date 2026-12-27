package cli

import (
	"io"
	"os"
	"strings"
	"unicode"
)

// terminalOutput drops control characters, so that a file name, a transcript or a
// server's answer cannot take over the terminal it is shown in. Files and other
// programs get the exact text.
type terminalOutput struct{ file *os.File }

func (t terminalOutput) Write(data []byte) (int, error) {
	text := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, string(data))
	if _, err := t.file.WriteString(text); err != nil {
		return 0, err
	}
	return len(data), nil
}

func isTerminal(out io.Writer) bool {
	if _, ok := out.(terminalOutput); ok {
		return true
	}
	file, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
