package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInstallScriptInstallsOnlyJotist(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a Unix shell")
	}
	// Settings shows a command for sh. Older instructions piped the script to bash.
	for _, tc := range []struct {
		name, shell, argument, jotistURL, expectedURL, machine, architecture string
	}{
		{"argument", "sh", "https://argument.example/", "https://jotist.example", "https://argument.example", "x86_64", "amd64"},
		{"Jotist environment", "sh", "", "https://jotist.example", "https://jotist.example", "x86_64", "amd64"},
		{"legacy environment ignored", "bash", "", "", "http://localhost:8080", "x86_64", "amd64"},
		{"Linux ARM64", "bash", "", "https://jotist.example", "https://jotist.example", "aarch64", "arm64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			toolsDir := filepath.Join(dir, "tools")
			installDir := filepath.Join(dir, "install")
			tmpDir := filepath.Join(dir, "tmp")
			for _, path := range []string{toolsDir, tmpDir} {
				require.NoError(t, os.Mkdir(path, 0700))
			}
			fixture := filepath.Join(dir, "downloaded-cli")
			require.NoError(t, os.WriteFile(fixture, []byte("#!/bin/sh\nprintf 'Jotist CLI\\n'\n"), 0700))
			require.NoError(t, os.WriteFile(filepath.Join(toolsDir, "uname"), []byte("#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo "+tc.machine+" ;; esac\n"), 0700))
			require.NoError(t, os.WriteFile(filepath.Join(toolsDir, "curl"), []byte(`#!/bin/sh
while [ "$#" -gt 0 ]; do
    case "$1" in
        --output) shift; target="$1" ;;
        --) shift; printf '%s' "$1" > "$CLI_TEST_DOWNLOAD_URL" ;;
    esac
    shift
done
cp "$CLI_TEST_BINARY" "$target"
`), 0700))
			downloadURL := filepath.Join(dir, "download-url")
			args := []string{"-s", "--"}
			if tc.argument != "" {
				args = append(args, tc.argument)
			}
			cmd := exec.Command(tc.shell, args...)
			cmd.Stdin = strings.NewReader(installScript)
			cmd.Env = append(os.Environ(),
				"PATH="+toolsDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"JOTIST_INSTALL_DIR="+installDir,
				"JOTIST_SERVER_URL="+tc.jotistURL,
				"SCRIBERR_SERVER_URL=https://legacy.example",
				"CLI_TEST_BINARY="+fixture,
				"CLI_TEST_DOWNLOAD_URL="+downloadURL,
				"TMPDIR="+tmpDir,
			)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
			// The chosen folder isn't on the PATH, so the command needs its full path.
			require.Contains(t, string(output), "'"+installDir+"/jotist' login --server '"+tc.expectedURL+"'\n")
			url, err := os.ReadFile(downloadURL)
			require.NoError(t, err)
			require.Equal(t, tc.expectedURL+"/api/v1/cli/download?os=linux&arch="+tc.architecture, string(url))
			files, err := os.ReadDir(installDir)
			require.NoError(t, err)
			require.Len(t, files, 1)
			require.Equal(t, "jotist", files[0].Name())
			output, err = exec.Command(filepath.Join(installDir, "jotist"), "--help").CombinedOutput()
			require.NoError(t, err)
			require.Equal(t, "Jotist CLI\n", string(output))
			files, err = os.ReadDir(tmpDir)
			require.NoError(t, err)
			require.Empty(t, files)
		})
	}
}

func TestInstallScriptPointsWindowsShellsToPowerShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake uname requires a Unix shell")
	}
	tools := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tools, "uname"), []byte("#!/bin/sh\necho MINGW64_NT-10.0-26100\n"), 0700))
	cmd := exec.Command("sh", "-s", "--", "https://jotist.example")
	cmd.Stdin = strings.NewReader(installScript)
	cmd.Env = append(os.Environ(), "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := cmd.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(output), "PowerShell")
}

