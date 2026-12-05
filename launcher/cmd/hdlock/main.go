// hdlock seals the HD pack to the original game's files, and checks that a
// sealed pack opens (see package hdlock).
//
//	go run ./cmd/hdlock seal -in plain.zip -out sealed.zip -original "GOG=D:/GOG/Syndicate Wars/SWARS" [-original "CD=E:/GAME" ...]
//	go run ./cmd/hdlock check -in sealed.zip -original DIR
//	go run ./cmd/hdlock open -in sealed.zip -out DIR -original DIR   (unpacks it, as the launcher does)
//
// An -original is a folder of the original game (GOG's SWARS, or the CD's
// GAME, or an installed gamedata), with an optional NAME= before it. Each
// set of different files gets a lock; folders with the same files share one.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/SPD13/syndicate-vr/launcher/hdlock"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ", ") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "seal" && os.Args[1] != "check" && os.Args[1] != "open") {
		fmt.Fprintln(os.Stderr, "usage: hdlock seal|check|open -in ZIP [-out ZIP|DIR] -original [NAME=]DIR ...")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	in := fs.String("in", "", "the pack")
	out := fs.String("out", "", "seal: the sealed pack (default: in place)")
	var originals list
	fs.Var(&originals, "original", "[NAME=]DIR: a folder of the original game (repeat for other versions)")
	_ = fs.Parse(os.Args[2:])
	if *in == "" || len(originals) == 0 {
		fs.Usage()
		os.Exit(2)
	}
	sets := map[string][]string{}
	for _, o := range originals {
		name, dir, ok := strings.Cut(o, "=")
		if !ok || len(name) == 1 { // no name, or a drive letter (C:...)
			name, dir = "original game files", o
		}
		sets[name] = append(sets[name], dir)
	}
	switch os.Args[1] {
	case "open":
		var dirs []string
		for _, d := range sets {
			dirs = append(dirs, d...)
		}
		if *out == "" {
			fs.Usage()
			os.Exit(2)
		}
		if err := hdlock.Extract(*in, *out, dirs, nil); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("unpacked into", *out)
	case "seal":
		if *out == "" {
			*out = *in
		}
		if err := hdlock.Seal(*in, *out, sets); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("sealed:", *out)
		fallthrough
	case "check":
		p := *in
		if *out != "" {
			p = *out
		}
		tmp, err := os.MkdirTemp("", "hdlock")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		defer os.RemoveAll(tmp)
		for name, d := range sets {
			if err := hdlock.Extract(p, tmp, d, nil); err != nil {
				fmt.Fprintf(os.Stderr, "error: does not open with %s (%s): %v\n", name, strings.Join(d, ", "), err)
				os.Exit(1)
			}
			fmt.Printf("opens with %s (%s)\n", name, strings.Join(d, ", "))
		}
	}
}
