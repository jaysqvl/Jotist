package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCLIDeviceIdentifiesAndCleansClients(t *testing.T) {
	for _, tc := range []struct {
		name     string
		header   *string
		cliToken bool
		device   string
		isCLI    bool
	}{
		{name: "web or API request"},
		{name: "older CLI or script using its login", cliToken: true, isCLI: true},
		{name: "named device", header: stringPtr("  offsite agent "), device: "offsite agent", isCLI: true},
		{name: "blank name", header: stringPtr(""), isCLI: true},
		{name: "control and invalid bytes", header: stringPtr("lap\x1b[31mtop\xff"), device: "lap[31mtop", isCLI: true},
		{name: "long name", header: stringPtr(strings.Repeat("語", 80)), device: strings.Repeat("語", maxCLIDeviceLength), isCLI: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/", nil)
			c.Set("cli_token", tc.cliToken)
			if tc.header != nil {
				c.Request.Header.Set(cliDeviceHeader, *tc.header)
			}
			device, isCLI := cliDevice(c)
			require.Equal(t, tc.isCLI, isCLI)
			require.Equal(t, tc.device, device)
		})
	}
}