func TestInstallScriptRefusesWebPage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("installer requires a Unix shell")
	}
	server := webPageServer()
	defer server.Close()
	folder := filepath.Join(t.TempDir(), "install")
	cmd := exec.Command("sh", "-s", "--", server.URL)
	cmd.Stdin = strings.NewReader(installScript)
	cmd.Env = append(os.Environ(), "JOTIST_INSTALL_DIR="+folder)
	output, err := cmd.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(output), server.URL+" sent a web page")
	require.NoDirExists(t, folder)
}

// webPageServer answers every address the way a sign-in page in front of Jotist does.
func webPageServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html>"))
	}))
}

func TestWindowsInstallScript(t *testing.T) {
	found := false
	// Windows PowerShell and PowerShell 7 differ in small ways, and people have either.
	for _, name := range []string{"powershell", "pwsh"} {
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		found = true
		t.Run(name, func(t *testing.T) { testWindowsInstallScript(t, name) })
	}
	if !found {
		t.Skip("installer requires PowerShell")
	}
}

func testWindowsInstallScript(t *testing.T, powershell string) {
	var release atomic.Value
	release.Store("first release")
	router := gin.New()
	router.GET("/install.ps1", (&Handler{}).GetWindowsInstallScript)
	router.GET("/api/v1/cli/download", func(c *gin.Context) {
		require.Equal(t, "arch=amd64&os=windows", c.Request.URL.Query().Encode())
		c.Data(http.StatusOK, "application/octet-stream", []byte(release.Load().(string)))
	})
	server := httptest.NewServer(router)
	defer server.Close()
	run := func(script string, environment ...string) (string, error) {
		cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.Env = append(append(os.Environ(), "JOTIST_SERVER_URL="+server.URL), environment...)
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	// Settings shows this command after setting JOTIST_SERVER_URL.
	const install = `irm "$env:JOTIST_SERVER_URL/install.ps1" | iex; `

	t.Run("chosen folder", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "chosen folder")
		program := filepath.Join(folder, "jotist.exe")
		for _, version := range []string{"first release", "second release"} {
			release.Store(version)
			output, err := run(install+`"after: $ErrorActionPreference"`, "JOTIST_INSTALL_DIR="+folder)
			require.NoError(t, err, output)
			require.Contains(t, output, "& '"+program+"' login --server '"+server.URL+"'")
			require.Contains(t, output, "after: Continue")
			installed, err := os.ReadFile(program)
			require.NoError(t, err)
			require.Equal(t, version, string(installed))
		}

		page := webPageServer()
		defer page.Close()
		output, err := run(`$script = irm "$env:JOTIST_SERVER_URL/install.ps1"; $env:JOTIST_SERVER_URL = $env:JOTIST_TEST_PAGE; iex $script`,
			"JOTIST_INSTALL_DIR="+folder, "JOTIST_TEST_PAGE="+page.URL)
		require.Error(t, err)
		require.Contains(t, output, "sent a web page")
		installed, err := os.ReadFile(program)
		require.NoError(t, err)
		require.Equal(t, "second release", string(installed))
		files, err := os.ReadDir(folder)
		require.NoError(t, err)
		require.Len(t, files, 1)
	})

	t.Run("default folder and PATH", func(t *testing.T) {
		if runtime.GOOS != "windows" || os.Getenv("CI") == "" {
			t.Skip("changes the PATH of the Windows account that runs it")
		}
		local := t.TempDir()
		folder := local + `\Programs\Jotist`
		output, err := run(`$ErrorActionPreference = 'Stop'
$settings = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
$before = $settings.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
try {
    $settings.SetValue('Path', '%JOTIST_TEST%\bin;C:\[tools];', 'ExpandString')
    `+install+install+`
    'saved: ' + $settings.GetValue('Path', '', 'DoNotExpandEnvironmentNames') + ' as ' + $settings.GetValueKind('Path')
    'found: ' + (Get-Command jotist).Source
} finally { $settings.SetValue('Path', $before, 'ExpandString') }`, "LOCALAPPDATA="+local)
		require.NoError(t, err, output)
		require.Contains(t, output, `saved: %JOTIST_TEST%\bin;C:\[tools];`+folder+" as ExpandString")
		require.Contains(t, output, "found: "+folder+`\jotist.exe`)
		require.Contains(t, output, "authenticate: jotist login --server '"+server.URL+"'")
	})
}
