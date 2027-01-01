package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// transcriptExtensions lists the formats the web app also downloads.
var transcriptExtensions = map[string]string{"text": ".txt", "srt": ".srt", "json": ".json"}

type transcriptSegment struct {
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Text    string  `json:"text"`
	Speaker string  `json:"speaker"`
}

type transcriptDocument struct {
	Text         string              `json:"text"`
	Segments     []transcriptSegment `json:"segments"`
	Presentation struct {
		Version       int                 `json:"version"`
		Segments      []transcriptSegment `json:"segments"`
		SpeakerLabels map[string]string   `json:"speaker_labels"`
	} `json:"presentation"`
}

func jobsTranscriptCommand() *cobra.Command {
	var format, output string
	cmd := &cobra.Command{
		Use:   "transcript JOB",
		Short: "Print a recording's transcript with its speaker names",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkTranscriptFormat(format); err != nil {
				return err
			}
			transcript, err := fetchTranscript(cmd.Context(), GetConfig(), args[0], format)
			if err != nil {
				return err
			}
			return writeTranscript(cmd, output, transcript)
		},
	}
	addTranscriptFormat(cmd, &format)
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to this file, replacing it, instead of stdout")
	return cmd
}

func addTranscriptFormat(cmd *cobra.Command, format *string) {
	cmd.Flags().StringVar(format, "format", "text", "transcript format: text, srt or json")
}

func checkTranscriptFormat(format string) error {
	if transcriptExtensions[format] == "" {
		return fmt.Errorf("--format must be text, srt or json")
	}
	return nil
}

func fetchTranscript(ctx context.Context, cfg *Config, id, format string) (string, error) {
	path, err := resourcePath("/transcription/{}", id)
	if err != nil {
		return "", err
	}
	var response struct {
		Available  bool               `json:"available"`
		Message    string             `json:"message"`
		Transcript transcriptDocument `json:"transcript"`
	}
	if err := readControl(ctx, cfg, path+"/transcript?read_only=true", &response); err != nil {
		return "", err
	}
	if !response.Available {
		return "", errors.New(cmp.Or(response.Message, "no transcript is available"))
	}
	var speakers []struct {
		OriginalSpeaker string `json:"original_speaker"`
		CustomName      string `json:"custom_name"`
	}
	if err := readControl(ctx, cfg, path+"/speakers", &speakers); err != nil {
		return "", err
	}
	names := make(map[string]string, len(speakers))
	for _, speaker := range speakers {
		names[speaker.OriginalSpeaker] = speaker.CustomName
	}
	return formatTranscript(response.Transcript, names, format)
}

func writeTranscript(cmd *cobra.Command, path, transcript string) error {
	transcript = strings.TrimRight(transcript, "\n") + "\n"
	if path == "" {
		_, err := fmt.Fprint(cmd.OutOrStdout(), transcript)
		return err
	}
	return os.WriteFile(path, []byte(transcript), 0o644)
}

// formatTranscript matches the web app's downloads, which are in
// web/frontend/src/features/transcription/hooks/transcriptDownloadFormatters.ts.
func formatTranscript(document transcriptDocument, names map[string]string, format string) (string, error) {
	rows := document.Segments
	if document.Presentation.Version == 1 {
		rows = document.Presentation.Segments
	}
	segments := make([]transcriptSegment, 0, len(rows))
	texts := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Text = strings.TrimSpace(row.Text); row.Text == "" {
			continue
		}
		if name := names[row.Speaker]; name != "" {
			row.Speaker = name
		} else if label := document.Presentation.SpeakerLabels[row.Speaker]; label != "" {
			row.Speaker = label
		}
		segments = append(segments, row)
		texts = append(texts, row.Text)
	}
	text := strings.TrimSpace(document.Text)
	if text == "" {
		text = strings.Join(texts, " ")
	}

	switch format {
	case "json":
		return transcriptJSON(text, segments)
	case "srt":
		if len(segments) == 0 && text != "" {
			return "1\n00:00:00,000 --> 99:59:59,999\n" + text + "\n\n", nil
		}
		var cues strings.Builder
		for i, segment := range segments {
			fmt.Fprintf(&cues, "%d\n%s --> %s\n%s\n\n", i+1, srtTime(segment.Start), srtTime(segment.End), spokenLine(segment))
		}
		return cues.String(), nil
	default:
		if len(segments) == 0 {
			return text, nil
		}
		lines := make([]string, len(segments))
		for i, segment := range segments {
			lines[i] = "[" + clockTime(segment.Start) + "] " + spokenLine(segment)
		}
		return strings.Join(lines, "\n\n"), nil
	}
}

func transcriptJSON(text string, segments []transcriptSegment) (string, error) {
	type row struct {
		Text      string  `json:"text"`
		Start     float64 `json:"start"`
		End       float64 `json:"end"`
		Timestamp string  `json:"timestamp"`
		Speaker   string  `json:"speaker,omitempty"`
	}
	document := struct {
		Text     string `json:"text"`
		Format   string `json:"format"`
		Segments []row  `json:"segments,omitempty"`
	}{Text: text, Format: "simple"}
	for _, segment := range segments {
		document.Format = "segmented"
		document.Segments = append(document.Segments, row{segment.Text, segment.Start, segment.End, clockTime(segment.Start), segment.Speaker})
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(document)
	return encoded.String(), err
}

func spokenLine(segment transcriptSegment) string {
	if segment.Speaker == "" {
		return segment.Text
	}
	return segment.Speaker + ": " + segment.Text
}

func clockTime(seconds float64) string {
	whole := int(seconds)
	return fmt.Sprintf("%d:%02d", whole/60, whole%60)
}

func srtTime(seconds float64) string {
	total := int(math.Round(seconds * 1000))
	return fmt.Sprintf("%02d:%02d:%02d,%03d", total/3600000, total%3600000/60000, total%60000/1000, total%1000)
}
