package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestLoginReturnsToSavedServerAndNamesDevice(t *testing.T) {
	resetTestConfig(t)
	var device string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		device = request["device_name"]
		// Refusing here keeps the test from opening a browser.
		http.Error(w, "stop", http.StatusTeapot)
	}))
	defer server.Close()
	viper.Set("server_url", server.URL)
	previousServer := serverURL
	defer func() { serverURL = previousServer }()

	require.ErrorContains(t, runLogin(loginCmd, nil), server.URL)
	require.NotEmpty(t, device)
	require.Equal(t, strings.TrimSpace(computerName()), device)

	viper.Set("device_name", "offsite agent\n")
	require.Error(t, runLogin(loginCmd, nil))
	require.Equal(t, "offsite agent", device)
}
