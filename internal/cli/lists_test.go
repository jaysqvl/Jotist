package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestModelsAndProfilesAsTables(t *testing.T) {
	resetTestConfig(t)
	const profiles = `[
		{"id":"a","name":"Field notes","is_default":true,"parameters":{"model":"whisper-1","diarize":false,"diarize_model":"pyannote"}},
		{"id":"b","name":"Meetings","is_default":false,"parameters":{"model":"large-v3","diarize":true,"diarize_model":"diarizen"}}]`
	var chosen, queued string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/transcription/models":
			_, _ = io.WriteString(w, `{"models":{
				"voxtral":{"id":"mistral/voxtral","name":"Voxtral Mini 3B","languages":["en","es"],"memory_mb":24576,"features":{"timestamps":true}},
				"mistral/voxtral":{"id":"mistral/voxtral","name":"Voxtral Mini 3B","languages":["en","es"],"memory_mb":24576,"features":{"timestamps":true}},
				"diarizen":{"id":"diarizen","name":"DiariZen","languages":["*"],"memory_mb":4096,"features":{"speaker_detection":true}},
				"cloud":{"id":"cloud","name":"Cloud","languages":["en"],"memory_mb":0,"features":{}}}}`)
		case "GET /api/v1/profiles/":
			_, _ = io.WriteString(w, profiles)
		case "GET /api/v1/user/default-profile":
			_, _ = io.WriteString(w, `{"id":"b","name":"Meetings"}`)
		case "POST /api/v1/user/default-profile":
			body, _ := io.ReadAll(r.Body)
			chosen = string(body)
			_, _ = io.WriteString(w, `{"message":"ok"}`)
		case "POST /api/v1/transcription/recording/queue":
			body, _ := io.ReadAll(r.Body)
			queued = string(body)
			_, _ = io.WriteString(w, `{"items":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	viper.Set("server_url", server.URL)
	viper.Set("token", "test-login")

	table, _, err := runCLI("models", "--format", "table")
	require.NoError(t, err)
	require.Equal(t, `NAME              FOR        LANGUAGES   MEMORY   ID
DiariZen          speakers   any         4 GB     diarizen
Cloud             speech     1           -        cloud
Voxtral Mini 3B   speech     2           24 GB    mistral/voxtral
`, table)

	table, _, err = runCLI("profiles", "list", "--format", "table")
	require.NoError(t, err)
	require.Equal(t, `NAME          MODEL       SPEAKERS   DEFAULT   ID
Field notes   whisper-1   -                    a
Meetings      large-v3    diarizen   yes       b
`, table)

	// Output that isn't a terminal stays the JSON that scripts already read.
	raw, _, err := runCLI("profiles", "list")
	require.NoError(t, err)
	require.JSONEq(t, profiles, raw)
	_, _, err = runCLI("models", "--format", "csv")
	require.ErrorContains(t, err, "--format")

	for _, name := range []string{"field notes", "a"} {
		chosen = ""
		_, _, err = runCLI("profiles", "default", name)
		require.NoError(t, err)
		require.JSONEq(t, `{"profile_id":"a"}`, chosen)
	}
	_, _, err = runCLI("profiles", "default", "missing")
	require.ErrorContains(t, err, "Field notes, Meetings")

	_, _, err = runCLI("queue", "add", "recording")
	require.NoError(t, err)
	require.JSONEq(t, `{"profile_id":"b"}`, queued)
	_, _, err = runCLI("queue", "add", "recording", "--profile", "field notes")
	require.NoError(t, err)
	require.JSONEq(t, `{"profile_id":"a"}`, queued)
	_, _, err = runCLI("queue", "add", "recording", "--profile", "a", "--body", "-")
	require.ErrorContains(t, err, "none of the others can be")
}
