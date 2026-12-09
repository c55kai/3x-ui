package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/xray/mediageo"
	"github.com/xtls/xray-core/app/router"
	"github.com/xtls/xray-core/common"
	xraynet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/platform"
	"github.com/xtls/xray-core/common/session"
	routingsession "github.com/xtls/xray-core/features/routing/session"
	"github.com/xtls/xray-core/infra/conf"
)

func TestBundledLocationGeositeRouting(t *testing.T) {
	setupSettingTestDB(t)
	dir := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", dir)
	t.Setenv(platform.AssetLocation, dir)

	EnsureEmbeddedGeofiles()
	const rules = `{"rules":[{"type":"field","domain":["ext:geosite_location.dat:ip-location"],"outboundTag":"existing-outbound"}]}`
	var routingConfig conf.RouterConfig
	if err := json.Unmarshal([]byte(rules), &routingConfig); err != nil {
		t.Fatal(err)
	}
	config, err := routingConfig.Build()
	if err != nil {
		t.Fatal(err)
	}
	var xrayRouter router.Router
	if err := xrayRouter.Init(t.Context(), config, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = xrayRouter.Close() })

	for _, tc := range []struct {
		host  string
		match bool
	}{
		{"ipinfo.io", true},
		{"ip-api.com", true},
		{"gs-loc.apple.com", true},
		{"gs-loc-cn.apple.com", true},
		{"inference.location.live.net", true},
		{"extra.gs-loc.apple.com", false},
		{"www.apple.com", false},
		{"www.googleapis.com", false},
		{"example.com", false},
	} {
		t.Run(tc.host, func(t *testing.T) {
			route, err := xrayRouter.PickRoute(&routingsession.Context{
				Outbound: &session.Outbound{Target: xraynet.TCPDestination(xraynet.DomainAddress(tc.host), 443)},
			})
			if tc.match {
				if err != nil {
					t.Fatal(err)
				}
				if got := route.GetOutboundTag(); got != "existing-outbound" {
					t.Fatalf("unexpected outbound %q", got)
				}
			} else if !errors.Is(err, common.ErrNoClue) {
				t.Fatalf("expected no matching rule, got route %v and error %v", route, err)
			}
		})
	}
}

func TestBundledLocationGeositePreservesExistingFile(t *testing.T) {
	setupSettingTestDB(t)
	dir := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", dir)
	path := filepath.Join(dir, mediageo.Location)
	custom := []byte("existing location file")
	if err := os.WriteFile(path, custom, 0644); err != nil {
		t.Fatal(err)
	}

	EnsureEmbeddedGeofiles()
	if contents, err := os.ReadFile(path); err != nil || !bytes.Equal(contents, custom) {
		t.Fatalf("existing location GeoSite was modified: %v", err)
	}
}
