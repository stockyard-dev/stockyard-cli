package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	ConfigDirName  = ".stockyard"
	ConfigFileName = "config.json"
)

type ToolConfig struct {
	Port      int  `json:"port"`
	AutoStart bool `json:"auto_start"`
}

type Config struct {
	LicenseKey string                `json:"license_key"`
	DataDir    string                `json:"data_dir"`
	LogDir     string                `json:"log_dir"`
	BinDir     string                `json:"bin_dir"`
	PortStart  int                   `json:"port_start"`
	Tools      map[string]ToolConfig `json:"tools"`
}

func DefaultConfig() *Config {
	base := ConfigDir()
	return &Config{
		DataDir:   filepath.Join(base, "data"),
		LogDir:    filepath.Join(base, "logs"),
		BinDir:    filepath.Join(base, "bin"),
		PortStart: 9000,
		Tools:     make(map[string]ToolConfig),
	}
}

func ConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ConfigDirName)
}

func ConfigPath() string {
	return filepath.Join(ConfigDir(), ConfigFileName)
}

func EnsureDirs() error {
	dirs := []string{
		ConfigDir(),
		filepath.Join(ConfigDir(), "tools"),
		filepath.Join(ConfigDir(), "bin"),
		filepath.Join(ConfigDir(), "logs"),
		filepath.Join(ConfigDir(), "data"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", d, err)
		}
	}
	return nil
}

func LoadConfig() (*Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Tools == nil {
		cfg.Tools = make(map[string]ToolConfig)
	}
	return cfg, nil
}

func SaveConfig(cfg *Config) error {
	if err := EnsureDirs(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0644)
}
