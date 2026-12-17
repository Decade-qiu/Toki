//go:build !windows

package agents

import "golang.org/x/sys/unix"

func platformDiskFreeBytes(path string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return diskFreeBytesFromStatfs(int64(stat.Bavail), int64(stat.Bsize))
}
