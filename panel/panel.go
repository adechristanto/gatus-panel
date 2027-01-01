// Package panel is the web control panel of this fork. It is not part of upstream Gatus.
//
// The panel owns a single file (FileName) in the configuration directory and never touches the other ones.
// Gatus merges every YAML file of that directory, so monitors written by hand and monitors created in the
// panel live side by side.
package panel

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/TwiN/logr"
)

const (
	// PasswordEnvVar holds the password of the panel. The panel is off when it is not set.
	PasswordEnvVar = "GATUS_PANEL_PASSWORD"

	// MinimumPasswordLength is enforced because the panel may be reachable from the internet
	MinimumPasswordLength = 12

	// FileName is the name of the file managed by the panel in the configuration directory
	FileName = "panel.yaml"

	configPathEnvVar = "GATUS_CONFIG_PATH"
)

var (
	errPasswordNotSet   = errors.New(PasswordEnvVar + " is not set")
	errPasswordTooShort = errors.New(PasswordEnvVar + " must be at least 12 characters long")
	errNotADirectory    = errors.New(configPathEnvVar + " must point to a directory, so that the panel can keep its own file in it")

	reloadRequests = make(chan struct{}, 1)
)

// configDirectory returns the configuration directory, or the reason why the panel can't be used
func configDirectory() (string, error) {
	password := os.Getenv(PasswordEnvVar)
	if len(password) == 0 {
		return "", errPasswordNotSet
	}
	if len(password) < MinimumPasswordLength {
		return "", errPasswordTooShort
	}
	path := os.Getenv(configPathEnvVar)
	if info, err := os.Stat(path); len(path) == 0 || err != nil || !info.IsDir() {
		return "", errNotADirectory
	}
	return path, nil
}

// Enabled returns whether the panel can be used
func Enabled() bool {
	_, err := configDirectory()
	return err == nil
}

// Initialize creates the panel's file if it doesn't exist yet. It must be called before the configuration is loaded.
func Initialize() error {
	directory, err := configDirectory()
	if err != nil {
		if errors.Is(err, errPasswordNotSet) {
			logr.Infof("[panel.Initialize] Control panel is off: %s", err.Error())
		} else {
			logr.Warnf("[panel.Initialize] Control panel is off: %s", err.Error())
		}
		return nil
	}
	path := filepath.Join(directory, FileName)
	if _, err = os.Stat(path); errors.Is(err, os.ErrNotExist) {
		err = writeFile(path, &File{})
	}
	return err
}

// WaitForReloadRequest blocks until the panel has saved a change, in which case it returns true, or until the timeout has
// passed
func WaitForReloadRequest(timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-reloadRequests:
		return true
	case <-timer.C:
		return false
	}
}

func requestReload() {
	select {
	case reloadRequests <- struct{}{}:
	default: // a reload is already pending, and it will read the latest file
	}
}
