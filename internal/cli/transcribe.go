package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type transcribeOptions struct {
	profile, format, output string
	noWait                  bool
	timeout                 time.Duration
}

func transcribeCommand() *cobra.Command {
	var options transcribeOptions
	cmd := &cobra.Command{
		Use:   "transcribe FILE...",
		Short: "Upload recordings, transcribe them on the server and print the transcripts",
		Long: `Upload recordings, transcribe them on the server with a saved profile and print
the transcripts. Only transcripts go to stdout; progress and errors go to stderr.

If the command is interrupted or times out, run it again: it continues the same
uploads and goes back to waiting for the same recordings, without repeating the
finished ones.`,
		Example: `  jotist transcribe meeting.m4a
  jotist transcribe meeting.m4a --profile Meetings --format srt -o meeting.srt
  jotist transcribe *.m4a -o transcripts/
  jotist transcribe meeting.m4a --timeout 8m`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS == "windows" {
				args = expandWildcards(args)
			}
			return runTranscribe(cmd, args, options)
		},
	}
	cmd.Flags().StringVar(&options.profile, "profile", "", "saved profile name or ID (default is your default profile)")
	addTranscriptFormat(cmd, &options.format)
	cmd.Flags().StringVarP(&options.output, "output", "o", "", "write to this file, or to this folder if it ends in / or there are several recordings, replacing existing files")
	cmd.Flags().BoolVar(&options.noWait, "no-wait", false, "print recording IDs once uploaded instead of waiting for transcripts")
	addWaitTimeout(cmd, &options.timeout)
	for _, flag := range []string{"format", "output", "timeout"} {
		cmd.MarkFlagsMutuallyExclusive("no-wait", flag)
	}
	return cmd
}

// expandWildcards finds the files for patterns such as *.m4a, which Windows
// terminals pass on as typed.
func expandWildcards(args []string) []string {
	var files []string
	for _, arg := range args {
		matches, _ := filepath.Glob(arg)
		if _, err := os.Stat(arg); err == nil || len(matches) == 0 {
			matches = []string{arg}
		}
		files = append(files, matches...)
	}
	return files
}

func runTranscribe(cmd *cobra.Command, files []string, options transcribeOptions) error {
	// Report mistakes before spending time on an upload.
	if err := checkTranscriptFormat(options.format); err != nil {
		return err
	}
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file", file)
		}
	}
	var outputs []string
	if !options.noWait {
		var err error
		if outputs, err = transcriptPaths(files, options.output, options.format); err != nil {
			return err
		}
	}
	ctx, cfg := cmd.Context(), GetConfig()
	profile, err := findProfile(ctx, cfg, options.profile)
	if err != nil {
		return err
	}
	progress := func(format string, args ...any) { fmt.Fprintf(cmd.ErrOrStderr(), format+"\n", args...) }
	progress("Using profile %s", profile.Name)

	// Upload everything first so the server can queue it while this waits.
	var failures []error
	recordings := make([]*uploadedRecording, len(files))
	for i, file := range files {
		progress("%s: uploading", file)
		recording, err := uploadRecording(file, profile.ID)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", file, err))
			continue
		}
		progress("%s: recording %s", file, recording.ID)
		if recording.saveErr != nil {
			progress("%s: repeating this command will upload it again, because its progress could not be saved: %v", file, recording.saveErr)
		}
		if options.noWait {
			fmt.Fprintln(cmd.OutOrStdout(), recording.ID)
		}
		recordings[i] = recording
	}

	deadline := waitDeadline(options.timeout)
	for i, recording := range recordings {
		if recording == nil || options.noWait {
			continue
		}
		err := waitForRecording(ctx, cfg, recording.ID, time.Now(), deadline, func(status string) { progress("%s: %s", files[i], status) })
		if err == nil {
			limited, cancel := limitCheck(ctx, deadline)
			var transcript string
			if transcript, err = fetchTranscript(limited, cfg, recording.ID, options.format); err == nil {
				err = writeTranscript(cmd, outputs[i], transcript)
			} else if !deadline.IsZero() && limited.Err() != nil && ctx.Err() == nil {
				err = fmt.Errorf("%w (last check: %v)", errStillRunning, err)
			}
			cancel()
		}
		if recording.saveErr != nil && errors.Is(err, errStillRunning) {
			err = fmt.Errorf("still running on the server; continue with 'jotist jobs wait %s' and 'jotist jobs transcript %s'", recording.ID, recording.ID)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s (recording %s): %w", files[i], recording.ID, err))
		}
		// Repeating the command tries these again as new recordings.
		if errors.Is(err, errTranscriptionFailed) || serverStatus(err) == http.StatusNotFound {
			recording.forget()
		}
	}
	if len(failures) > 0 {
		// Repeating the command returns to the other recordings, finished or not.
		return errors.Join(failures...)
	}
	for _, recording := range recordings {
		recording.forget()
	}
	return nil
}

