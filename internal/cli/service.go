package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kardianos/service"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	installCmd = &cobra.Command{
		Use:   "install [folder]",
		Short: "Install the watcher as a background service",
		Args:  cobra.MaximumNArgs(1),
		Run:   runInstall,
	}

	startCmd = &cobra.Command{
		Use:   "start",
		Short: "Start the watcher service",
		Run:   runStart,
	}

	stopCmd = &cobra.Command{
		Use:   "stop",
		Short: "Stop the watcher service",
		Run:   runStop,
	}

	uninstallCmd = &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall the watcher service",
		Run:   runUninstall,
	}

	logsCmd = &cobra.Command{
		Use:   "logs",
		Short: "Tail the service logs",
		Args:  cobra.NoArgs,
		RunE:  runLogs,
	}
)

func init() {
	rootCmd.AddCommand(installCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(uninstallCmd)
	rootCmd.AddCommand(logsCmd)
}

type program struct{}

func (p *program) Start(s service.Service) error {
	// Start should not block. Do the actual work async.
	go p.run()
	return nil
}

func (p *program) run() {
	// Setup logging to file
	if err := setupServiceLogging(); err != nil {
		// Fallback to standard log if file logging fails
		log.Printf("Failed to setup file logging: %v", err)
	}

	log.Println("Service starting...")

	// This is the actual work the service does
	config := GetConfig()
	log.Printf("Loaded config: ServerURL=%s, WatchFolder=%s, TokenSet=%v", config.ServerURL, config.WatchFolder, config.Token != "")

	if config.WatchFolder == "" {
		log.Println("No watch folder configured. Please run 'jotist install [folder]' first.")
		return
	}

	// Re-use the watch logic
	// We'll call a new function watchFolder(folder string)
	watchFolder(config.WatchFolder)
}

func (p *program) Stop(s service.Service) error {
	log.Println("Service stopping...")
	// Stop should not block. Return with a few seconds.
	return nil
}

func getServiceConfig(configPath string) *service.Config {
	// Get absolute path to executable
	ex, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}

	args := []string{"service-run"}
	if configPath != "" {
		args = append(args, "--config", configPath)
	}

	return &service.Config{
		Name:        "jotist-watcher",
		DisplayName: "Jotist Watcher Service",
		Description: "Watches a folder and uploads audio files to Jotist.",
		Executable:  ex,
		Arguments:   args,
	}
}

// Special hidden command that the service manager runs
var serviceRunCmd = &cobra.Command{
	Use:    "service-run",
	Hidden: true,
	Run: func(cmd *cobra.Command, args []string) {
		// Setup logging immediately to capture startup errors
		if err := setupServiceLogging(); err != nil {
			log.Printf("Failed to setup file logging: %v", err)
		}
		log.Println("Starting service-run command...")

		// Note: InitConfig has already run by now (via cobra.OnInitialize)
		// If --config was passed, viper is already using it.

		prg := &program{}
		// We don't need to pass configPath here because we are already running inside the service
		// and the arguments have already been parsed by cobra to set cfgFile.
		s, err := service.New(prg, getServiceConfig(""))
		if err != nil {
			log.Fatalf("Failed to create service: %v", err)
		}

		// Setup system logger
		logger, err := s.Logger(nil)
		if err != nil {
			log.Printf("Failed to get system logger: %v", err)
		} else {
			_ = logger.Info("Jotist service starting...")
		}

		if err = s.Run(); err != nil {
			if logger != nil {
				_ = logger.Error(err)
			}
			log.Fatalf("Service failed to run: %v", err)
		}
	},
}

func init() {
	rootCmd.AddCommand(serviceRunCmd)
}

func runInstall(cmd *cobra.Command, args []string) {
	// If folder provided, save it
	var configPath string
	if len(args) > 0 {
		folder := args[0]
		absPath, err := filepath.Abs(folder)
		if err != nil {
			log.Fatalf("Failed to get absolute path: %v", err)
		}

		// Get current config values
		token := viper.GetString("token")
		serverURL := viper.GetString("server_url")

		// If running as root (sudo), try to inherit config from the original user
		if os.Geteuid() == 0 {
			sudoUser := os.Getenv("SUDO_USER")
			if sudoUser != "" {
				if u, err := user.Lookup(sudoUser); err == nil {
					userConfigPath := defaultConfigPath(u.HomeDir)
					if _, err := os.Stat(userConfigPath); err == nil {
						// Read user config using a separate viper instance
						v := viper.New()
						v.SetConfigFile(userConfigPath)
						if err := v.ReadInConfig(); err == nil {
							if userToken := v.GetString("token"); userToken != "" {
								token = userToken
								fmt.Printf("Inherited token from user %s\n", sudoUser)
							}
							if userURL := v.GetString("server_url"); userURL != "" {
								serverURL = userURL
								fmt.Printf("Inherited server URL from user %s\n", sudoUser)
							}
							if device := v.GetString("device_name"); device != "" {
								viper.Set("device_name", device)
							}
						}
					}
				}
			}
		}

		var errSave error
		configPath, errSave = SaveConfig(serverURL, token, absPath)
		if errSave != nil {
			log.Fatalf("Failed to save config: %v", errSave)
		}
		fmt.Printf("Configured to watch: %s\n", absPath)
	} else {
		// Check if already configured
		config := GetConfig()
		if config.WatchFolder == "" {
			log.Fatalf("No watch folder specified. Usage: jotist install [folder]")
		}
		var err error
		configPath, err = cliConfigPath()
		if err != nil {
			log.Fatalf("Failed to locate config: %v", err)
		}
	}

	if config := GetConfig(); config.ServerURL == "" || config.Token == "" {
		fmt.Printf("Warning: %s has no login, so the watcher cannot upload yet. Sign in with 'jotist login', or add --config with the settings file of the account that is signed in.\n", configPath)
	}

	serviceConfig := getServiceConfig(configPath)
	installed := serviceConfig.Executable
	if runtime.GOOS == "windows" {
		serviceConfig.Executable = windowsServiceProgram()
	}
	s, err := service.New(&program{}, serviceConfig)
	if err != nil {
		log.Fatal(err)
	}

	if err = s.Install(); err != nil {
		log.Fatalf("Failed to install service: %v", err)
	}
	if !strings.EqualFold(installed, serviceConfig.Executable) {
		if err = copyProgram(installed, serviceConfig.Executable); err != nil {
			_ = s.Uninstall()
			log.Fatalf("Failed to copy the program for the service: %v", err)
		}
	}
	fmt.Println("Service installed successfully.")
}

