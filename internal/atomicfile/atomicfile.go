package atomicfile

import "fmt"

// Replace atomically moves source over destination on the same filesystem.
func Replace(source, destination string) error {
	if err := replace(source, destination); err != nil {
		return fmt.Errorf(
			"atomicfile: replace destination %q with source %q: %w",
			destination,
			source,
			err,
		)
	}
	return nil
}
