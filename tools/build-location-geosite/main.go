// Command build-location-geosite rebuilds the bundled location domain library.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/mhsanaei/3x-ui/v3/xray/mediageo"
	"github.com/xtls/xray-core/app/router"
)

func main() {
	if err := build(); err != nil {
		log.Fatal(err)
	}
}

func build() error {
	domains := []*router.Domain{
		{Type: router.Domain_Full, Value: "gs-loc.apple.com"},
		{Type: router.Domain_Full, Value: "gs-loc-cn.apple.com"},
		{Type: router.Domain_Full, Value: "inference.location.live.net"},
	}
	encoded, err := mediageo.Encode(mediageo.Location, domains)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join("web", "service", mediageo.Location), encoded, 0644)
}
