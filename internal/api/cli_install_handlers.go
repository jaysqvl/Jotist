package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

const ArchAMD64 = "amd64"

// DownloadCLIBinary serves the requested CLI binary
// GET /api/cli/download
func (h *Handler) DownloadCLIBinary(c *gin.Context) {
	osName := c.Query("os")
	arch := c.Query("arch")

	if osName == "" || arch == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "os and arch query parameters are required"})
		return
	}

	// Map to filename
	// Supported: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64
	var filename string
	switch osName {
	case "linux":
		if arch == ArchAMD64 {
			filename = "jotist-linux-amd64"
		} else if arch == "arm64" {
			filename = "jotist-linux-arm64"
		}
	case "darwin":
		if arch == ArchAMD64 {
			filename = "jotist-darwin-amd64"
		} else if arch == "arm64" {
			filename = "jotist-darwin-arm64"
		}
	case "windows":
		if arch == ArchAMD64 {
			filename = "jotist-windows-amd64.exe"
		}
	}

	if filename == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported OS or architecture"})
		return
	}

	// Path to binaries
	// In Docker: /app/bin/cli
	// Local dev: ./bin/cli
	baseDir := "bin/cli"
	if _, err := os.Stat("/app/bin/cli"); err == nil {
		baseDir = "/app/bin/cli"
	}

	filePath := filepath.Join(baseDir, filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Binary not found"})
		return
	}

	c.FileAttachment(filePath, filename)
}

// Some Linux distributions have no bash, so this has to run in any POSIX shell.
const installScript = `#!/bin/sh

set -eu

SERVER_URL="${1:-${JOTIST_SERVER_URL:-http://localhost:8080}}"
SERVER_URL="${SERVER_URL%/}"
INSTALL_DIR="${JOTIST_INSTALL_DIR:-/usr/local/bin}"
BINARY_NAME="jotist"

case "$SERVER_URL" in
    http://*|https://*) ;;
    *)
        echo "Server URL must begin with http:// or https://"
        exit 1
        ;;
esac

TMP_BINARY="$(mktemp "${TMPDIR:-/tmp}/jotist.XXXXXX")"
trap 'rm -f "$TMP_BINARY"' EXIT

# Detect OS and Arch
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$OS" in
    mingw*|msys*|cygwin*)
        echo "On Windows, run the PowerShell command from Settings > CLI instead."
        exit 1
        ;;
esac

if [ "$ARCH" = "x86_64" ]; then
    ARCH="amd64"
elif [ "$ARCH" = "aarch64" ] || [ "$ARCH" = "arm64" ]; then
    ARCH="arm64"
else
    echo "Unsupported architecture: $ARCH"
    exit 1
fi

echo "Detected OS: $OS, Arch: $ARCH"

# Construct download URL
DOWNLOAD_URL="$SERVER_URL/api/v1/cli/download?os=$OS&arch=$ARCH"

echo "Downloading CLI from $DOWNLOAD_URL..."
CONTENT_TYPE="$(curl --fail --silent --show-error --location --output "$TMP_BINARY" --write-out '%{content_type}' -- "$DOWNLOAD_URL")"
case "$CONTENT_TYPE" in
    text/*)
        echo "$SERVER_URL sent a web page instead of the program. Check the address."
        exit 1
        ;;
esac

chmod 0755 "$TMP_BINARY"

# Handle macOS security protections
if [ "$OS" = "darwin" ]; then
    echo "Applying macOS security fixes..."
    
    # 1. Remove quarantine attribute (Gatekeeper)
    echo "Removing quarantine attribute..."
    xattr -d com.apple.quarantine "$TMP_BINARY" 2>/dev/null || echo "  (No quarantine attribute found or failed to remove)"

    # 2. Ad-hoc sign the binary (Required for arm64)
    echo "Signing binary..."
    codesign -s - -f "$TMP_BINARY" || echo "  (Code signing failed, but might not be strictly necessary if already signed)"
fi

echo "Installing to $INSTALL_DIR..."
[ -d "$INSTALL_DIR" ] || mkdir -p "$INSTALL_DIR" 2>/dev/null || sudo mkdir -p "$INSTALL_DIR"
if [ -w "$INSTALL_DIR" ]; then
    install -m 0755 "$TMP_BINARY" "$INSTALL_DIR/$BINARY_NAME"
else
    sudo install -m 0755 "$TMP_BINARY" "$INSTALL_DIR/$BINARY_NAME"
fi

echo "Successfully installed $BINARY_NAME to $INSTALL_DIR/$BINARY_NAME"

case ":$PATH:" in
    *":$INSTALL_DIR:"*) COMMAND="$BINARY_NAME" ;;
    *) COMMAND="'$INSTALL_DIR/$BINARY_NAME'" ;;
esac
echo "Please run this to authenticate: $COMMAND login --server '$SERVER_URL'"

echo "Installation complete!"
`

