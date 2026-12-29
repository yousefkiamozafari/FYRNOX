package main

import (
	"errors"
	"os"
)

const autoStartValueName = "Fyrnox"

type runKeyDeleter interface {
	DeleteValue(name string) error
}

// removeAutoStartFromStore deletes only FYRNOX's HKCU Run entry and ignores missing values.
func removeAutoStartFromStore(key runKeyDeleter) error {
	if key == nil {
		return nil
	}
	err := key.DeleteValue(autoStartValueName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
