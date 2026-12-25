//go:build !windows

package regbackup

import "errors"

// ListVendors ist nur unter Windows verfügbar.
func ListVendors() ([]string, error) {
	return nil, errors.New("registry export is only available on Windows")
}
