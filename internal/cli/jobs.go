package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	errStillRunning        = errors.New("still running on the server; repeat this command to keep waiting")
	errTranscriptionFailed = errors.New("transcription failed")
	errQueueStopped        = errors.New("the server is not starting transcriptions; restart the server, then repeat this command")
)

var (
	waitPollStart = 2 * time.Second
	waitPollMax   = 10 * time.Second
	// maxWaitOutage is how long a wait survives a lost connection.
	maxWaitOutage = 5 * time.Minute
	// minWaitCheck lets a check finish at the deadline, so that a recording which is
	// done by then is not reported as running.
	minWaitCheck = 5 * time.Second
)

func jobsListCommand() *cobra.Command {
	var limit, page int
	var search string
	var cliOnly bool
	cmd := &cobra.Command{Use: "list", Short: "List recordings, newest first", Args: cobra.NoArgs}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if limit < 1 || page < 1 {
			return fmt.Errorf("--limit and --page must be at least 1")
		}
		query := url.Values{"limit": {strconv.Itoa(limit)}, "page": {strconv.Itoa(page)}}
		if search != "" {
			query.Set("q", search)
		}
		if cliOnly {
			query.Set("source", "cli")
			query.Set("sort_by", "cli_activity")
		}
		data, err := controlRequest(cmd.Context(), GetConfig(), http.MethodGet, "/api/v1/transcription/list?"+query.Encode(), nil)
		if err != nil {
			return err
		}
		var list struct {
			Jobs       []map[string]json.RawMessage `json:"jobs"`
			Pagination json.RawMessage              `json:"pagination"`
		}
		if err := json.Unmarshal(data, &list); err != nil {
			return fmt.Errorf("read recordings: %w", err)
		}
		for _, job := range list.Jobs {
			if cliOnly && job["cli_activity"] == nil {
				return fmt.Errorf("this server is too old to tell CLI recordings apart; update the server or leave out --cli")
			}
			omitTranscripts(job)
			delete(job, "parameters")
		}
		return printJSON(cmd, list)
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "recordings per page")
	cmd.Flags().IntVar(&page, "page", 1, "page number")
	cmd.Flags().StringVar(&search, "search", "", "only titles and filenames containing this text")
	cmd.Flags().BoolVar(&cliOnly, "cli", false, "only recordings added or transcribed through the CLI, latest request first")
	return cmd
}

func jobsStatusCommand() *cobra.Command {
	return &cobra.Command{Use: "status JOB", Short: "Show recording status", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		path, err := resourcePath("/transcription/{}/status", args[0])
		if err != nil {
			return err
		}
		data, err := controlRequest(cmd.Context(), GetConfig(), http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		var job map[string]json.RawMessage
		if err := json.Unmarshal(data, &job); err != nil {
			return fmt.Errorf("read recording status: %w", err)
		}
		omitTranscripts(job)
		return printJSON(cmd, job)
	}}
}

// omitTranscripts drops text that can run to megabytes. 'jobs transcript' reads it.
func omitTranscripts(job map[string]json.RawMessage) {
	for _, field := range []string{"transcript", "individual_transcripts", "summary"} {
		delete(job, field)
	}
}

func printJSON(cmd *cobra.Command, value any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func jobsWaitCommand() *cobra.Command {
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "wait JOB",
		Short: "Wait until a recording has no running or queued transcription",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return waitForRecording(cmd.Context(), GetConfig(), args[0], time.Time{}, waitDeadline(timeout), func(status string) {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", args[0], status)
			})
		},
	}
	addWaitTimeout(cmd, &timeout)
	return cmd
}

func addWaitTimeout(cmd *cobra.Command, timeout *time.Duration) {
	cmd.Flags().DurationVar(timeout, "timeout", 0, "stop waiting after this long, such as 8m, with exit status 124; the server keeps working (default is no limit)")
}

func waitDeadline(timeout time.Duration) time.Time {
	if timeout <= 0 {
		return time.Time{}
	}
	return time.Now().Add(timeout)
}

