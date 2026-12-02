//go:build windows

package main

import "golang.org/x/sys/windows"

// documentsDir beachtet auch einen nach OneDrive umgeleiteten Dokumente-Ordner.
func documentsDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
}
