package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mapledaemon/MagicHandy/web"
)

func TestHashedAssetVariantsAndConditionalRequests(t *testing.T) {
	content := []byte(strings.Repeat("const sample = 42;\n", 100))
	server := &Server{static: fstest.MapFS{"assets/app-abcdefgh.js": {Data: content}, "index.html": {Data: []byte("<html></html>")}}}
	get := func(path, encoding, etag, byteRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept-Encoding", encoding)
		r.Header.Set("If-None-Match", etag)
		r.Header.Set("Range", byteRange)
		w := httptest.NewRecorder()
		server.handleStatic(w, r)
		return w
	}
	path := "/assets/app-abcdefgh.js"
	plain := get(path, "gzip;q=0, *;q=1", "", "")
	compressed := get(path, "br, gzip", "", "")
	if plain.Header().Get("Content-Encoding") != "" || !bytes.Equal(plain.Body.Bytes(), content) || compressed.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(compressed.Header().Get("Cache-Control"), "immutable") || !strings.Contains(compressed.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatal("asset negotiation or immutable cache policy is wrong")
	}
	z, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(z)
	if err != nil || !bytes.Equal(content, got) {
		t.Fatal("compressed bytes differed")
	}
	_ = z.Close()
	a, b := plain.Header().Get("ETag"), compressed.Header().Get("ETag")
	if a == "" || a == b || get(path, "gzip", b, "").Code != 304 || get(path, "gzip", a, "").Code != 200 || get(path, "", a, "").Code != 304 {
		t.Fatal("conditional requests mixed representation validators")
	}
	if partial := get(path, "", "", "bytes=0-4"); partial.Code != 206 || partial.Body.String() != "const" {
		t.Fatal("identity range lost")
	}
	if page := get("/settings", "", "", ""); page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("SPA shell was cached as an immutable asset")
	}
}

// The speech detector model is named by its SHA-256 prefix, and the browser
// checks the full digest before use, so it can be cached for good. Weights
// are served uncompressed: gzip saves under a fifth and would stay resident.
func TestSpeechModelIsCachedAsContentAddressed(t *testing.T) {
	static := web.FS()
	raw, err := fs.ReadFile(static, "assets/silero-9e2449e1.onnx")
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(raw); !strings.HasPrefix(hex.EncodeToString(sum[:]), "9e2449e1") {
		t.Fatal("model name no longer matches its digest")
	}
	server := &Server{static: static}
	request := func(etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/assets/silero-9e2449e1.onnx", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		server.handleStatic(w, r)
		return w
	}
	first := request("")
	if first.Code != http.StatusOK || !strings.Contains(first.Header().Get("Cache-Control"), "immutable") ||
		first.Header().Get("Content-Encoding") != "" || !bytes.Equal(first.Body.Bytes(), raw) {
		t.Fatalf("model response: %d %q %q %d bytes", first.Code, first.Header().Get("Cache-Control"), first.Header().Get("Content-Encoding"), first.Body.Len())
	}
	if etag := first.Header().Get("ETag"); etag == "" || request(etag).Code != http.StatusNotModified {
		t.Fatal("model revalidation failed")
	}
	if len(server.assets.gzip) != 0 {
		t.Fatal("model weights were compressed and kept")
	}
}
