package api

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jaysqvl/Jotist/internal/database"
	"github.com/jaysqvl/Jotist/internal/repository"
	"github.com/jaysqvl/Jotist/pkg/logger"

	"github.com/gin-gonic/gin"
)

// cliDeviceHeader names the machine or agent a CLI request came from.
const cliDeviceHeader = "X-Jotist-CLI-Device"

const maxCLIDeviceLength = 64

// recordCLIActivity adds a recording to the CLI tab once the server has accepted
// CLI work on it. The tab is only history, so a failed write is logged rather
// than failing work that has already been accepted.
func recordCLIActivity(c *gin.Context, jobID string) {
	device, ok := cliDevice(c)
	if !ok {
		return
	}
	// The client may disconnect as soon as its work is accepted.
	ctx := context.WithoutCancel(c.Request.Context())
	if err := repository.RecordCLIActivity(ctx, database.DB, jobID, device, c.ClientIP()); err != nil {
		logger.Warn("Could not record CLI activity", "job_id", jobID, "error", err)
	}
}

// cliDevice reports whether the CLI sent this request, and from which device. Older
// CLIs and scripts that use the CLI's login are recognized by its token.
func cliDevice(c *gin.Context) (string, bool) {
	names := c.Request.Header.Values(cliDeviceHeader)
	if len(names) == 0 {
		return "", c.GetBool("cli_token")
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, names[0]))
	if runes := []rune(name); len(runes) > maxCLIDeviceLength {
		name = strings.TrimSpace(string(runes[:maxCLIDeviceLength]))
	}
	return name, true
}
