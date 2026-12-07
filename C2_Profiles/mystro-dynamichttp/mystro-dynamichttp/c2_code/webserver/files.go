package webserver

import (
	"os"
	"path/filepath"
)

// readFileNear reads a file that sits next to the binary of the server.
func readFileNear(name string) ([]byte, error) {
	executable, err := os.Executable()
	if err != nil {
		return os.ReadFile(name)
	}
	return os.ReadFile(filepath.Join(filepath.Dir(executable), name))
}
