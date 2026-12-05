// Package hdlock locks the HD pack (the upgraded look's models) to the
// original game's files: only a player who has them can unpack it.
//
// The pack's files are encrypted (AES-256-GCM) with a random pack key,
// made when the pack is sealed and kept nowhere. The pack carries that key
// locked (hd-lock.json): encrypted with a key derived from the contents of
// a few original game files (HKDF-SHA256 over a salted SHA-256 of them).
// The launcher reads the same files from the player's game, derives the
// same key and unlocks the pack key. Nothing in this code, the repository
// or the release gives the key without the files; a published checksum of
// them does not either (the hash is salted and covers their contents in a
// form of its own).
//
// It proves that the player has the files; it can't stop someone who has
// them from sharing the key or the unpacked models.
package hdlock

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// LockFile is the lock's name in the pack (not encrypted).
const LockFile = "hd-lock.json"

// KeyFiles are the original files the key comes from. They are the same
// in the GOG version and on the CD, have no text (no language), and the
// fan expansion's packages don't replace them.
var KeyFiles = []string{"data/mspr-0.dat", "data/mlpr-0.dat", "qdata/s-proj.dat", "qdata/z-proj.dat"}

const (
	materialLabel = "syndicate-vr hd lock v1\x00"
	kekInfo       = "syndicate-vr hd pack key"
	wrapAAD       = "syndicate-vr hd v1"
)

// Lock is the pack key, locked with the key of one set of original files.
// More locks can be added for game versions whose files differ.
type Lock struct {
	Name    string   `json:"name"`
	Files   []string `json:"files"`
	Salt    []byte   `json:"salt"`
	Nonce   []byte   `json:"nonce"`
	Wrapped []byte   `json:"wrapped"`
}

// Info is hd-lock.json.
type Info struct {
	Format int    `json:"format"`
	Cipher string `json:"cipher"`
	Locks  []Lock `json:"locks"`
}

// ErrNotRecognised: none of the pack's locks opens with the files found.
var ErrNotRecognised = errors.New("the original game's files were not recognised")

// MissingError: a key file is in none of the folders.
type MissingError struct {
	File string
	Dirs []string
}

func (e *MissingError) Error() string {
	return fmt.Sprintf("%s is missing from the original game's files (looked in %s)", e.File, strings.Join(e.Dirs, ", "))
}

// Find is a file of the game in a folder, names in any case ("" if none).
func Find(dir, rel string) string {
	cur := dir
	for _, part := range strings.Split(rel, "/") {
		ents, err := os.ReadDir(cur)
		if err != nil {
			return ""
		}
		next := ""
		for _, e := range ents {
			if strings.EqualFold(e.Name(), part) {
				next = filepath.Join(cur, e.Name())
				break
			}
		}
		if next == "" {
			return ""
		}
		cur = next
	}
	if st, err := os.Stat(cur); err != nil || st.IsDir() {
		return ""
	}
	return cur
}

// Material hashes the files (each from the first folder that has it).
func Material(dirs []string, files []string) ([]byte, error) {
	h := sha256.New()
	h.Write([]byte(materialLabel))
	for _, rel := range files {
		p := ""
		for _, d := range dirs {
			if p = Find(d, rel); p != "" {
				break
			}
		}
		if p == "" {
			return nil, &MissingError{File: rel, Dirs: dirs}
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(b)))
		h.Write([]byte(strings.ToLower(rel)))
		h.Write([]byte{0})
		h.Write(n[:])
		h.Write(b)
	}
	return h.Sum(nil), nil
}

func kek(material, salt []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, material, salt, kekInfo, 32)
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// encrypt: nonce, then the sealed data (the name authenticated with it).
func encrypt(a cipher.AEAD, data []byte, name string) []byte {
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return a.Seal(nonce, nonce, data, []byte(name))
}

func decrypt(a cipher.AEAD, data []byte, name string) ([]byte, error) {
	if len(data) < a.NonceSize() {
		return nil, fmt.Errorf("%s: too short", name)
	}
	out, err := a.Open(nil, data[:a.NonceSize()], data[a.NonceSize():], []byte(name))
	if err != nil {
		return nil, fmt.Errorf("%s: damaged (%v)", name, err)
	}
	return out, nil
}

// NewLock locks a pack key with the key of the files in dirs.
func NewLock(name string, packKey []byte, dirs []string, files []string) (Lock, error) {
	m, err := Material(dirs, files)
	if err != nil {
		return Lock{}, err
	}
	l := Lock{Name: name, Files: files, Salt: make([]byte, 16)}
	if _, err := rand.Read(l.Salt); err != nil {
		return Lock{}, err
	}
	k, err := kek(m, l.Salt)
	if err != nil {
		return Lock{}, err
	}
	a, err := gcm(k)
	if err != nil {
		return Lock{}, err
	}
	l.Nonce = make([]byte, a.NonceSize())
	if _, err := rand.Read(l.Nonce); err != nil {
		return Lock{}, err
	}
	l.Wrapped = a.Seal(nil, l.Nonce, packKey, []byte(wrapAAD))
	return l, nil
}

