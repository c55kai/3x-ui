// Command build-location-geosite rebuilds the bundled location domain library.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/mhsanaei/3x-ui/v3/xray/mediageo"
	"github.com/xtls/xray-core/app/router"
	"google.golang.org/protobuf/proto"
)

const ipDetectionTag = "CATEGORY-IP-GEO-DETECT"

func main() {
	if err := build(); err != nil {
		log.Fatal(err)
	}
}

func build() error {
	data, err := os.ReadFile("geosite_ping.dat")
	if err != nil {
		return err
	}
	var source router.GeoSiteList
	if err := proto.Unmarshal(data, &source); err != nil {
		return fmt.Errorf("decode geosite_ping.dat: %w", err)
	}
	for _, entry := range source.Entry {
		if entry.CountryCode != ipDetectionTag || len(entry.Domain) == 0 {
			continue
		}
		domains := append(entry.Domain,
			&router.Domain{Type: router.Domain_Full, Value: "gs-loc.apple.com"},
			&router.Domain{Type: router.Domain_Full, Value: "gs-loc-cn.apple.com"},
			&router.Domain{Type: router.Domain_Full, Value: "inference.location.live.net"},
		)
		encoded, err := mediageo.Encode(mediageo.Location, domains)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join("web", "service", mediageo.Location), encoded, 0644)
	}
	return fmt.Errorf("geosite_ping.dat has no domains for %s", ipDetectionTag)
}
