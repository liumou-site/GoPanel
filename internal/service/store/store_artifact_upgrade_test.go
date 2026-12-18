package service

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreArtifactArchiveName(t *testing.T) {
	name, err := storeArtifactArchiveName(StoreTypeBinary, nil, `share-go_linux_amd64.tar.gz`, ``)
	if err != nil || name != storeOfflineBinaryArchiveName {
		t.Fatalf("binary archive name = %q, %v", name, err)
	}
	if _, err := storeArtifactArchiveName(StoreTypeBinary, nil, `share-go.zip`, ``); err == nil {
		t.Fatalf("expected error for non tar.gz archive")
	}
	spec := &StoreAppSpec{Package: &StorePackage{Types: []string{PackageFormatDeb}}}
	format, selectErr := storePackageSelectFormat(spec.Package.Types)
	if selectErr == nil && strings.Compare(format, PackageFormatDeb) == 0 {
		name, err = storeArtifactArchiveName(StoreTypePackage, spec, `app_1.0.deb`, ``)
		if err != nil || name != storeOfflinePackageDebName {
			t.Fatalf("package archive name = %q, %v", name, err)
		}
		if _, err := storeArtifactArchiveName(StoreTypePackage, spec, `app_1.0.rpm`, ``); err == nil {
			t.Fatalf("expected format mismatch error")
		}
	}
}

func TestDownloadStoreArtifactVerifiesSHA256(t *testing.T) {
	payload := []byte(`artifact-bytes`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	dir := t.TempDir()
	target := filepath.Join(dir, `app.tar.gz`)
	sum := sha256.Sum256(payload)
	if err := downloadStoreArtifact(server.URL, target, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("downloadStoreArtifact() error = %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("downloaded file mismatch: %v", err)
	}
	if err := downloadStoreArtifact(server.URL, filepath.Join(dir, `bad.tar.gz`), `deadbeef`); err == nil {
		t.Fatalf("expected sha256 mismatch error")
	}
}
