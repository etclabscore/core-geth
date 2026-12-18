// Copyright 2026 The core-geth Authors
// This file is part of the core-geth library.
//
// The core-geth library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The core-geth library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the core-geth library. If not, see <http://www.gnu.org/licenses/>.

package build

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

func sha256Hex(data string) string {
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:])
}

func newTestChecksumDB(content string) *ChecksumDB {
	return &ChecksumDB{strings.Split(content, "\n")}
}

const (
	contentA = "fixtures of tool a"
	contentB = "fixtures of tool b"
)

// testChecksums has two tools that both release a fixtures.tar.gz.
func testChecksums(urlB string) string {
	return `# This file contains sha256 checksums of optional build dependencies.

# version:tool-a tests@v1.0.0
# https://example.com/a/releases
# https://example.com/a/releases/download/tests%40v1.0.0
` + sha256Hex(contentA) + `  fixtures.tar.gz

# version:tool-b tests@v0.1.0
# ` + urlB + `
` + sha256Hex(contentB) + `  fixtures.tar.gz

# version:tool-c 1.0
` + sha256Hex("c") + `  c.tar.gz

` + sha256Hex("loose") + `  loose.tar.gz
`
}

func TestFindToolEntry(t *testing.T) {
	db := newTestChecksumDB(testChecksums("https://example.com/b/download/tests%40v0.1.0"))
	for _, tc := range []struct {
		tool, file string
		hash, url  string
		err        string
	}{
		{tool: "tool-a", file: "fixtures.tar.gz", hash: sha256Hex(contentA), url: "https://example.com/a/releases/download/tests%40v1.0.0/fixtures.tar.gz"},
		{tool: "tool-b", file: "fixtures.tar.gz", hash: sha256Hex(contentB), url: "https://example.com/b/download/tests%40v0.1.0/fixtures.tar.gz"},
		{tool: "tool-c", file: "c.tar.gz", err: "has no URL defined"},
		{tool: "tool-d", file: "fixtures.tar.gz", err: "does not exist"},
		{tool: "tool-a", file: "c.tar.gz", err: "does not exist"},
		// A file after a blank line belongs to no tool.
		{tool: "tool-c", file: "loose.tar.gz", err: "does not exist"},
		{tool: "", file: "loose.tar.gz", err: "has no URL defined"},
	} {
		hash, url, err := db.findToolEntry(tc.tool, tc.file)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s %s: err = %v, want %q", tc.tool, tc.file, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: unexpected error: %v", tc.tool, tc.file, err)
			continue
		}
		if hash != tc.hash || url != tc.url {
			t.Errorf("%s %s: got (%s, %s), want (%s, %s)", tc.tool, tc.file, hash, url, tc.hash, tc.url)
		}
	}
}

func TestVerifyToolSameFileName(t *testing.T) {
	db := newTestChecksumDB(testChecksums("https://example.com/b"))
	path := filepath.Join(t.TempDir(), "fixtures.tar.gz")
	if err := os.WriteFile(path, []byte(contentA), 0644); err != nil {
		t.Fatal(err)
	}
	// The unscoped check accepts the file for any tool.
	if err := db.Verify(path); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if err := db.VerifyTool("tool-a", path); err != nil {
		t.Errorf("VerifyTool(tool-a): %v", err)
	}
	if err := db.VerifyTool("tool-b", path); err == nil {
		t.Error("VerifyTool(tool-b) accepted the fixtures of tool-a")
	}
}

func TestDownloadToolFile(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/b/fixtures.tar.gz" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(contentB))
	}))
	defer srv.Close()
	db := newTestChecksumDB(testChecksums(srv.URL + "/b"))
	path := filepath.Join(t.TempDir(), "fixtures.tar.gz")

	// A cached file of the other tool is stale: it is downloaded again.
	if err := os.WriteFile(path, []byte(contentA), 0644); err != nil {
		t.Fatal(err)
	}
	if err := db.DownloadToolFile("tool-b", path); err != nil {
		t.Fatalf("DownloadToolFile: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != contentB || requests != 1 {
		t.Fatalf("got %q after %d requests, want %q after 1", got, requests, contentB)
	}
	// A cached file with the tool's checksum is kept.
	if err := db.DownloadToolFile("tool-b", path); err != nil {
		t.Fatalf("DownloadToolFile (cached): %v", err)
	}
	if requests != 1 {
		t.Errorf("cached file downloaded again (%d requests)", requests)
	}
	// A download that does not match the tool's checksum fails.
	if err := db.DownloadToolFile("tool-a", path); err == nil {
		t.Error("DownloadToolFile(tool-a) accepted a file with the wrong checksum")
	}
}
