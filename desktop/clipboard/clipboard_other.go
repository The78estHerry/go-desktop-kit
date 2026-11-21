//go:build !windows && !(darwin && cgo)

package clipboard

func changeCount() uint64 { return 0 }

func writeSecret([]byte) (uint64, error) { return 0, ErrUnavailable }

func clearIf(uint64, []byte) (bool, error) { return false, nil }
