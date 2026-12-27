package cli

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// The first cases are those of the web app's transcriptDownloadFormatters.test.ts.
func TestFormatTranscriptMatchesWebDownloads(t *testing.T) {
	for _, tc := range []struct {
		name, document, format, want string
	}{
		{"text without segments", `{"text":"No timestamps.","segments":[]}`, "text", "No timestamps."},
		{"srt without segments", `{"text":"No timestamps.","segments":[]}`, "srt", "1\n00:00:00,000 --> 99:59:59,999\nNo timestamps.\n\n"},
		{"json without segments", `{"text":"No timestamps."}`, "json", `{"text":"No timestamps.","format":"simple"}`},
		{"renamed speaker", `{"text":"Hello there.","segments":[{"start":1.25,"end":3.5,"text":" Hello there. ","speaker":"SPEAKER_00"}]}`, "text", "[0:01] Alice: Hello there."},
		{"no speaker", `{"text":"","segments":[{"start":0,"end":1,"text":"First."},{"start":1,"end":2,"text":" "},{"start":3725.5,"end":3726,"text":"Second.","speaker":null}]}`, "text", "[0:00] First.\n\n[62:05] Second."},
		{"text from segments", `{"segments":[{"start":0,"end":1,"text":"First."},{"start":3725.5,"end":3726.0004,"text":"Second."}]}`, "json",
			`{"text":"First. Second.","format":"segmented","segments":[{"text":"First.","start":0,"end":1,"timestamp":"0:00"},{"text":"Second.","start":3725.5,"end":3726.0004,"timestamp":"62:05"}]}`},
		{"speaker turns", `{"text":"Hi you","segments":[{"start":0,"end":1,"text":"Hi","speaker":"SPEAKER_01"},{"start":1,"end":2,"text":"you","speaker":"SPEAKER_01"}],
			"presentation":{"version":1,"segments":[{"start":0,"end":3725.5,"text":"Hi you","speaker":"SPEAKER_01"}],"speaker_labels":{"SPEAKER_01":"Speaker 2"}}}`, "srt",
			"1\n00:00:00,000 --> 01:02:05,500\nSpeaker 2: Hi you\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var document transcriptDocument
			require.NoError(t, json.Unmarshal([]byte(tc.document), &document))
			got, err := formatTranscript(document, map[string]string{"SPEAKER_00": "Alice"}, tc.format)
			require.NoError(t, err)
			if tc.format == "json" {
				require.JSONEq(t, tc.want, got)
				return
			}
			require.Equal(t, tc.want, got)
		})
	}
}