// windowsServiceProgram is the service's own copy of this program. The service has
// full system rights, and the folder the CLI is installed in on Windows can be
// changed by any program the user runs. Only administrators can change this one. The
// service still takes its server and folder from the user's settings file.
func windowsServiceProgram() string {
	return filepath.Join(os.Getenv("ProgramFiles"), "Jotist", "jotist.exe")
}

func copyProgram(source, target string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0755)
}

// removeWindowsServiceFiles deletes what the service had in its own folder.
func removeWindowsServiceFiles() error {
	for _, path := range []string{windowsServiceProgram(), getLogFilePath()} {
		err := os.Remove(path)
		// The program can still be closing just after the service has stopped.
		for tries := 0; tries < 20 && err != nil && !os.IsNotExist(err); tries++ {
			time.Sleep(250 * time.Millisecond)
			err = os.Remove(path)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	_ = os.Remove(filepath.Dir(windowsServiceProgram())) // Only succeeds if it is empty.
	return nil
}

func runStart(cmd *cobra.Command, args []string) {
	s, err := service.New(&program{}, getServiceConfig(""))
	if err != nil {
		log.Fatal(err)
	}
	if err = s.Start(); err != nil {
		log.Fatalf("Failed to start service: %v", err)
	}
	fmt.Println("Service started.")
}

func runStop(cmd *cobra.Command, args []string) {
	s, err := service.New(&program{}, getServiceConfig(""))
	if err != nil {
		log.Fatal(err)
	}
	if err = s.Stop(); err != nil {
		log.Fatalf("Failed to stop service: %v", err)
	}
	fmt.Println("Service stopped.")
}

func runUninstall(cmd *cobra.Command, args []string) {
	s, err := service.New(&program{}, getServiceConfig(""))
	if err != nil {
		log.Fatal(err)
	}
	// Windows and Linux would otherwise leave a running watcher behind.
	_ = s.Stop()
	if err = s.Uninstall(); err != nil {
		log.Fatalf("Failed to uninstall service: %v", err)
	}
	if runtime.GOOS == "windows" {
		if err = removeWindowsServiceFiles(); err != nil {
			fmt.Printf("Warning: a file of the service was left behind: %v\n", err)
		}
	}
	fmt.Println("Service uninstalled.")
}

// getLogFilePath must give the service and the user who runs 'jotist logs' the same
// file. Only administrators can change its folder. In a shared one, such as /tmp,
// anyone could put a link in its place and have the service write somewhere else.
func getLogFilePath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(filepath.Dir(windowsServiceProgram()), "jotist-service.log")
	}
	return "/var/log/jotist-service.log"
}

func setupServiceLogging() error {
	f, err := os.OpenFile(getLogFilePath(), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("error opening file: %v", err)
	}
	log.SetOutput(f)
	return nil
}

func runLogs(cmd *cobra.Command, args []string) error {
	logFile := getLogFilePath()
	f, err := os.Open(logFile)
	if os.IsNotExist(err) {
		return fmt.Errorf("no logs yet; the watcher service writes them to %s", logFile)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(cmd.ErrOrStderr(), "Tailing logs from %s...\n", logFile)
	return followLog(cmd.Context(), f, cmd.OutOrStdout())
}

const (
	recentLogBytes  = 4 << 10
	logPollInterval = 500 * time.Millisecond
)

// followLog prints the last lines of a log, then whatever is added to it.
func followLog(ctx context.Context, file io.ReadSeeker, out io.Writer) error {
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	position := max(0, size-recentLogBytes)
	if position > 0 {
		if _, err := file.Seek(position, io.SeekStart); err != nil {
			return err
		}
		// Skip the line that this starts in the middle of.
		partial, err := bufio.NewReader(file).ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		position += int64(len(partial))
	}
	for {
		if size, err = file.Seek(0, io.SeekEnd); err != nil {
			return err
		}
		if size < position {
			position = 0 // Someone emptied the log.
		}
		if _, err := file.Seek(position, io.SeekStart); err != nil {
			return err
		}
		written, err := io.Copy(out, file)
		if err != nil {
			return err
		}
		position += written
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(logPollInterval):
		}
	}
}
