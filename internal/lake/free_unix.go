//go:build !windows

package lake

import "golang.org/x/sys/unix"

// FreeBytes is the free space of the disk that has path, or will have it.
func FreeBytes(path string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(existing(path), &s); err != nil {
		return 0, err
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}
