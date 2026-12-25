//go:build !windows

package reg

import "errors"

// CaptureHKCU ist nur unter Windows verfügbar.
func CaptureHKCU(string) (Key, []string, error) {
	return Key{}, nil, errors.New("registry export is only available on Windows")
}
