package cli

import (
	"errors"
	"log"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "jotist",
	Short: "Jotist CLI",
	Long:  `Transcribe and upload recordings, watch folders, and manage Jotist models, profiles, queued runs and recovery.`,
	// Usage helps with a mistyped command, not with a failure while running one.
	PersistentPreRun: func(cmd *cobra.Command, args []string) { cmd.SilenceUsage = true },
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if isTerminal(os.Stdout) {
		rootCmd.SetOut(terminalOutput{os.Stdout})
	}
	if isTerminal(os.Stderr) {
		rootCmd.SetErr(terminalOutput{os.Stderr})
		log.SetOutput(terminalOutput{os.Stderr})
	}
	// Cobra prints the error to stderr, so stdout holds only results.
	if err := rootCmd.Execute(); err != nil {
		os.Exit(exitCode(err))
	}
}

// exitStillRunning is the timeout(1) convention: the command stopped waiting, but
// nothing failed.
const exitStillRunning = 124

func exitCode(err error) int {
	if several, ok := err.(interface{ Unwrap() []error }); ok {
		for _, each := range several.Unwrap() {
			if code := exitCode(each); code != exitStillRunning {
				return code
			}
		}
		return exitStillRunning
	}
	if errors.Is(err, errStillRunning) {
		return exitStillRunning
	}
	return 1
}

var cfgFile string

func init() {
	cobra.OnInitialize(InitConfig)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.jotist.yaml)")
}
