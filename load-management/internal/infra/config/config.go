package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds every environment variable the application needs.
type Config struct {
	// ApiPort is the HTTP port (API_PORT, default 8000).
	ApiPort int
	// StationConfigFile is the station description loaded at startup
	// (STATION_CONFIG_FILE, default configs/station.json).
	StationConfigFile string
}

// Load reads environment variables into Config.
func Load() (*Config, error) {
	port, err := portFromEnv("API_PORT", 8000)
	if err != nil {
		return nil, err
	}
	cfg := &Config{ApiPort: port, StationConfigFile: "configs/station.json"}
	if v := os.Getenv("STATION_CONFIG_FILE"); v != "" {
		cfg.StationConfigFile = v
	}
	return cfg, nil
}

// portFromEnv reads a TCP port from an environment variable, or returns def when it is not set.
func portFromEnv(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	port, err := strconv.Atoi(v)
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("config.Load: invalid %s %q", name, v)
	}
	return port, nil
}
