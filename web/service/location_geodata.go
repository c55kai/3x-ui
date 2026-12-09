package service

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/config"
	"github.com/mhsanaei/3x-ui/v3/xray/mediageo"
)

// normalizeLocationGeoSite keeps saved domain rules usable after the managed
// location library changes tags. A custom file can still define the old tag.
func normalizeLocationGeoSite(raw string) string {
	if !strings.Contains(strings.ToUpper(raw), mediageo.LegacyLocationTag) && !strings.Contains(raw, `\u`) {
		return raw
	}
	installed, err := os.ReadFile(filepath.Join(config.GetBinFolderPath(), mediageo.Location))
	if err != nil || !bytes.Equal(installed, embeddedLocation) {
		return raw
	}

	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var template map[string]any
	if !json.Valid([]byte(raw)) || decoder.Decode(&template) != nil {
		return raw
	}
	routing, _ := template["routing"].(map[string]any)
	rules, _ := routing["rules"].([]any)
	changed := false
	for _, item := range rules {
		rule, _ := item.(map[string]any)
		for _, key := range []string{"domain", "domains"} {
			changed = rewriteLocationDomains(rule, key) || changed
		}
	}

	dns, _ := template["dns"].(map[string]any)
	servers, _ := dns["servers"].([]any)
	for _, item := range servers {
		server, _ := item.(map[string]any)
		changed = rewriteLocationDomains(server, "domains") || changed
	}
	hosts, _ := dns["hosts"].(map[string]any)
	for _, domain := range slices.Sorted(maps.Keys(hosts)) {
		updated := deviceLocationRule(domain)
		if updated != domain {
			if _, exists := hosts[updated]; !exists {
				hosts[updated] = hosts[domain]
			}
			delete(hosts, domain)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	updated, err := json.Marshal(template)
	if err != nil {
		return raw
	}
	return string(updated)
}

func rewriteLocationDomains(rule map[string]any, key string) bool {
	switch domains := rule[key].(type) {
	case string:
		parts := strings.Split(domains, ",")
		for i, domain := range parts {
			parts[i] = deviceLocationRule(domain)
		}
		if updated := strings.Join(parts, ","); updated != domains {
			rule[key] = updated
			return true
		}
	case []any:
		changed := false
		for i, item := range domains {
			domain, _ := item.(string)
			if updated := deviceLocationRule(domain); updated != domain {
				domains[i] = updated
				changed = true
			}
		}
		return changed
	}
	return false
}

func deviceLocationRule(domain string) string {
	kind, reference, _ := strings.Cut(domain, ":")
	if kind != "ext" && kind != "ext-domain" {
		return domain
	}
	file, tagWithAttributes, _ := strings.Cut(reference, ":")
	tag, attributes, hasAttributes := strings.Cut(tagWithAttributes, "@")
	if file != mediageo.Location || !strings.EqualFold(tag, mediageo.LegacyLocationTag) {
		return domain
	}
	updated := "ext:" + file + ":" + strings.ToLower(mediageo.Tag(file))
	if hasAttributes {
		updated += "@" + attributes
	}
	return updated
}
