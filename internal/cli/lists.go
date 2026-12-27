package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

// listCommand prints a table to people and the server's JSON to scripts.
func listCommand(use, short, path string, table func(ctx context.Context, cfg *Config) ([][]string, error)) *cobra.Command {
	var format string
	cmd := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if format == "" && isTerminal(cmd.OutOrStdout()) {
			format = "table"
		}
		switch format {
		case "", "json":
			return printControlResponse(cmd, http.MethodGet, path, nil)
		case "table":
		default:
			return fmt.Errorf("--format must be table or json")
		}
		rows, err := table(cmd.Context(), GetConfig())
		if err != nil {
			return err
		}
		out := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 3, ' ', 0)
		for _, row := range rows {
			fmt.Fprintln(out, strings.Join(row, "\t"))
		}
		return out.Flush()
	}
	cmd.Flags().StringVar(&format, "format", "", "table or json (default is table in a terminal, json in a script)")
	return cmd
}

const modelsPath = "/api/v1/transcription/models"

func modelsTable(ctx context.Context, cfg *Config) ([][]string, error) {
	type model struct {
		ID, Name  string
		Languages []string
		MemoryMB  int             `json:"memory_mb"`
		Features  map[string]bool `json:"features"`
	}
	var response struct{ Models map[string]model }
	if err := readControl(ctx, cfg, modelsPath, &response); err != nil {
		return nil, err
	}
	models := make(map[string]model) // The server lists some models under two keys.
	for _, m := range response.Models {
		models[m.ID] = m
	}
	var rows [][]string
	for _, m := range models {
		use, languages, memory := "speech", strconv.Itoa(len(m.Languages)), "-"
		if m.Features["speaker_detection"] {
			use = "speakers"
		}
		if slices.Contains(m.Languages, "*") {
			languages = "any"
		}
		if m.MemoryMB > 0 {
			memory = fmt.Sprintf("%d GB", (m.MemoryMB+1023)/1024)
		}
		rows = append(rows, []string{m.Name, use, languages, memory, m.ID})
	}
	slices.SortFunc(rows, func(a, b []string) int { return strings.Compare(a[1]+a[0], b[1]+b[0]) })
	return slices.Insert(rows, 0, []string{"NAME", "FOR", "LANGUAGES", "MEMORY", "ID"}), nil
}

const (
	profilesPath       = "/api/v1/profiles/"
	defaultProfilePath = "/api/v1/user/default-profile"
)

func profilesTable(ctx context.Context, cfg *Config) ([][]string, error) {
	var profiles []struct {
		savedProfile
		Parameters struct {
			Model        string
			Diarize      bool
			DiarizeModel string `json:"diarize_model"`
		}
	}
	if err := readControl(ctx, cfg, profilesPath, &profiles); err != nil {
		return nil, err
	}
	rows := [][]string{{"NAME", "MODEL", "SPEAKERS", "DEFAULT", "ID"}}
	if len(profiles) == 0 {
		return rows, nil
	}
	// A profile's own is_default gives way to the account's choice.
	chosen, err := findProfile(ctx, cfg, "")
	if err != nil {
		return nil, err
	}
	for _, p := range profiles {
		speakers, isDefault := "-", ""
		if p.Parameters.Diarize {
			speakers = p.Parameters.DiarizeModel
		}
		if p.ID == chosen.ID {
			isDefault = "yes"
		}
		rows = append(rows, []string{p.Name, p.Parameters.Model, speakers, isDefault, p.ID})
	}
	return rows, nil
}

func queueAddCommand() *cobra.Command {
	cmd := endpointCommand("add JOB", "Queue another run of a recording with a saved profile, or with the parameters in --body", http.MethodPost, "/transcription/{}/queue", 1, true)
	var profile string
	sendBody := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("body") {
			return sendBody(cmd, args)
		}
		endpoint, err := resourcePath("/transcription/{}/queue", args[0])
		if err != nil {
			return err
		}
		return sendProfile(cmd, endpoint, profile)
	}
	cmd.Flags().StringVar(&profile, "profile", "", "saved profile name or ID (default is your default profile)")
	cmd.MarkFlagsMutuallyExclusive("profile", "body")
	return cmd
}

func defaultProfileCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "default PROFILE",
		Short: "Choose the profile, by name or ID, that is used when none is given",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sendProfile(cmd, defaultProfilePath, args[0])
		},
	}
}

func sendProfile(cmd *cobra.Command, path, wanted string) error {
	profile, err := findProfile(cmd.Context(), GetConfig(), wanted)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]string{"profile_id": profile.ID})
	if err != nil {
		return err
	}
	return printControlResponse(cmd, http.MethodPost, path, body)
}
