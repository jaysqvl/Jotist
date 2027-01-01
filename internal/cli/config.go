package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/viper"
)

// Config holds the CLI configuration
type Config struct {
	ServerURL   string `mapstructure:"server_url"`
	Token       string `mapstructure:"token"`
	WatchFolder string `mapstructure:"watch_folder"`
	DeviceName  string `mapstructure:"device_name"`
}

const maxDeviceLabel = 64 // The server cuts longer names.

// deviceLabel names this computer in the server's CLI tab.
func (c *Config) deviceLabel() string {
	name := c.DeviceName
	if name == "" {
		name = computerName()
	}
	// It travels in a header, which cannot contain line breaks or control characters.
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, name)), " ")
	if runes := []rune(name); len(runes) > maxDeviceLabel {
		name = strings.TrimSpace(string(runes[:maxDeviceLabel]))
	}
	return name
}

// computerName prefers the name in a Mac's settings, because its hostname can
// change with the network.
var computerName = sync.OnceValue(func() string {
	if runtime.GOOS == "darwin" {
		if name, err := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output(); err == nil {
			return string(name)
		}
	}
	name, _ := os.Hostname()
	return strings.TrimSuffix(name, ".local")
})

// InitConfig initializes the configuration
func InitConfig() {
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		// Find home directory.
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			// Don't exit, just don't load config from home
		} else {
			viper.SetConfigFile(defaultConfigPath(home))
		}
	}

	viper.SetEnvPrefix("JOTIST")
	for _, key := range []string{"server_url", "token", "watch_folder", "device_name"} {
		_ = viper.BindEnv(key)
	}
	viper.AutomaticEnv()

	// Try to read config, ignore error if not found
	_ = viper.ReadInConfig()
}

// defaultConfigPath finds Jotist configuration or selects YAML for a new install.
func defaultConfigPath(home string) string {
	for _, extension := range viper.SupportedExts {
		path := filepath.Join(home, ".jotist."+extension)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return path
		}
	}
	return filepath.Join(home, ".jotist.yaml")
}

func cliConfigPath() (string, error) {
	if cfgFile != "" {
		return filepath.Abs(cfgFile)
	}
	if path := viper.ConfigFileUsed(); path != "" {
		return filepath.Abs(path)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return defaultConfigPath(home), nil
}

// SaveConfig saves to the selected file, using ~/.jotist.yaml for new installs.
func SaveConfig(serverURL, token, watchFolder string) (string, error) {
	if serverURL != "" {
		viper.Set("server_url", serverURL)
	}
	if token != "" {
		viper.Set("token", token)
	}
	if watchFolder != "" {
		viper.Set("watch_folder", watchFolder)
	}

	configPath, err := cliConfigPath()
	if err != nil {
		return "", err
	}

	// Tighten an existing file before writing so a crash cannot leave a fresh
	// bearer token in a previously world-readable config.
	file, err := os.OpenFile(configPath, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("secure CLI config: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("secure CLI config: %w", err)
	}
	if err := os.Chmod(configPath, 0600); err != nil {
		return "", fmt.Errorf("secure CLI config permissions: %w", err)
	}
	if err := viper.WriteConfigAs(configPath); err != nil {
		return "", err
	}
	if err := os.Chmod(configPath, 0600); err != nil {
		return "", fmt.Errorf("secure CLI config permissions: %w", err)
	}
	return configPath, nil
}

// GetConfig returns the current configuration
func GetConfig() *Config {
	return &Config{
		ServerURL:   strings.TrimRight(viper.GetString("server_url"), "/"),
		Token:       viper.GetString("token"),
		WatchFolder: viper.GetString("watch_folder"),
		DeviceName:  viper.GetString("device_name"),
	}
}
