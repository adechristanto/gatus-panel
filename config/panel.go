package config

// This file is not part of upstream Gatus. It contains what the control panel needs from this package.

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/TwiN/deepmerge"
)

// AllowNoEndpoints makes a configuration without any endpoint valid, which is necessary for the first monitor to be
// created, and the last one to be deleted, from the control panel
var AllowNoEndpoints bool

// ValidateDirectoryWithFile validates the configuration that LoadConfiguration would load from a directory if the file
// called fileName at the root of that directory had the content passed as parameter. Nothing is written.
func ValidateDirectoryWithFile(directory, fileName string, content []byte) (*Config, error) {
	resolvedDirectory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, err
	}
	var configBytes []byte
	merged := false
	err = walkConfigDir(directory, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		data := content
		if path == filepath.Join(resolvedDirectory, fileName) {
			merged = true
		} else if data, err = os.ReadFile(path); err != nil {
			return err
		}
		configBytes, err = deepmerge.YAML(configBytes, data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !merged {
		if configBytes, err = deepmerge.YAML(configBytes, content); err != nil {
			return nil, err
		}
	}
	return parseAndValidateConfigBytes(configBytes)
}
