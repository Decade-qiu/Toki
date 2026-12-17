package agents

import "errors"

const (
	maxInt64Value    = int64(1<<63 - 1)
	maxInt64AsUint64 = uint64(1<<63 - 1)
)

var diskFreeBytes = platformDiskFreeBytes

func diskFreeBytesFromStatfs(availableBlocks, blockSizeBytes int64) (int64, error) {
	if availableBlocks < 0 {
		return 0, errors.New("available disk blocks are negative")
	}
	if blockSizeBytes <= 0 {
		return 0, errors.New("disk block size is not positive")
	}
	return diskFreeBytesFromBlocks(uint64(availableBlocks), uint64(blockSizeBytes))
}

func diskFreeBytesFromBlocks(availableBlocks, blockSizeBytes uint64) (int64, error) {
	if blockSizeBytes == 0 {
		return 0, errors.New("disk block size is zero")
	}
	if availableBlocks > maxInt64AsUint64/blockSizeBytes {
		return maxInt64Value, nil
	}
	return int64(availableBlocks * blockSizeBytes), nil
}

func saturatingAddInt64(values ...int64) int64 {
	var total int64
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if value > maxInt64Value-total {
			return maxInt64Value
		}
		total += value
	}
	return total
}
