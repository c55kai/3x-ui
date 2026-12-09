package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray/mediageo"
	"github.com/op/go-logging"
	"github.com/xtls/xray-core/app/router"
	"github.com/xtls/xray-core/common"
	"github.com/xtls/xray-core/common/geodata"
	xraynet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/platform"
	"github.com/xtls/xray-core/common/session"
	routingsession "github.com/xtls/xray-core/features/routing/session"
	"github.com/xtls/xray-core/infra/conf"
	"google.golang.org/protobuf/proto"
)

func setupLocationGeositeTest(t *testing.T) string {
	t.Helper()
	setupSettingTestDB(t)
	t.Setenv("XUI_LOG_FOLDER", t.TempDir())
	logger.InitLogger(logging.ERROR)
	dir := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", dir)
	t.Setenv(platform.AssetLocation, dir)
	return dir
}

func TestBundledLocationGeositeRouting(t *testing.T) {
	setupLocationGeositeTest(t)
	EnsureBundledGeofiles()
	const rules = `{"rules":[{"type":"field","domain":["ext:geosite_location.dat:device-location"],"outboundTag":"existing-outbound"}]}`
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
		{"ipinfo.io", false},
		{"ip-api.com", false},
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

func TestUpgradeBundledLocationGeositeAndSavedRouting(t *testing.T) {
	dir := setupLocationGeositeTest(t)

	var legacy geodata.GeoSiteList
	if err := proto.Unmarshal(embeddedLocation, &legacy); err != nil {
		t.Fatal(err)
	}
	legacy.Entry[0].Code = mediageo.LegacyLocationTag
	legacy.Entry[0].Domain = append(legacy.Entry[0].Domain, &geodata.Domain{
		Type: geodata.Domain_Domain, Value: "ipinfo.io",
	})
	oldAsset, err := proto.Marshal(&legacy)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, mediageo.Location)
	if err := os.WriteFile(path, oldAsset, 0644); err != nil {
		t.Fatal(err)
	}
	const old = `{"routing":{"rules":[{"type":"field","domain":["ext:geosite_location.dat:ip-location","full:example.com"],"outboundTag":"blocked"},{"type":"field","domains":"full:example.com,ext-domain:geosite_location.dat:IP-LOCATION@!test","outboundTag":"proxy"}]},"dns":{"hosts":{"ext:geosite_location.dat:ip-location":"192.0.2.1"},"servers":[{"address":"1.1.1.1","domains":["ext:geosite_location.dat:ip-location"]}]},"note":"ext:geosite_location.dat:ip-location"}`
	settings := &SettingService{}
	if err := settings.saveSetting("xrayTemplateConfig", old); err != nil {
		t.Fatal(err)
	}

	EnsureBundledGeofiles()
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, embeddedLocation) {
		t.Fatalf("expected bundled location file to be replaced: %v", err)
	}
	raw, err := settings.GetXrayConfigTemplate()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"dns":{"hosts":{"ext:geosite_location.dat:device-location":"192.0.2.1"},"servers":[{"address":"1.1.1.1","domains":["ext:geosite_location.dat:device-location"]}]},"note":"ext:geosite_location.dat:ip-location","routing":{"rules":[{"domain":["ext:geosite_location.dat:device-location","full:example.com"],"outboundTag":"blocked","type":"field"},{"domains":"full:example.com,ext:geosite_location.dat:device-location@!test","outboundTag":"proxy","type":"field"}]}}`
	if raw != want {
		t.Fatalf("unexpected upgraded template: %s", raw)
	}

	if err := (&XraySettingService{}).SaveXraySetting(old); err != nil {
		t.Fatal(err)
	}
	saved, err := settings.getString("xrayTemplateConfig")
	if err != nil || strings.Count(saved, "ext:geosite_location.dat:device-location") != 4 {
		t.Fatalf("expected saving to store the updated routing and DNS references, got %q: %v", saved, err)
	}
}

func TestBundledLocationGeositePreservesExistingFile(t *testing.T) {
	dir := setupLocationGeositeTest(t)
	path := filepath.Join(dir, mediageo.Location)
	custom := []byte("existing location file")
	if err := os.WriteFile(path, custom, 0644); err != nil {
		t.Fatal(err)
	}

	EnsureBundledGeofiles()
	if contents, err := os.ReadFile(path); err != nil || !bytes.Equal(contents, custom) {
		t.Fatalf("existing location GeoSite was modified: %v", err)
	}
	const rule = `{"routing":{"rules":[{"domain":["ext:geosite_location.dat:ip-location"]}]}}`
	if got := normalizeLocationGeoSite(rule); got != rule {
		t.Fatalf("custom location rule was rewritten: %s", got)
	}
}
