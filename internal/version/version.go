/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT license, see LICENSE in the project root for details.
*/
package version

import (
	"fmt"
	"os"
)

var (
	GitCommit, Version string
)

func Release() string {
	if Version == "" {
		Version = "dev"
	}

	return Version
}

func Commit() string {
	return GitCommit
}

func Banner() string {
	return `
 _       _    _                  _ _
| | ___ | | _(_)      _ __   ___| (_)
| |/ _ \| |/ / |_____| '_ \ / __| | |
| | (_) |   <| |_____| |_) | (__| | |
|_|\___/|_|\_\_|     | .__/ \___|_|_|
                     |_|
`
}

func Print() {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		fmt.Printf("%s\n", Banner())
	} else {
		fmt.Printf("\033[34m%s\033[0m\n", Banner())
	}
	fmt.Printf("Release: %s\n", Release())
	fmt.Printf("Commit:  %s\n", Commit())
}
