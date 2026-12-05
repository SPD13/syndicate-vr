package hdlock

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGame makes an original game folder with the key files, in the
// upper case of the GOG and CD folders; content varies them.
func fakeGame(t *testing.T, content string) string {
	d := t.TempDir()
	for _, f := range KeyFiles {
		p := filepath.Join(d, filepath.FromSlash(strings.ToUpper(f)))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content+f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func plainPack(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "hd.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"models/agent/agent.glb": "glTF model bytes",
		"effects/effects.json":   `{"effects":[]}`,
		"hd-readme.txt":          "readme",
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
	return p
}

func TestSealAndExtract(t *testing.T) {
	gog := fakeGame(t, "original ")
	other := fakeGame(t, "another version ")
	in := plainPack(t)
	sealed := filepath.Join(t.TempDir(), "sealed.zip")
	if err := Seal(in, sealed, map[string][]string{"GOG": {gog}, "other": {other}}); err != nil {
		t.Fatal(err)
	}
	if locked, err := IsLocked(sealed); err != nil || !locked {
		t.Fatal("not locked", err)
	}
	// the models are not readable in the sealed pack; the readme is
	b, _ := os.ReadFile(sealed)
	if strings.Contains(string(b), "glTF model bytes") || strings.Contains(string(b), `"effects"`) {
		t.Fatal("plain data in the sealed pack")
	}
	for _, d := range []string{gog, other} {
		out := t.TempDir()
		if err := Extract(sealed, out, []string{d}, nil); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(filepath.Join(out, "models", "agent", "agent.glb"))
		if string(got) != "glTF model bytes" {
			t.Fatalf("got %q", got)
		}
	}
	// other files: not recognised
	if err := Extract(sealed, t.TempDir(), []string{fakeGame(t, "a modified ")}, nil); !errors.Is(err, ErrNotRecognised) {
		t.Fatalf("modified files: %v", err)
	}
	// a file missing
	partial := fakeGame(t, "original ")
	os.Remove(filepath.Join(partial, "QDATA", "Z-PROJ.DAT"))
	var miss *MissingError
	if err := Extract(sealed, t.TempDir(), []string{partial}, nil); !errors.As(err, &miss) {
		t.Fatalf("missing file: %v", err)
	}
	// ... found in a second folder (the source after the installed data)
	if err := Extract(sealed, t.TempDir(), []string{partial, gog}, nil); err != nil {
		t.Fatal(err)
	}
	// an unlocked pack unpacks as it is
	out := t.TempDir()
	if err := Extract(in, out, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(out, "effects", "effects.json")); string(got) != `{"effects":[]}` {
		t.Fatalf("plain: %q", got)
	}
}

// The key depends on the files' contents, salted: neither a plain hash of
// them nor the pack itself gives it.
func TestMaterial(t *testing.T) {
	a := fakeGame(t, "x")
	m1, err := Material([]string{a}, KeyFiles)
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := Material([]string{fakeGame(t, "y")}, KeyFiles)
	if string(m1) == string(m2) {
		t.Fatal("same material for different files")
	}
	// names in any case
	if Find(a, "data/mspr-0.dat") == "" || Find(a, "DATA/MSPR-0.DAT") == "" || Find(a, "data/nothing") != "" {
		t.Fatal("Find")
	}
}

// A changed byte in a sealed file is caught (by the zip CRC, else GCM).
func TestTampered(t *testing.T) {
	gog := fakeGame(t, "original ")
	sealed := filepath.Join(t.TempDir(), "sealed.zip")
	if err := Seal(plainPack(t), sealed, map[string][]string{"GOG": {gog}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(sealed)
	// the stored (not compressed) model: flip a byte of its sealed data
	zr, _ := zip.OpenReader(sealed)
	var off int64
	for _, f := range zr.File {
		if f.Name == "models/agent/agent.glb" {
			off, _ = f.DataOffset()
		}
	}
	zr.Close()
	b[off+14] ^= 1
	os.WriteFile(sealed, b, 0o644)
	if err := Extract(sealed, t.TempDir(), []string{gog}, nil); err == nil { // the zip CRC or GCM catches it
		t.Fatalf("tampered: %v", err)
	}
}

// GCM itself refuses changed data, or data moved to another file's name.
func TestDecryptChecks(t *testing.T) {
	a, err := gcm(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	c := encrypt(a, []byte("model"), "models/a.glb")
	if b, err := decrypt(a, c, "models/a.glb"); err != nil || string(b) != "model" {
		t.Fatal(b, err)
	}
	if _, err := decrypt(a, c, "models/b.glb"); err == nil {
		t.Fatal("another name opened it")
	}
	c[len(c)-1] ^= 1
	if _, err := decrypt(a, c, "models/a.glb"); err == nil {
		t.Fatal("changed data opened")
	}
}

// Sealing a pack in place (in = out), as pack_hd_assets.py does.
func TestSealInPlace(t *testing.T) {
	gog := fakeGame(t, "original ")
	p := plainPack(t)
	if err := Seal(p, p, map[string][]string{"GOG": {gog}}); err != nil {
		t.Fatal(err)
	}
	if err := Extract(p, t.TempDir(), []string{gog}, nil); err != nil {
		t.Fatal(err)
	}
}
