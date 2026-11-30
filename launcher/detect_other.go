//go:build !windows

package main

func candidateDirs() []string { return commonCandidates() }

// VRAvailable: the VR version is Windows only.
func VRAvailable() (bool, string) {
	return false, "VR is available on Windows only"
}
