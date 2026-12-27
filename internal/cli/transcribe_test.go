package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

// fakeServer implements the parts of the API that transcribing uses. Each
// recording steps through statuses, one per status request, and keeps the last.
type fakeServer struct {
	t         *testing.T
	statuses  []string
	queued    int         // finished-looking polls that still have a queued run
	outages   int         // status requests that fail before the server recovers
	silent    atomic.Bool // status requests get no answer
	withheld  atomic.Bool // transcript requests get no answer
	stopped   bool        // the queue has stopped, so no status changes
	reject    string
	oldServer bool

	uploads   []string // titles, in upload order
	kinds     []string
	profiles  []string
	audio     map[string]string
	cancelled int
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/ready" {
		if f.stopped {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"status":"not_ready","checks":{"database":"ready","queue":"unavailable"}}`)
		}
		return
	}
	require.Equal(f.t, "Bearer test-login", r.Header.Get("Authorization"))
	require.Equal(f.t, "offsite-agent", r.Header.Get("X-Jotist-CLI-Device"))
	reply := func(value any) { require.NoError(f.t, json.NewEncoder(w).Encode(value)) }
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/transcription/"), "/")
	session := func(id, status string) map[string]any {
		body := map[string]any{"id": id, "status": status, "token": "upload-token", "chunk_size": 4, "expires_at": time.Now().Add(time.Hour), "files": []any{}}
		if index := int(id[len(id)-1] - '0'); !f.oldServer && f.profiles[index] != "" {
			body["profile_id"] = f.profiles[index]
		}
		return body
	}
	switch {
	case r.URL.Path == "/api/v1/user/default-profile":
		reply(map[string]string{"id": "profile-default", "name": "Default"})
	case r.URL.Path == "/api/v1/profiles/":
		reply([]map[string]string{{"id": "profile-default", "name": "Default"}, {"id": "profile-meetings", "name": "Meetings"}})
	case parts[0] == "uploads" && len(parts) == 1:
		var request struct {
			Kind, Title string
			ProfileID   string `json:"profile_id"`
		}
		require.NoError(f.t, json.NewDecoder(r.Body).Decode(&request))
		if request.Title == f.reject {
			http.Error(w, `{"error":"Upload exceeds the configured size limit"}`, http.StatusBadRequest)
			return
		}
		f.uploads, f.kinds, f.profiles = append(f.uploads, request.Title), append(f.kinds, request.Kind), append(f.profiles, request.ProfileID)
		reply(session(fmt.Sprintf("session-%d", len(f.uploads)-1), "active"))
	case parts[0] == "uploads" && r.Method == http.MethodDelete:
		f.cancelled++
	case parts[0] == "uploads" && r.Method == http.MethodPut:
		chunk, err := io.ReadAll(r.Body)
		require.NoError(f.t, err)
		f.audio[parts[1]] += string(chunk)
	case parts[0] == "uploads" && r.Method == http.MethodPost:
		reply(map[string]string{"id": strings.Replace(parts[1], "session", "recording", 1)})
	case parts[0] == "uploads":
		completed := session(parts[1], "completed")
		completed["result_id"] = strings.Replace(parts[1], "session", "recording", 1)
		reply(completed)
	case parts[1] == "status":
		if f.silent.Load() {
			<-r.Context().Done()
			return
		}
		if f.outages > 0 {
			f.outages--
			http.Error(w, "restarting", http.StatusBadGateway)
			return
		}
		status := f.statuses[0]
		if len(f.statuses) > 1 {
			f.statuses = f.statuses[1:]
		}
		reply(map[string]string{"status": status, "error_message": "transcription failed: out of memory"})
	case parts[1] == "queue":
		items := []any{}
		if f.queued > 0 {
			f.queued--
			items = append(items, map[string]string{"id": "next-run"})
		}
		reply(map[string]any{"active_item": nil, "items": items})
	case parts[1] == "transcript" && f.withheld.Load():
		<-r.Context().Done()
	case parts[1] == "transcript":
		require.Equal(f.t, "true", r.URL.Query().Get("read_only"))
		reply(map[string]any{"available": true, "transcript": map[string]any{
			"text": "Hello there.", "segments": []any{map[string]any{"start": 1.25, "end": 3.5, "text": " Hello there. ", "speaker": "SPEAKER_00"}},
		}})
	case parts[1] == "speakers":
		reply([]map[string]string{{"original_speaker": "SPEAKER_00", "custom_name": "Alice"}})
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
	}
}

// startFakeServer signs the CLI in to a fake server and creates audio files.
func startFakeServer(t *testing.T, f *fakeServer, names ...string) []string {
	t.Helper()
	home := resetTestConfig(t)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	start, limit := waitPollStart, waitPollMax
	waitPollStart, waitPollMax = time.Millisecond, time.Millisecond
	t.Cleanup(func() { waitPollStart, waitPollMax = start, limit })
	f.t, f.audio = t, map[string]string{}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	viper.Set("server_url", server.URL+"/")
	viper.Set("token", "test-login")
	viper.Set("device_name", "offsite-agent")
	files := make([]string, len(names))
	for i, name := range names {
		files[i] = filepath.Join(home, name)
		require.NoError(t, os.WriteFile(files[i], []byte("audio of "+name), 0600))
	}
	return files
}

func runCLI(args ...string) (stdout, stderr string, err error) {
	root := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(controlCommands()...)
	var out, progress bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&progress)
	root.SetArgs(args)
	err = root.Execute()
	return out.String(), progress.String(), err
}

func TestTranscribePrintsOnlyTheTranscript(t *testing.T) {
	f := &fakeServer{statuses: []string{"pending", "processing", "completed"}, outages: 2}
	files := startFakeServer(t, f, "meeting.m4a")

	stdout, stderr, err := runCLI("transcribe", files[0])
	require.NoError(t, err)
	require.Equal(t, "[0:01] Alice: Hello there.\n", stdout)
	require.Contains(t, stderr, "recording-0", "the recording can be found again from the progress output")
	require.Equal(t, []string{"submit"}, f.kinds)
	require.Equal(t, []string{"profile-default"}, f.profiles)
	require.Equal(t, "audio of meeting.m4a", f.audio["session-0"])

	// The transcript was delivered, so the same command is a new transcription.
	_, _, err = runCLI("transcribe", files[0], "--profile", "meetings")
	require.NoError(t, err)
	_, _, err = runCLI("transcribe", files[0])
	require.NoError(t, err)
	require.Equal(t, []string{"profile-default", "profile-meetings", "profile-default"}, f.profiles)
}

func TestTranscribeContinuesAfterTimeout(t *testing.T) {
	f := &fakeServer{statuses: []string{"processing"}}
	files := startFakeServer(t, f, "meeting.m4a")

	stdout, _, err := runCLI("transcribe", files[0], "--timeout", "5ms")
	require.ErrorIs(t, err, errStillRunning)
	require.Equal(t, exitStillRunning, exitCode(err))
	require.Empty(t, stdout)

	f.statuses = []string{"processing", "completed"}
	stdout, _, err = runCLI("transcribe", files[0], "--timeout", "1m")
	require.NoError(t, err)
	require.Equal(t, "[0:01] Alice: Hello there.\n", stdout)
	require.Len(t, f.uploads, 1, "repeating the command must not upload or transcribe twice")
}

func TestTranscribeTimesOutWhenTheServerIsUnreachable(t *testing.T) {
	previous := minWaitCheck
	t.Cleanup(func() { minWaitCheck = previous })
	for name, silent := range map[string]bool{"errors": false, "silence": true} {
		t.Run(name, func(t *testing.T) {
			f := &fakeServer{outages: 1 << 30}
			f.silent.Store(silent)
			if silent {
				minWaitCheck = 20 * time.Millisecond
			}
			files := startFakeServer(t, f, "meeting.m4a")
			start := time.Now()
			_, _, err := runCLI("transcribe", files[0], "--timeout", "20ms")
			require.Equal(t, exitStillRunning, exitCode(err), err)
			require.Less(t, time.Since(start), 20*time.Second)
			err = waitForRecording(t.Context(), GetConfig(), "recording-0", time.Now(), waitDeadline(time.Millisecond), func(string) {})
			require.Equal(t, exitStillRunning, exitCode(err), "jobs wait returns the error as it is")

			f.silent.Store(false)
			f.statuses, f.outages = []string{"completed"}, 0
			_, _, err = runCLI("transcribe", files[0])
			require.NoError(t, err)
			require.Len(t, f.uploads, 1)
		})
	}
}

func TestTranscribeTimesOutWhenTheTranscriptDoesNotArrive(t *testing.T) {
	previous := minWaitCheck
	minWaitCheck = 20 * time.Millisecond
	t.Cleanup(func() { minWaitCheck = previous })
	f := &fakeServer{statuses: []string{"completed"}}
	f.withheld.Store(true)
	files := startFakeServer(t, f, "meeting.m4a")
	start := time.Now()
	stdout, _, err := runCLI("transcribe", files[0], "--timeout", "20ms")
	require.Equal(t, exitStillRunning, exitCode(err), err)
	require.Less(t, time.Since(start), 20*time.Second)
	require.Empty(t, stdout)

	f.withheld.Store(false)
	stdout, _, err = runCLI("transcribe", files[0])
	require.NoError(t, err)
	require.Equal(t, "[0:01] Alice: Hello there.\n", stdout)
	require.Len(t, f.uploads, 1)
}

func TestTranscribeExplainsWhatToDoWhenItCannotBeRepeated(t *testing.T) {
	f := &fakeServer{statuses: []string{"processing"}}
	files := startFakeServer(t, f, "meeting.m4a")
	path, err := uploadSessionPath("any")
	require.NoError(t, err)
	folder := filepath.Dir(path)
	require.NoError(t, os.Remove(folder))
	require.NoError(t, os.WriteFile(folder, nil, 0600))

	_, stderr, err := runCLI("transcribe", files[0], "--timeout", "5ms")
	require.ErrorContains(t, err, "jotist jobs wait recording-0")
	require.Equal(t, 1, exitCode(err), "a script that repeats the command would transcribe it again and again")
	require.Contains(t, stderr, "will upload it again")
}

func TestTranscribeSeveralRecordings(t *testing.T) {
	f := &fakeServer{statuses: []string{"completed"}, reject: "huge.wav"}
	files := startFakeServer(t, f, "one.m4a", "huge.wav", "two.mp3")
	folder := filepath.Join(filepath.Dir(files[0]), "transcripts")

	_, _, err := runCLI(append([]string{"transcribe"}, files...)...)
	require.ErrorContains(t, err, "--output")
	require.Empty(t, f.uploads, "nothing is uploaded when the transcripts have nowhere to go")

	stdout, _, err := runCLI(append([]string{"transcribe", "--format", "srt", "-o", folder}, files...)...)
	require.ErrorContains(t, err, "huge.wav")
	require.Equal(t, 1, exitCode(err))
	require.Empty(t, stdout)
	for _, name := range []string{"one.srt", "two.srt"} {
		transcript, err := os.ReadFile(filepath.Join(folder, name))
		require.NoError(t, err)
		require.Equal(t, "1\n00:00:01,250 --> 00:00:03,500\nAlice: Hello there.\n", string(transcript))
	}

	// Only the recording that failed is sent when the command is repeated.
	f.reject = ""
	_, _, err = runCLI(append([]string{"transcribe", "-o", folder}, files...)...)
	require.NoError(t, err)
	require.Equal(t, []string{"one.m4a", "two.mp3", "huge.wav"}, f.uploads)
	require.FileExists(t, filepath.Join(folder, "huge.txt"))

	stdout, _, err = runCLI("transcribe", "--no-wait", files[0], files[2])
	require.NoError(t, err)
	require.Equal(t, "recording-3\nrecording-4\n", stdout)
}

func TestTranscribeSeveralContinuesWithoutRepeatingFinishedRecordings(t *testing.T) {
	for name, tc := range map[string]struct {
		statuses []string
		exit     int
		uploads  []string
	}{
		"timeout": {[]string{"completed", "processing"}, exitStillRunning, []string{"one.m4a", "two.m4a"}},
		"failure": {[]string{"completed", "failed"}, 1, []string{"one.m4a", "two.m4a", "two.m4a"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeServer{statuses: tc.statuses}
			files := startFakeServer(t, f, "one.m4a", "two.m4a")
			command := append([]string{"transcribe", "--timeout", "20ms", "-o", filepath.Join(filepath.Dir(files[0]), "transcripts")}, files...)
			_, _, err := runCLI(command...)
			require.Equal(t, tc.exit, exitCode(err))

			f.statuses = []string{"completed"}
			_, _, err = runCLI(command...)
			require.NoError(t, err)
			require.Equal(t, tc.uploads, f.uploads)

			// Everything was delivered, so the same command is a new transcription.
			_, _, err = runCLI(command...)
			require.NoError(t, err)
			require.Len(t, f.uploads, len(tc.uploads)+2)
		})
	}
}

func TestExpandWildcards(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a.m4a", "b.m4a", "notes.txt", "take [1].m4a"} {
		require.NoError(t, os.WriteFile(name, nil, 0o600))
	}
	require.Equal(t, []string{"a.m4a", "b.m4a", "take [1].m4a"}, expandWildcards([]string{"*.m4a"}))
	// An exact name wins over a pattern, and one that matches nothing is reported as typed.
	require.Equal(t, []string{"take [1].m4a", "missing.m4a", "*.wav"}, expandWildcards([]string{"take [1].m4a", "missing.m4a", "*.wav"}))
}

func TestNoWaitPrintsTheSameRecordingsWhenRepeated(t *testing.T) {
	f := &fakeServer{reject: "two.m4a"}
	files := startFakeServer(t, f, "one.m4a", "two.m4a")
	stdout, _, err := runCLI("transcribe", "--no-wait", files[0], files[1])
	require.Error(t, err)
	require.Equal(t, "recording-0\n", stdout)
	f.reject = ""
	stdout, _, err = runCLI("transcribe", "--no-wait", files[0], files[1])
	require.NoError(t, err)
	require.Equal(t, "recording-0\nrecording-1\n", stdout)
}

func TestTranscribeRefusesBeforeUploading(t *testing.T) {
	f := &fakeServer{}
	files := startFakeServer(t, f, "meeting.m4a", "Meeting.wav", "notes.txt")
	folder := filepath.Dir(files[0])
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"missing file":        {[]string{files[0], filepath.Join(folder, "missing.m4a"), "--no-wait"}, "missing.m4a"},
		"folder":              {[]string{folder}, "is not a file"},
		"unknown format":      {[]string{files[0], "--format", "vtt"}, "--format"},
		"unknown profile":     {[]string{files[0], "--profile", "Lectures"}, "Default, Meetings"},
		"same output name":    {[]string{files[0], files[1], "-o", folder}, "would both be written"},
		"no output folder":    {[]string{files[0], "-o", filepath.Join(folder, "missing", "meeting.txt")}, "missing"},
		"recording as output": {[]string{files[0], "-o", files[0]}, "would replace the recording"},
		"recording in folder": {[]string{files[0], files[2], "-o", folder}, "would replace the recording " + files[2]},
		"output of no wait":   {[]string{files[0], "--no-wait", "-o", folder}, "no-wait"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := runCLI(append([]string{"transcribe"}, tc.args...)...)
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, f.uploads)
		})
	}

	f.oldServer = true
	_, _, err := runCLI("transcribe", files[0])
	require.ErrorContains(t, err, "too old")
	require.Equal(t, 1, f.cancelled, "the unusable upload must not hold server capacity")
	require.Empty(t, f.audio)
}

func TestPlainUploadIsSeparateFromTranscription(t *testing.T) {
	f := &fakeServer{statuses: []string{"completed"}}
	files := startFakeServer(t, f, "meeting.m4a")
	require.NoError(t, UploadFile(files[0]))
	require.Equal(t, []string{"audio"}, f.kinds)
	require.Equal(t, []string{""}, f.profiles)

	// A watcher that stopped before forgetting its upload has not transcribed it.
	_, err := uploadRecording(files[0], "")
	require.NoError(t, err)
	_, _, err = runCLI("transcribe", files[0])
	require.NoError(t, err)
	require.Equal(t, []string{"audio", "audio", "submit"}, f.kinds)
}

func TestJobsWait(t *testing.T) {
	for name, tc := range map[string]struct {
		server *fakeServer
		want   string
	}{
		"no server at first":   {&fakeServer{outages: 1}, "restarting"},
		"completed":            {&fakeServer{statuses: []string{"pending", "completed"}}, ""},
		"follows queued runs":  {&fakeServer{statuses: []string{"failed", "processing", "completed"}, queued: 1}, ""},
		"failed":               {&fakeServer{statuses: []string{"processing", "failed"}}, "transcription failed: out of memory"},
		"never started":        {&fakeServer{statuses: []string{"uploaded"}}, "queue add recording-0"},
		"queue has stopped":    {&fakeServer{statuses: []string{"pending"}, stopped: true}, "restart the server"},
		"server had crashed":   {&fakeServer{statuses: []string{"processing"}, stopped: true}, "restart the server"},
		"invalid recording ID": {&fakeServer{}, "invalid resource ID"},
	} {
		t.Run(name, func(t *testing.T) {
			startFakeServer(t, tc.server)
			id := "recording-0"
			if name == "invalid recording ID" {
				id = "../profiles"
			}
			stdout, _, err := runCLI("jobs", "wait", id)
			require.Empty(t, stdout)
			if tc.want == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "failed: transcription failed")
			require.Equal(t, 1, exitCode(err))
		})
	}
}

func TestJobsWaitStopsWhenSignedOut(t *testing.T) {
	resetTestConfig(t)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Error(w, `{"error":"Invalid token"}`, http.StatusUnauthorized)
	}))
	defer server.Close()
	viper.Set("server_url", server.URL)
	viper.Set("token", "expired")
	_, _, err := runCLI("jobs", "wait", "recording-0")
	require.ErrorContains(t, err, "jotist login")
	require.Equal(t, 1, requests)
}

func TestJobsOutputOmitsTranscripts(t *testing.T) {
	resetTestConfig(t)
	stamps := `,"cli_activity":[{"device":"laptop"}]`
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		job := `{"id":"a","title":"R&D <sync>","status":"completed","transcript":"long text","individual_transcripts":"long text","parameters":{"model":"tiny"}` + stamps + `}`
		if strings.HasSuffix(r.URL.Path, "/list") {
			job = `{"jobs":[` + job + `],"pagination":{"page":2,"total":11}}`
		}
		_, _ = io.WriteString(w, job)
	}))
	defer server.Close()
	viper.Set("server_url", server.URL)
	viper.Set("token", "test-login")

	stdout, _, err := runCLI("jobs", "list", "--cli", "--page", "2", "--search", "R&D")
	require.NoError(t, err)
	require.Equal(t, "limit=10&page=2&q=R%26D&sort_by=cli_activity&source=cli", query)
	require.JSONEq(t, `{"jobs":[{"id":"a","title":"R&D <sync>","status":"completed","cli_activity":[{"device":"laptop"}]}],"pagination":{"page":2,"total":11}}`, stdout)
	require.Contains(t, stdout, "R&D <sync>")

	stamps = "" // Older servers ignore the filter and list every recording.
	stdout, _, err = runCLI("jobs", "list", "--cli")
	require.ErrorContains(t, err, "too old")
	require.Empty(t, stdout)
	_, _, err = runCLI("jobs", "list")
	require.NoError(t, err)

	stdout, _, err = runCLI("jobs", "status", "a")
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"a","title":"R&D <sync>","status":"completed","parameters":{"model":"tiny"}}`, stdout)

	_, _, err = runCLI("jobs", "list", "--limit", "0")
	require.Error(t, err)
}
