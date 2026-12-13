/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT license, see LICENSE in the project root for details.
*/
package version

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func capture(t *testing.T, f func()) string {
	t.Helper()

	originalStdout := os.Stdout

	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	_ = w.Close()
	os.Stdout = originalStdout

	var buf = make([]byte, 5096)
	n, _ := r.Read(buf)
	return string(buf[:n])
}

func releaseReturnsDevWhenVersionIsEmpty(t *testing.T) {
	Version = ""
	expected := "dev"
	assert.Equal(t, expected, Release())
}

func commitReturnsEmptyStringWhenGitCommitIsEmpty(t *testing.T) {
	GitCommit = ""
	expected := ""
	assert.Equal(t, expected, Commit())
}

func releaseReturnsVersionWhenVersionIsSet(t *testing.T) {
	Version = "v1.0.0"
	expected := "v1.0.0"
	assert.Equal(t, expected, Release())
}

func commitReturnsCommitHashWhenGitCommitIsSet(t *testing.T) {
	GitCommit = "f98352c5101f5097c183cb667401a4f459dc7221"
	expected := "f98352c5101f5097c183cb667401a4f459dc7221"
	assert.Equal(t, expected, Commit())
}

func bannerReturnsLogo(t *testing.T) {
	expected := `
 _       _    _                  _ _
| | ___ | | _(_)      _ __   ___| (_)
| |/ _ \| |/ / |_____| '_ \ / __| | |
| | (_) |   <| |_____| |_) | (__| | |
|_|\___/|_|\_\_|     | .__/ \___|_|_|
                     |_|
`

	assert.Equal(t, expected, Banner())
	assert.Len(t, Banner(), 215)
}

func printOutputsVersionCommitAndBanner(t *testing.T) {
	Version = "v1.0.0"
	GitCommit = "f98352c5101f5097c183cb667401a4f459dc7221"

	output := capture(t, func() {
		Print()
	})
	assert.Contains(t, output, Banner())
	assert.Contains(t, output, "Release: "+Release())
	assert.Contains(t, output, "Commit:  "+Commit())
}

func printOutputsBannerWithoutColorWhenEnvVarIsSet(t *testing.T) {
	_ = os.Setenv("NO_COLOR", "1")
	defer func() {
		_ = os.Unsetenv("NO_COLOR")
	}()

	output := capture(t, func() {
		Print()
	})
	assert.Contains(t, output, Banner())
	assert.NotContains(t, output, "\033[34m")
	assert.NotContains(t, output, "\033[0m")
}

func TestVersion(t *testing.T) {
	t.Run("version.Release returns 'dev' when Version is empty", releaseReturnsDevWhenVersionIsEmpty)
	t.Run("version.Commit returns empty string when GitCommit is empty", commitReturnsEmptyStringWhenGitCommitIsEmpty)
	t.Run("version.Release returns Version when Version is set", releaseReturnsVersionWhenVersionIsSet)
	t.Run("version.Commit returns commit hash when GitCommit is set", commitReturnsCommitHashWhenGitCommitIsSet)
	t.Run("version.Banner returns the correct logo", bannerReturnsLogo)
	t.Run("version.Print outputs version, commit and banner", printOutputsVersionCommitAndBanner)
	t.Run("version.Print outputs banner without color when env var is set", printOutputsBannerWithoutColorWhenEnvVarIsSet)
}
