package backend

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadVerifiedUpdate(t *testing.T) {
	payload := strings.Repeat("synthetic installer fixture", 8192)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, payload) }))
	defer server.Close()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
	size := int64(len(payload))
	for _, tc := range []struct {
		name, hash string
		size       int64
		wantErr    bool
	}{
		{"verified", digest, size, false}, {"tampered", strings.Repeat("0", 64), size, true}, {"truncated", digest, size + 1, true}, {"oversize", digest, size - 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var completion int64
			reports := 0
			report := func(p int64) {
				if p <= completion || p > 100 {
					t.Fatalf("unexpected progress: %d after %d", p, completion)
				}
				reports++
				completion = p
			}
			err := downloadVerifiedUpdate(context.Background(), server.Client(), server.URL, tc.hash, tc.size, filepath.Join(t.TempDir(), "setup.exe"), report)
			if reports < 2 || (completion == 100) == tc.wantErr {
				t.Fatalf("received %d progress events, last: %d", reports, completion)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("download error = %v, want error %t", err, tc.wantErr)
			}
		})
	}
}
