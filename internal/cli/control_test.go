package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestControlCommandsUseAuthenticatedRecoveryAndQueueRoutes(t *testing.T) {
	for _, tc := range []struct {
		args               []string
		method, path, body string
	}{
		{[]string{"runs", "recovery", "job", "run"}, "GET", "/api/v1/transcription/job/runs/run/recovery", ""},
		{[]string{"runs", "resume", "job", "run"}, "POST", "/api/v1/transcription/job/runs/run/resume", ""},
		{[]string{"queue", "add", "job", "--body", "-"}, "POST", "/api/v1/transcription/job/queue", `{"profile_id":"saved","parameters":{"device":"cpu","recovery_mode":"fixed","hf_token_source":"default"}}`},
		{[]string{"profiles", "freeze-adaptive", "profile", "--body", "-"}, "POST", "/api/v1/profiles/profile/freeze-adaptive", `{"plan_id":"plan","expected_revision":2,"expected_generation":1}`},
		{[]string{"settings", "update", "--body", "-"}, "PUT", "/api/v1/user/settings", `{"hf_token":"private-token"}`},
	} {
		t.Run(tc.path+tc.method, func(t *testing.T) {
			called := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				require.Equal(t, tc.method, r.Method)
				require.Equal(t, tc.path, r.URL.Path)
				require.Equal(t, "Bearer test-login", r.Header.Get("Authorization"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Equal(t, tc.body, string(body))
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer server.Close()
			viper.Set("server_url", server.URL)
			viper.Set("token", "test-login")
			defer viper.Reset()
			root := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true}
			root.AddCommand(controlCommands()...)
			var output bytes.Buffer
			root.SetOut(&output)
			root.SetIn(bytes.NewBufferString(tc.body))
			root.SetArgs(tc.args)
			require.NoError(t, root.Execute())
			require.True(t, called)
			require.NotContains(t, output.String(), "private-token")
		})
	}
}

func TestControlRequestRejectsExternalURLAndRedirect(t *testing.T) {
	home := resetTestConfig(t)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	foreignCalls := 0
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { foreignCalls++ }))
	defer foreign.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, foreign.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	cfg := &Config{ServerURL: server.URL, Token: "private-login"}
	for _, path := range []string{foreign.URL, "//example.org/api/v1/models", "/outside"} {
		_, err := controlRequest(context.Background(), cfg, "GET", path, nil)
		require.Error(t, err)
	}
	_, err := controlRequest(context.Background(), cfg, "GET", "/api/v1/transcription/models", nil)
	require.ErrorContains(t, err, "redirects to "+foreign.URL)
	viper.Set("server_url", server.URL)
	viper.Set("token", "private-login")
	recording := filepath.Join(home, "meeting.m4a")
	require.NoError(t, os.WriteFile(recording, []byte("audio"), 0600))
	require.ErrorContains(t, UploadFile(recording), "redirects to "+foreign.URL)
	require.Zero(t, foreignCalls)
}

func TestRequestsFollowTheServerFromHTTPToHTTPS(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer private-login", r.Header.Get("Authorization"))
		_, _ = io.Copy(w, r.Body)
	}))
	defer secure.Close()
	status := http.StatusPermanentRedirect
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, secure.URL+r.URL.Path, status)
	}))
	defer server.Close()
	transport := http.DefaultTransport.(*http.Transport)
	transport.TLSClientConfig = secure.Client().Transport.(*http.Transport).TLSClientConfig
	defer func() { transport.TLSClientConfig = nil }()

	cfg := &Config{ServerURL: server.URL, Token: "private-login"}
	body := `{"profile_id":"saved"}`
	reply, err := controlRequest(context.Background(), cfg, "POST", "/api/v1/transcription/job/queue", []byte(body))
	require.NoError(t, err)
	require.Equal(t, body, string(reply))

	// This kind of redirect would turn the request into a GET without its body.
	status = http.StatusMovedPermanently
	_, err = controlRequest(context.Background(), cfg, "POST", "/api/v1/transcription/job/queue", []byte(body))
	require.ErrorContains(t, err, "redirects to "+secure.URL)
}

func TestMistypedSubcommandFails(t *testing.T) {
	resetTestConfig(t)
	for _, group := range []string{"jobs", "runs", "queue", "profiles", "settings"} {
		stdout, _, err := runCLI(group, "lsit")
		require.ErrorContains(t, err, `unknown command "lsit"`)
		require.Empty(t, stdout)

		stdout, _, err = runCLI(group)
		require.NoError(t, err)
		require.Contains(t, stdout, "Available Commands")
	}
}