// transcriptPaths picks a file for each transcript. An empty path means stdout.
func transcriptPaths(files []string, output, format string) ([]string, error) {
	if output == "" {
		if len(files) > 1 {
			return nil, fmt.Errorf("several recordings need --output FOLDER or --no-wait")
		}
		return []string{""}, nil
	}
	info, err := os.Stat(output)
	isFolder := err == nil && info.IsDir()
	if len(files) == 1 && !isFolder && !os.IsPathSeparator(output[len(output)-1]) {
		if _, err := os.Stat(filepath.Dir(output)); err != nil {
			return nil, err
		}
		return []string{output}, keepRecordings(files, output)
	}
	if err := os.MkdirAll(output, 0o755); err != nil {
		return nil, err
	}
	paths := make([]string, len(files))
	sources := map[string]string{}
	for i, file := range files {
		name := filepath.Base(file)
		paths[i] = filepath.Join(output, strings.TrimSuffix(name, filepath.Ext(name))+transcriptExtensions[format])
		key := strings.ToLower(paths[i]) // Many disks ignore case.
		if other, taken := sources[key]; taken {
			return nil, fmt.Errorf("%s and %s would both be written to %s", other, file, paths[i])
		}
		sources[key] = file
	}
	return paths, keepRecordings(files, paths...)
}

// keepRecordings fails if a transcript would replace one of the recordings.
func keepRecordings(files []string, outputs ...string) error {
	for _, output := range outputs {
		existing, err := os.Stat(output)
		if err != nil {
			continue
		}
		for _, file := range files {
			if recording, err := os.Stat(file); err == nil && os.SameFile(existing, recording) {
				return fmt.Errorf("the transcript would replace the recording %s", file)
			}
		}
	}
	return nil
}

type savedProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// findProfile looks a profile up by ID or name. No name means the user's default.
func findProfile(ctx context.Context, cfg *Config, wanted string) (savedProfile, error) {
	if wanted == "" {
		var profile savedProfile
		err := readControl(ctx, cfg, defaultProfilePath, &profile)
		if serverStatus(err) == http.StatusNotFound {
			err = fmt.Errorf("the server has no saved profiles; create one in the web app first")
		}
		return profile, err
	}
	var profiles []savedProfile
	if err := readControl(ctx, cfg, profilesPath, &profiles); err != nil {
		return savedProfile{}, err
	}
	var matches []savedProfile
	names := make([]string, len(profiles))
	for i, profile := range profiles {
		if profile.ID == wanted {
			return profile, nil
		}
		if strings.EqualFold(profile.Name, wanted) {
			matches = append(matches, profile)
		}
		names[i] = profile.Name
	}
	switch len(matches) {
	case 0:
		return savedProfile{}, fmt.Errorf("no profile is named %q; saved profiles: %s", wanted, strings.Join(names, ", "))
	case 1:
		return matches[0], nil
	default:
		return savedProfile{}, fmt.Errorf("%d profiles are named %q; use an ID from 'jotist profiles list'", len(matches), wanted)
	}
}
