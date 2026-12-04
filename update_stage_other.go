//go:build !windows && !js

package mygo

import "errors"

func startStagedFileUpdate(string, string) (bool, error) {
	return false, errors.New("staged file updates are only used on Windows")
}

func relaunchAfterStagedFileUpdate() bool { return false }
