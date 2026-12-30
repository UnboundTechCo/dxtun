//go:build unix && !darwin

package device

// headerSize is 0: packets come as they are.
const headerSize = 0

func putHeader([]byte) {}
