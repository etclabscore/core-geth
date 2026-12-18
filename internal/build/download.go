// Copyright 2019 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package build

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ChecksumDB keeps file checksums.
type ChecksumDB struct {
	allChecksums []string
}

// MustLoadChecksums loads a file containing checksums.
func MustLoadChecksums(file string) *ChecksumDB {
	content, err := os.ReadFile(file)
	if err != nil {
		log.Fatal("can't load checksum file: " + err.Error())
	}
	return &ChecksumDB{strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")}
}

// Verify checks whether the given file is valid according to the checksum database.
func (db *ChecksumDB) Verify(path string) error {
	fd, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fd.Close()

	h := sha256.New()
	if _, err := io.Copy(h, bufio.NewReader(fd)); err != nil {
		return err
	}
	fileHash := hex.EncodeToString(h.Sum(nil))
	if !db.findHash(filepath.Base(path), fileHash) {
		return fmt.Errorf("invalid file hash: %s %s", fileHash, filepath.Base(path))
	}
	return nil
}

func (db *ChecksumDB) findHash(basename, hash string) bool {
	want := hash + "  " + basename
	for _, line := range db.allChecksums {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// VerifyTool checks the given file against the checksum that the database
// defines for it under the given tool (see findToolEntry).
func (db *ChecksumDB) VerifyTool(tool, path string) error {
	want, _, err := db.findToolEntry(tool, filepath.Base(path))
	if err != nil {
		return err
	}
	fileHash, err := hashFile(path)
	if err != nil {
		return err
	}
	if fileHash != want {
		return fmt.Errorf("invalid file hash: %s %s (%s)", fileHash, filepath.Base(path), tool)
	}
	return nil
}

// findToolEntry returns the checksum and the URL of a file of the given tool.
// It only looks at the block of the database that the tool's
// `# version:<tool> <version>` comment starts, up to the next blank line, as two
// tools may release a file of the same name (fixtures.tar.gz). The URL is the
// last URL comment of the block before the checksum line. The URL lookup is
// ported from go-ethereum internal/download (6d4fb7f8a^), which parses it when
// loading the database.
func (db *ChecksumDB) findToolEntry(tool, basename string) (hash, fileURL string, err error) {
	var base, blockTool string
	for _, line := range db.allChecksums {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			base, blockTool = "", ""
		case strings.HasPrefix(line, "#"):
			content := strings.TrimLeft(line, "# ")
			switch {
			case strings.HasPrefix(content, "version:"):
				if fields := strings.Fields(strings.TrimPrefix(content, "version:")); len(fields) > 0 {
					blockTool = fields[0]
				}
			case strings.HasPrefix(content, "https://") || strings.HasPrefix(content, "http://"):
				base = content
			}
		default:
			fields := strings.Fields(line)
			if blockTool != tool || len(fields) != 2 || fields[1] != basename {
				continue
			}
			if base == "" {
				return "", "", fmt.Errorf("file %q of %s has no URL defined", basename, tool)
			}
			u, err := url.Parse(base)
			if err != nil {
				return "", "", err
			}
			return fields[0], u.JoinPath(basename).String(), nil
		}
	}
	return "", "", fmt.Errorf("file %q of %s does not exist in checksum database", basename, tool)
}

// DownloadToolFile downloads a file of the given tool from the URL that the
// checksum database defines for it, and verifies it against the tool's
// checksum. A file already at dstPath with that checksum is kept.
func (db *ChecksumDB) DownloadToolFile(tool, dstPath string) error {
	_, fileURL, err := db.findToolEntry(tool, filepath.Base(dstPath))
	if err != nil {
		return err
	}
	return download(fileURL, dstPath, func(path string) error { return db.VerifyTool(tool, path) })
}

// DownloadFile downloads a file and verifies its checksum.
func (db *ChecksumDB) DownloadFile(url, dstPath string) error {
	return download(url, dstPath, db.Verify)
}

// download fetches url into dstPath unless verify accepts the file already
// there, and checks the result with verify.
func download(url, dstPath string, verify func(string) error) error {
	if err := verify(dstPath); err == nil {
		fmt.Printf("%s is up-to-date\n", dstPath)
		return nil
	}
	fmt.Printf("%s is stale\n", dstPath)
	fmt.Printf("downloading from %s\n", url)

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download error: %v", err)
	} else if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download error: status %d", resp.StatusCode)
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}
	fd, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	dst := newDownloadWriter(fd, resp.ContentLength)
	_, err = io.Copy(dst, resp.Body)
	dst.Close()
	if err != nil {
		return err
	}
	return verify(dstPath)
}

// hashFile returns the hex SHA-256 of a file.
func hashFile(path string) (string, error) {
	fd, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fd.Close()

	h := sha256.New()
	if _, err := io.Copy(h, bufio.NewReader(fd)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type downloadWriter struct {
	file    *os.File
	dstBuf  *bufio.Writer
	size    int64
	written int64
	lastpct int64
}

func newDownloadWriter(dst *os.File, size int64) *downloadWriter {
	return &downloadWriter{
		file:   dst,
		dstBuf: bufio.NewWriter(dst),
		size:   size,
	}
}

func (w *downloadWriter) Write(buf []byte) (int, error) {
	n, err := w.dstBuf.Write(buf)

	// Report progress.
	w.written += int64(n)
	pct := w.written * 10 / w.size * 10
	if pct != w.lastpct {
		if w.lastpct != 0 {
			fmt.Print("...")
		}
		fmt.Print(pct, "%")
		w.lastpct = pct
	}
	return n, err
}

func (w *downloadWriter) Close() error {
	if w.lastpct > 0 {
		fmt.Println() // Finish the progress line.
	}
	flushErr := w.dstBuf.Flush()
	closeErr := w.file.Close()
	if flushErr != nil {
		return flushErr
	}
	return closeErr
}