// GetInstallScript serves the installation script
// GET /api/cli/install
func (h *Handler) GetInstallScript(c *gin.Context) {
	c.Header("Content-Type", "text/x-shellscript")
	c.Header("Cache-Control", "public, max-age=300")
	c.String(http.StatusOK, installScript)
}

// It runs through Invoke-Expression, so the outer block keeps its settings out of
// the user's session.
const windowsInstallScript = `& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # Drawing progress slows downloads in Windows PowerShell.

    $server = if ($env:JOTIST_SERVER_URL) { $env:JOTIST_SERVER_URL.TrimEnd('/') } else { 'http://localhost:8080' }
    if ($server -notmatch '^https?://') { throw 'JOTIST_SERVER_URL must begin with http:// or https://' }

    $folder = if ($env:JOTIST_INSTALL_DIR) { $env:JOTIST_INSTALL_DIR } else { "$env:LOCALAPPDATA\Programs\Jotist" }
    $program = Join-Path $folder 'jotist.exe'
    New-Item -ItemType Directory -Force $folder | Out-Null

    Write-Host "Downloading the CLI from $server..."
    try {
        $download = Invoke-WebRequest -UseBasicParsing -PassThru -Uri "$server/api/v1/cli/download?os=windows&arch=amd64" -OutFile "$program.new"
        if ("$($download.Headers['Content-Type'])" -like 'text/*') { throw "$server sent a web page instead of the program. Check the address." }
        try { Move-Item -Force -LiteralPath "$program.new" $program } catch {
            throw "Could not replace $program. Stop any jotist command that is still running and try again. $_"
        }
    } finally {
        Remove-Item -LiteralPath "$program.new" -ErrorAction SilentlyContinue
    }

    # A folder you chose yourself is yours to add to the PATH.
    $command = "& '$($program -replace "'", "''")'"
    if (-not $env:JOTIST_INSTALL_DIR) {
        $command = 'jotist'
        # Only the registry gives the PATH as it was saved, with entries such as
        # %JAVA_HOME%\bin. Saving the expanded one would freeze them.
        $settings = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
        $saved = "$($settings.GetValue('Path', '', 'DoNotExpandEnvironmentNames'))".TrimEnd(';')
        if (([Environment]::ExpandEnvironmentVariables($saved) -split ';') -notcontains $folder) {
            $settings.SetValue('Path', "$saved;$folder".TrimStart(';'), 'ExpandString')
            # Removing a variable, even one that does not exist, tells open programs to reload.
            [Environment]::SetEnvironmentVariable('JotistPathChanged', [NullString]::Value, 'User')
        }
        if (($env:Path -split ';') -notcontains $folder) { $env:Path += ";$folder" }
    }

    Write-Host "Installed $program"
    Write-Host "Please run this to authenticate: $command login --server '$server'"
}
`

// GetWindowsInstallScript serves the PowerShell installation script
// GET /install.ps1
func (h *Handler) GetWindowsInstallScript(c *gin.Context) {
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=300")
	c.String(http.StatusOK, windowsInstallScript)
}
