// Command build-media-geosite rebuilds the two bundled Xray domain libraries.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/xray/mediageo"
	"github.com/xtls/xray-core/common/geodata"
	"google.golang.org/protobuf/proto"
)

var inputGeosites = []struct{ url, checksum string }{
	{"https://github.com/Loyalsoldier/v2ray-rules-dat/releases/download/202612082203/geosite.dat", "7f441a0edfc9cf126049973176781ca34ca545658dc7b937d6663bbb155e11e9"},
	{"https://github.com/Chocolate4U/Iran-v2ray-rules/releases/download/202612081552/geosite.dat", "f0d739d7c4f533aadb1348696523ab3ad04de802654a59ac4839bcf145db5b00"},
	{"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/download/202612082130/geosite.dat", "0a9704d02bf061ebc2ef71b572dfa3cf04b6edf03b53f4446df393e8b97c1d32"},
}

const metaGeosite = "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/8461da715c5570fd691cd5467cc3b19718ff2cae/geo/geosite/"

// These platform tags select media services from the mixed entertainment and
// media categories. Include regional and long-tail platforms alongside major ones.
var streamingPlatforms = strings.Fields(`
	7tv abema amc anime apple-music apple-podcasts apple-tvplus attwatchtv
	bahamut bandcamp boomerang catchplay dailymotion dazn deezer
	discoveryplus disney espn formula1 gimy hamivideo hbo hulu iyf kick kingkonglive
	kkbox kktv lastfm litv likee mubi mudvod mytvsuper netflix niconico now olevod
	openrec pbs plex plutotv pocketcasts primevideo
	radiko roku showtimeanytime sling soundcloud spotify streamable tidal tiktok
	tubi tver twitch unext vimeo viu wwe youtube zeetv
`)

var streamingDomains = strings.Fields(`
	777tv.net blubrry.com buzzsprout.com castro.fm crunchyroll.com fireside.fm joox.com
	linetv.tw megaphone.fm megogo.net moov.hk odysee.com oranum.com
	overcast.fm paramountplus.com peacocktv.com podcast.apple.com qobuz.com
	rakuten.tv sendvid.com weverse.io
	aod-pod-uk-live.akamaized.net as-dash-uk-live.akamaized.net
	as-hls-uk-live.akamaized.net ve-dash-uk-live.akamaized.net
	ve-uhd-push-uk-live.akamaized.net vod-dash-uk-live.akamaized.net
`)

var socialPlatforms = strings.Fields(`
	bluesky discord facebook instagram line linkedin mastodon misskey mixi
	ok pinterest reddit signal skype snapchat telegram threads tumblr twitter
	viber vk whatsapp
`)

func main() {
	if err := build(); err != nil {
		log.Fatal(err)
	}
}

func build() error {
	client := &http.Client{Timeout: 30 * time.Second}
	byTag := make(map[string][]*geodata.Domain)
	for _, source := range inputGeosites {
		data, err := download(client, source.url)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != source.checksum {
			return fmt.Errorf("unexpected checksum for %s", source.url)
		}
		var list geodata.GeoSiteList
		if err := proto.Unmarshal(data, &list); err != nil {
			return fmt.Errorf("decode %s: %w", source.url, err)
		}
		for _, entry := range list.Entry {
			tag := strings.ToLower(entry.Code)
			byTag[tag] = append(byTag[tag], entry.Domain...)
		}
	}
	for _, platform := range []string{"youtube", "netflix", "tiktok", "telegram"} {
		data, err := download(client, metaGeosite+platform+".list")
		if err != nil {
			return err
		}
		domains, err := parseMetaDomains(data)
		if err != nil {
			return fmt.Errorf("%s: %w", platform, err)
		}
		byTag[platform] = append(byTag[platform], domains...)
	}

	streaming := collect(byTag, streamingPlatforms)
	// Keep the individually reviewed domains from the source entertainment
	// category, with its original match type and attributes.
	for _, domain := range byTag["category-entertainment"] {
		if slices.Contains(streamingDomains, domain.Value) {
			streaming = append(streaming, domain)
		}
	}
	for _, tag := range []string{"category-media", "rakuten"} {
		for _, domain := range byTag[tag] {
			if slices.Contains(streamingDomains, domain.Value) {
				streaming = append(streaming, domain)
			}
		}
	}
	social := append(collect(byTag, socialPlatforms), byTag["category-social-media-!cn"]...)
	// LINE TV is a streaming service even when listed with LINE.
	social = slices.DeleteFunc(social, func(domain *geodata.Domain) bool {
		return domain.Value == "linetv.tw"
	})
	for _, group := range []struct {
		name    string
		domains []*geodata.Domain
	}{
		{mediageo.Streaming, streaming},
		{mediageo.Social, social},
	} {
		domains := unique(group.domains)
		encoded, err := mediageo.Encode(group.name, domains)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("web", "service", group.name), encoded, 0644); err != nil {
			return err
		}
		fmt.Printf("%s: %d rules\n", group.name, len(domains))
	}
	return nil
}

func collect(byTag map[string][]*geodata.Domain, tags []string) []*geodata.Domain {
	var domains []*geodata.Domain
	for _, tag := range tags {
		if len(byTag[tag]) != 0 {
			fmt.Printf("%s ", tag)
			domains = append(domains, byTag[tag]...)
		}
	}
	fmt.Println()
	return domains
}

func unique(domains []*geodata.Domain) []*geodata.Domain {
	encoded := make(map[string]*geodata.Domain, len(domains))
	for _, domain := range domains {
		raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(domain)
		if err != nil {
			panic(err)
		}
		encoded[string(raw)] = domain
	}
	keys := make([]string, 0, len(encoded))
	for key := range encoded {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	result := make([]*geodata.Domain, 0, len(encoded))
	for _, key := range keys {
		result = append(result, encoded[key])
	}
	return result
}

func parseMetaDomains(data []byte) ([]*geodata.Domain, error) {
	var domains []*geodata.Domain
	for row := range bytes.Lines(data) {
		value := strings.TrimSpace(string(row))
		if value == "" || strings.HasPrefix(value, "#") {
			continue
		}
		kind := geodata.Domain_Full
		if suffix, ok := strings.CutPrefix(value, "+."); ok {
			value, kind = suffix, geodata.Domain_Domain
		}
		if value == "" || strings.ContainsAny(value, "*+ /:\\") {
			return nil, fmt.Errorf("unsupported domain pattern %q", row)
		}
		domains = append(domains, &geodata.Domain{Type: kind, Value: value})
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("empty domain list")
	}
	return domains, nil
}

func download(client *http.Client, url string) ([]byte, error) {
	var lastError error
	for range 3 {
		data, err := downloadOnce(client, url)
		if err == nil {
			return data, nil
		}
		lastError = err
	}
	return nil, lastError
}

func downloadOnce(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}
