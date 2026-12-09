package e2e

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"testing"

	httpapi "loadmanagement/internal/api/http"
	"loadmanagement/internal/bootstrap"
)

var baseURL string

func TestMain(m *testing.M) {
	// the station of configs/station.json: 400 kW grid, 2 x 300 kW chargers, c1..c4
	if err := os.Setenv("STATION_CONFIG_FILE", "../../configs/station.json"); err != nil {
		log.Fatal(err)
	}
	app, err := bootstrap.New(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("listen failed: %v", err)
	}
	server := &http.Server{Handler: httpapi.NewRouter(app.Applications)}
	baseURL = "http://" + ln.Addr().String()
	go func() { _ = server.Serve(ln) }()

	code := m.Run()

	_ = server.Close()
	os.Exit(code)
}
