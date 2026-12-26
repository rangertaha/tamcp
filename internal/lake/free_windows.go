package lake

import "golang.org/x/sys/windows"

// FreeBytes is the free space of the disk that has path, or will have it.
func FreeBytes(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(existing(path))
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	return free, err
}
