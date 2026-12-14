package host

import (
	"errors"
	"github.com/Hecatoncheir/pob2_engine/internal/buildinfo"
	"testing"
)

func TestUIRequiresMatchingAutomaticServer(t *testing.T) {
	opts := ConnectOptions{Kind: "ui", StartServer: true}
	if !errors.Is(checkServerVersion(opts, "2.0.7"), errOldServer) {
		t.Fatal("устаревший сервер принят")
	}
	if err := checkServerVersion(opts, buildinfo.Version); err != nil {
		t.Fatal(err)
	}
	opts.StartServer = false
	if err := checkServerVersion(opts, "2.0.7"); err != nil {
		t.Fatal(err)
	}
	opts.Kind = "cli"
	opts.StartServer = true
	if err := checkServerVersion(opts, "2.0.7"); err != nil {
		t.Fatal(err)
	}
}