// Unlock is the pack key, from the first lock that opens with the files
// in dirs. A lock whose files are missing is skipped; if none opens, the
// error is ErrNotRecognised (or the first missing file, if all lacked one).
func (in Info) Unlock(dirs []string) ([]byte, string, error) {
	var missing error
	for _, l := range in.Locks {
		m, err := Material(dirs, l.Files)
		if err != nil {
			if missing == nil {
				missing = err
			}
			continue
		}
		k, err := kek(m, l.Salt)
		if err != nil {
			return nil, "", err
		}
		a, err := gcm(k)
		if err != nil {
			return nil, "", err
		}
		if key, err := a.Open(nil, l.Nonce, l.Wrapped, []byte(wrapAAD)); err == nil {
			return key, l.Name, nil
		}
		missing = nil // the files were there, just not these
	}
	if missing != nil {
		return nil, "", missing
	}
	return nil, "", ErrNotRecognised
}

// plain: files of a pack that stay readable.
func plain(name string) bool { return name == LockFile || name == "hd-readme.txt" }

// Seal encrypts a pack (in, a zip) into out, with one lock per set of
// original folders (folders giving the same files make one lock).
func Seal(in, out string, originals map[string][]string) error {
	if len(originals) == 0 {
		return errors.New("no original game folder to lock the pack with")
	}
	packKey := make([]byte, 32)
	if _, err := rand.Read(packKey); err != nil {
		return err
	}
	info := Info{Format: 1, Cipher: "AES-256-GCM"}
	seen := map[string]bool{}
	for name, dirs := range originals {
		m, err := Material(dirs, KeyFiles)
		if err != nil {
			return err
		}
		if seen[string(m)] {
			continue
		}
		seen[string(m)] = true
		l, err := NewLock(name, packKey, dirs, KeyFiles)
		if err != nil {
			return err
		}
		info.Locks = append(info.Locks, l)
	}
	a, err := gcm(packKey)
	if err != nil {
		return err
	}
	zr, err := zip.OpenReader(in)
	if err != nil {
		return err
	}
	defer zr.Close() // (closed before the rename too: out may be in)
	f, err := os.Create(out + ".part")
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	fail := func(err error) error {
		zw.Close()
		f.Close()
		os.Remove(out + ".part")
		return err
	}
	lockJSON, _ := json.MarshalIndent(info, "", "  ")
	if err := writeEntry(zw, LockFile, lockJSON, zip.Deflate); err != nil {
		return fail(err)
	}
	for _, e := range zr.File {
		if e.FileInfo().IsDir() || e.Name == LockFile {
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return fail(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fail(err)
		}
		method := zip.Store // encrypted data doesn't compress
		if plain(e.Name) {
			method = zip.Deflate
		} else {
			b = encrypt(a, b, e.Name)
		}
		if err := writeEntry(zw, e.Name, b, method); err != nil {
			return fail(err)
		}
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		return fail(err)
	}
	zr.Close() // Windows can't replace a file that is open
	_ = os.Remove(out)
	return os.Rename(out+".part", out)
}

func writeEntry(zw *zip.Writer, name string, b []byte, method uint16) error {
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// ReadInfo is a pack's lock (nil when the pack is not locked).
func ReadInfo(zr *zip.Reader) (*Info, error) {
	for _, e := range zr.File {
		if e.Name != LockFile {
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		var in Info
		if err := json.NewDecoder(rc).Decode(&in); err != nil {
			return nil, fmt.Errorf("%s: %w", LockFile, err)
		}
		if in.Format != 1 {
			return nil, fmt.Errorf("%s: format %d is newer than this launcher: update it", LockFile, in.Format)
		}
		return &in, nil
	}
	return nil, nil
}

// Extract unpacks a pack into dst: a locked one unlocked with the original
// files found in dirs, an unlocked one as it is. progress gets 0..1.
func Extract(zipPath, dst string, dirs []string, progress func(float64)) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	info, err := ReadInfo(&zr.Reader)
	if err != nil {
		return err
	}
	var a cipher.AEAD
	if info != nil {
		key, _, err := info.Unlock(dirs)
		if err != nil {
			return err
		}
		if a, err = gcm(key); err != nil {
			return err
		}
	}
	root, _ := filepath.Abs(dst)
	for i, e := range zr.File {
		out := filepath.Join(dst, filepath.FromSlash(e.Name))
		abs, _ := filepath.Abs(out)
		if abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator)) {
			return fmt.Errorf("bad path in the pack: %s", e.Name)
		}
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if a != nil && !plain(e.Name) {
			if b, err = decrypt(a, b, e.Name); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return err
		}
		if progress != nil {
			progress(float64(i+1) / float64(len(zr.File)))
		}
	}
	return nil
}

// IsLocked says whether a pack zip carries a lock.
func IsLocked(zipPath string) (bool, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return false, err
	}
	defer zr.Close()
	info, err := ReadInfo(&zr.Reader)
	return info != nil, err
}
