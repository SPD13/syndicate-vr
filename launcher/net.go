package main

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 0} // downloads may be long; contexts cancel

func userAgent() string { return "syndicate-vr-launcher/" + Version }

func newHash(kind string) hash.Hash {
	if kind == "md5" {
		return md5.New()
	}
	return sha256.New()
}

// fileHash is a file's md5 or sha256 in hex ("" if unreadable).
func fileHash(path, kind string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := newHash(kind)
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// downloadFile downloads url to dest, checking its hash (md5 or sha256)
// when want is given; dest appears only once complete and correct.
func downloadFile(ctx context.Context, url, dest, want, kind string, progress func(float64)) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	part := dest + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	h := newHash(kind)
	total := resp.ContentLength
	var got int64
	buf := make([]byte, 256*1024)
	last := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:n])
			got += int64(n)
			if progress != nil && total > 0 && time.Since(last) > 100*time.Millisecond {
				progress(float64(got) / float64(total))
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(part)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if want != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		_ = os.Remove(part)
		return errors.New("the download is damaged (checksum differs); try again")
	}
	if progress != nil {
		progress(1)
	}
	_ = os.Remove(dest)
	return os.Rename(part, dest)
}

// getJSON reads a small document (the release list, the manifest).
func getBytes(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
