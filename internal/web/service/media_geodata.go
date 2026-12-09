package service

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray/mediageo"
)

//go:embed geosite_streaming.dat
var embeddedStreaming []byte

//go:embed geosite_social.dat
var embeddedSocial []byte

//go:embed geosite_location.dat
var embeddedLocation []byte

const mediaGeositeURL = "https://raw.githubusercontent.com/c55kai/3x-ui/main/internal/web/service/"

func EnsureBundledGeofiles() {
	for _, file := range []struct {
		name string
		data []byte
	}{
		{mediageo.Streaming, embeddedStreaming},
		{mediageo.Social, embeddedSocial},
		{mediageo.Location, embeddedLocation},
	} {
		if err := withManagedGeofile(file.name, func(dest string, current []byte) error {
			if current != nil && (file.name != mediageo.Location || bytes.Equal(current, file.data)) {
				return nil
			}
			return writeManagedGeofile(dest, file.data, current != nil)
		}); err != nil {
			logger.Warningf("install %s: %v", file.name, err)
		}
	}
}

// UpdateMediaGeofile is also used by the management CLI, where the panel
// binary cannot restart the running instance itself.
func (s *ServerService) UpdateMediaGeofile(filename string) error {
	if !mediageo.IsMedia(filename) {
		return fmt.Errorf("unknown media GeoSite %q", filename)
	}
	client := s.settingService.NewProxiedHTTPClient(30 * time.Second)
	return withManagedGeofile(filename, func(_ string, _ []byte) error {
		data, err := downloadMediaGeofile(client, mediaGeositeURL+filename, filename)
		if err != nil {
			return err
		}
		return withManagedGeofile(filename, func(dest string, current []byte) error {
			return writeManagedGeofile(dest, data, current != nil)
		})
	})
}

func withManagedGeofile(filename string, update func(dest string, current []byte) error) error {
	alias := strings.TrimSuffix(strings.TrimPrefix(filename, "geosite_"), ".dat")
	dest := filepath.Join(assetDir(), filename)
	var registered int64
	if db := database.GetDB(); db != nil && db.Migrator().HasTable("custom_geo_resources") {
		if err := db.Table("custom_geo_resources").
			Where("geo_type = ? AND LOWER(alias) = ?", "geosite", alias).Count(&registered).Error; err != nil {
			return fmt.Errorf("check custom GeoSite %s: %w", filename, err)
		}
	}
	if registered > 0 {
		return fmt.Errorf("%s is registered as a custom GeoSite; existing file preserved", filename)
	}
	info, err := os.Lstat(dest)
	if os.IsNotExist(err) {
		return update(dest, nil)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s already exists and is not a regular file; existing file preserved", dest)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return err
	}
	if !mediageo.IsManaged(filename, data) {
		return fmt.Errorf("%s already exists as an unmanaged GeoSite; existing file preserved", dest)
	}
	return update(dest, data)
}

func downloadMediaGeofile(client *http.Client, url, filename string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	const maxMediaGeositeSize = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaGeositeSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMediaGeositeSize || !mediageo.IsManaged(filename, data) {
		return nil, fmt.Errorf("invalid media GeoSite from %s", url)
	}
	return data, nil
}

func writeManagedGeofile(dest string, data []byte, replace bool) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".geosite-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Chmod(0644); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if !replace {
		// A concurrent installer or a manually added file wins if it is
		// already at the destination.
		if err := os.Link(file.Name(), dest); os.IsExist(err) {
			return fmt.Errorf("%s appeared during installation; existing file preserved", dest)
		} else {
			return err
		}
	}
	return os.Rename(file.Name(), dest)
}