// limitCheck keeps a silent server from holding a command much longer than its deadline.
func limitCheck(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	limit := time.Minute
	if !deadline.IsZero() {
		limit = max(min(limit, time.Until(deadline)), minWaitCheck)
	}
	return context.WithTimeout(ctx, limit)
}

// waitForRecording returns once nothing is running or queued for a recording,
// with an error unless its latest run completed. It rides out an outage of a server
// that answered before, at lastContact or while waiting.
func waitForRecording(ctx context.Context, cfg *Config, id string, lastContact, deadline time.Time, report func(status string)) error {
	check := func() (status, reason string, err error) {
		limited, cancel := limitCheck(ctx, deadline)
		defer cancel()
		status, reason, err = recordingStatus(limited, cfg, id)
		// A crash leaves the recording that was running marked as processing.
		unfinished := status == "pending" || status == "queued" || status == "processing"
		if unfinished && queueStopped(limited, cfg) {
			err = errQueueStopped
		}
		return status, reason, err
	}
	var reported string
	for delay := waitPollStart; ; delay = min(delay*3/2, waitPollMax) {
		status, reason, err := check()
		if err != nil {
			code := serverStatus(err)
			refused := code >= 400 && code < 500 && code != http.StatusTooManyRequests
			if refused || errors.Is(err, errQueueStopped) || time.Since(lastContact) > maxWaitOutage {
				return err
			}
		} else {
			lastContact = time.Now()
			if status != reported {
				report(status)
				reported = status
			}
			switch status {
			case "completed":
				return nil
			case "failed":
				// The server's reason often opens with the same words.
				return fmt.Errorf("%w: %s", errTranscriptionFailed, strings.TrimPrefix(reason, errTranscriptionFailed.Error()+": "))
			case "uploaded":
				return fmt.Errorf("nothing is running; start a transcription with 'jotist queue add %s'", id)
			}
		}
		if !deadline.IsZero() {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				if err != nil {
					return fmt.Errorf("%w (last check: %v)", errStillRunning, err)
				}
				return errStillRunning
			}
			delay = min(delay, remaining)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

// recordingStatus reports a recording as queued while another run is due, because
// its own status briefly describes the run that just ended.
func recordingStatus(ctx context.Context, cfg *Config, id string) (status, reason string, err error) {
	path, err := resourcePath("/transcription/{}", id)
	if err != nil {
		return "", "", err
	}
	var job struct {
		Status       string `json:"status"`
		ErrorMessage string `json:"error_message"`
	}
	if err := readControl(ctx, cfg, path+"/status", &job); err != nil {
		return "", "", err
	}
	if job.Status == "pending" || job.Status == "processing" {
		return job.Status, "", nil
	}
	var queue struct {
		ActiveItem *struct{}  `json:"active_item"`
		Items      []struct{} `json:"items"`
	}
	if err := readControl(ctx, cfg, path+"/queue", &queue); err != nil {
		return "", "", err
	}
	if queue.ActiveItem != nil || len(queue.Items) > 0 {
		return "queued", "", nil
	}
	return job.Status, job.ErrorMessage, nil
}

// queueStopped reports whether the server gave up on its queue when it started. Then
// a recording stays queued until someone restarts the server.
func queueStopped(ctx context.Context, cfg *Config) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.ServerURL+"/ready", nil)
	if err != nil {
		return false
	}
	resp, err := uploadHTTPClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var readiness struct{ Checks struct{ Queue string } }
	err = json.NewDecoder(io.LimitReader(resp.Body, maxCLIResponseBytes)).Decode(&readiness)
	return err == nil && readiness.Checks.Queue == "unavailable"
}

func readControl(ctx context.Context, cfg *Config, path string, response any) error {
	data, err := controlRequest(ctx, cfg, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, response); err != nil {
		return fmt.Errorf("read server response: %w", err)
	}
	return nil
}
