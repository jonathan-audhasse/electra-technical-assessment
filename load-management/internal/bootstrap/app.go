package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"loadmanagement/internal/application"
	"loadmanagement/internal/domain/models"
	"loadmanagement/internal/infra/config"
)

// App holds the bootstrapped application.
type App struct {
	Config       *config.Config
	Applications *application.Applications
}

// New loads the configuration, wires everything and loads the station file.
func New(ctx context.Context) (*App, error) {
	log.Println("loading configuration...")
	cfg, err := config.Load()
	if err != nil {
		log.Printf("failed to load configuration: error=%s", err)
		return nil, err
	}
	log.Printf("configuration loaded: api_port=%d station_config_file=%s", cfg.ApiPort, cfg.StationConfigFile)

	log.Println("loading infrastructure: in-memory repository and unit of work")
	applications := NewApplications(NewInfrastructure())

	log.Printf("loading station from %s...", cfg.StationConfigFile)
	st, err := readStation(cfg.StationConfigFile)
	if err != nil {
		log.Printf("failed to load station: error=%s", err)
		return nil, err
	}
	if _, err := applications.StationService.Configure(ctx, st); err != nil {
		return nil, fmt.Errorf("configure station from %s: %w", cfg.StationConfigFile, err)
	}
	log.Println("application ready")

	return &App{Config: cfg, Applications: applications}, nil
}

func readStation(path string) (models.Station, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return models.Station{}, fmt.Errorf("read station config: %w", err)
	}
	var st models.Station
	if err := json.Unmarshal(raw, &st); err != nil {
		return models.Station{}, fmt.Errorf("parse station config %s: %w", path, err)
	}
	return st, nil
}
