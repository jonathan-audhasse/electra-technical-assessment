package main

import (
	"context"
	"log"

	httpapi "loadmanagement/internal/api/http"
	"loadmanagement/internal/bootstrap"
)

// @title			Load Management API
// @version		1.0
// @description	The "brain" of an Electra charging station: it splits the grid capacity between the charging
// @description	sessions (max-min fairness) and re-computes every allocation on each event.
// @description	Chargers report events on their connectors (connect, demand change, disconnect, fault);
// @description	Electra OPS reads the live state of the station. All powers are in kW.
// @BasePath		/
//
// @tag.name			Charger events
// @tag.description	Called by the chargers when something happens on a connector.
// @tag.name			OPS
// @tag.description	Live state of the station, for Electra OPS and the chargers.
// @tag.name			Health
// @tag.description	Infrastructure probes.
func main() {
	app, err := bootstrap.New(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	if err := httpapi.NewApi(app).Serve(); err != nil {
		log.Fatal(err)
	}
}
