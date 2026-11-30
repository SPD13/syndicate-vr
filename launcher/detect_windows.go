//go:build windows

package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// gogGameID is Syndicate Wars at GOG (the original installer reads it too).
const gogGameID = `1207659193`

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		k, err = registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

func candidateDirs() []string {
	var c []string
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		c = append(c,
			regString(root, `SOFTWARE\GOG.com\Games\`+gogGameID, "path"),
			regString(root, `SOFTWARE\WOW6432Node\GOG.com\Games\`+gogGameID, "path"),
			// the Syndicate Wars Fan Expansion's installer
			regString(root, `Software\SyndWarsFX\CurrentVersion`, "InstallPath"))
	}
	for _, drive := range []string{"C:", "D:", "E:"} {
		c = append(c,
			drive+`\GOG Games\Syndicate Wars`,
			drive+`\Program Files (x86)\GOG Galaxy\Games\Syndicate Wars`,
			drive+`\Program Files (x86)\GOG.com\Syndicate Wars`,
			drive+`\Games\Syndicate Wars`)
	}
	if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
		c = append(c, filepath.Join(pf, "Syndicate Wars Fan Expansion"))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		c = append(c, filepath.Join(pf, "Syndicate Wars Fan Expansion"))
	}
	return append(c, commonCandidates()...)
}

// VRAvailable: an OpenXR runtime is set (SteamVR, Oculus, WMR, ...).
func VRAvailable() (bool, string) {
	rt := regString(registry.LOCAL_MACHINE, `SOFTWARE\Khronos\OpenXR\1`, "ActiveRuntime")
	if rt == "" {
		if os.Getenv("XR_RUNTIME_JSON") != "" {
			return true, os.Getenv("XR_RUNTIME_JSON")
		}
		return false, "no OpenXR runtime installed (SteamVR, Meta Quest Link, ...)"
	}
	return true, rt
}
