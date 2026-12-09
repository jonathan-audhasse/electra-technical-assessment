package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	testCases := []struct {
		name        string
		port        string
		stationFile string
		expConfig   *Config
		expMsg      string // empty: no error
	}{
		{
			name:      "defaults when nothing is set",
			expConfig: &Config{ApiPort: 8000, StationConfigFile: "configs/station.json"},
		},
		{
			name:        "values from the environment",
			port:        "9000",
			stationFile: "other.json",
			expConfig:   &Config{ApiPort: 9000, StationConfigFile: "other.json"},
		},
		{name: "port is not a number", port: "abc", expMsg: `config.Load: invalid API_PORT "abc"`},
		{name: "port 0", port: "0", expMsg: `config.Load: invalid API_PORT "0"`},
		{name: "negative port", port: "-1", expMsg: `config.Load: invalid API_PORT "-1"`},
		{name: "port above 65535", port: "65536", expMsg: `config.Load: invalid API_PORT "65536"`},
		{name: "highest port", port: "65535", expConfig: &Config{ApiPort: 65535, StationConfigFile: "configs/station.json"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("API_PORT", tc.port)
			t.Setenv("STATION_CONFIG_FILE", tc.stationFile)

			cfg, err := Load()
			if tc.expMsg != "" {
				require.EqualError(t, err, tc.expMsg)
				assert.Nil(t, cfg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expConfig, cfg)
		})
	}
}
