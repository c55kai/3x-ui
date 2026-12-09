package service

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/xray/mediageo"
)

func TestInstallMediaGeofilesPreservesCustomResources(t *testing.T) {
	setupSettingTestDB(t)
	dir := t.TempDir()
	t.Setenv("XUI_BIN_FOLDER", dir)
	db := database.GetDB()
	if err := db.Exec("CREATE TABLE custom_geo_resources (geo_type TEXT, alias TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO custom_geo_resources (geo_type, alias) VALUES (?, ?)", "geosite", "social").Error; err != nil {
		t.Fatal(err)
	}
	EnsureBundledGeofiles()
	streamingPath := filepath.Join(dir, mediageo.Streaming)
	socialPath := filepath.Join(dir, mediageo.Social)
	if contents, err := os.ReadFile(streamingPath); err != nil || !mediageo.IsManaged(mediageo.Streaming, contents) {
		t.Fatalf("bundled streaming GeoSite was not installed: %v", err)
	}
	if _, err := os.Stat(socialPath); !os.IsNotExist(err) {
		t.Fatalf("expected the registered custom GeoSite to be skipped: %v", err)
	}

	custom := []byte("custom file")
	if err := os.WriteFile(streamingPath, custom, 0644); err != nil {
		t.Fatal(err)
	}
	service := &ServerService{}
	for _, filename := range []string{mediageo.Streaming, mediageo.Social} {
		if err := service.UpdateMediaGeofile(filename); err == nil {
			t.Fatalf("expected a conflict updating %s", filename)
		}
	}
	if contents, err := os.ReadFile(streamingPath); err != nil || !bytes.Equal(custom, contents) {
		t.Fatalf("custom streaming GeoSite was modified: %v", err)
	}
}

func TestMediaGeofileDownloadPreservesExistingFileOnInvalidPayload(t *testing.T) {
	dest := filepath.Join(t.TempDir(), mediageo.Streaming)
	if err := os.WriteFile(dest, embeddedStreaming, 0644); err != nil {
		t.Fatal(err)
	}
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(embeddedSocial)
	}))
	defer testServer.Close()
	if _, err := downloadMediaGeofile(testServer.Client(), testServer.URL, mediageo.Streaming); err == nil {
		t.Fatal("expected the wrong GeoSite tag to be rejected")
	}
	if contents, err := os.ReadFile(dest); err != nil || !bytes.Equal(contents, embeddedStreaming) {
		t.Fatalf("original data was modified: %v", err)
	}
}

func TestMediaGeofileInstallDoesNotReplaceAFileCreatedConcurrently(t *testing.T) {
	dest := filepath.Join(t.TempDir(), mediageo.Streaming)
	custom := []byte("concurrent custom file")
	if err := os.WriteFile(dest, custom, 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeManagedGeofile(dest, embeddedStreaming, false); err == nil {
		t.Fatal("expected installation to preserve the newly created file")
	}
	if got, err := os.ReadFile(dest); err != nil || !bytes.Equal(custom, got) {
		t.Fatalf("the newly created file was modified: %v", err)
	}
}
