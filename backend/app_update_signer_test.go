package backend

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Runs the release signer in a temporary fixture; the real release key and
// client pin are neither needed nor modified by this test.
func TestReleaseSignerMatchesClient(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, ".github", "scripts", "sign-update.mjs")
	pin := filepath.Join(dir, "backend", "update_public_key.txt")
	path := filepath.Join(dir, "latest.json")
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	src, err := os.ReadFile(filepath.Join("..", ".github", "scripts", "sign-update.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	write(script, src)
	write(path, []byte(`{"tag_name":"v1.10.0","body":"更新日志"}`))
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(pub)
	run := func() error {
		cmd := exec.Command(node, script, path)
		cmd.Env = append(os.Environ(), "LX_UPDATE_SIGNING_KEY="+string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
		return cmd.Run()
	}
	write(pin, []byte("invalid"))
	if run() == nil {
		t.Fatal("accepted wrong pin")
	}
	write(pin, []byte(key))
	if err := run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope githubLatestRelease
	if err = json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	release, err := verifiedRelease(envelope, key)
	if err != nil || release.TagName != "v1.10.0" || release.Notes != "更新日志" {
		t.Fatal("client rejected release signature", err)
	}
}
