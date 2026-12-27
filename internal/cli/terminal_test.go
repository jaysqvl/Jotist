package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTerminalOutputDropsControlCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screen")
	file, err := os.Create(path)
	require.NoError(t, err)
	text := "a\tb\n\x1b]0;title\a\u009b31mZoë 録音\r\n"
	written, err := terminalOutput{file}.Write([]byte(text))
	require.NoError(t, err)
	require.Equal(t, len(text), written)
	require.NoError(t, file.Close())
	shown, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "a\tb\n]0;title31mZoë 録音\n", string(shown))
}
