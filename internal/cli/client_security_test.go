package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUploadSessionsStayPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits")
	}
	configDir := t.TempDir()
	t.Setenv("HOME", configDir)
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("APPDATA", configDir)
	session := &cachedUploadSession{ID: "session", Token: "secret", ChunkSize: 1024, Fingerprint: "fingerprint"}
	require.NoError(t, writeCachedUploadSession(session))
	path, err := uploadSessionPath("fingerprint")
	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())

	require.NoError(t, os.Chmod(filepath.Dir(path), 0755))
	loaded, err := readCachedUploadSession("fingerprint")
	require.NoError(t, err)
	require.Equal(t, session, loaded)
	info, err = os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0700), info.Mode().Perm())
}
