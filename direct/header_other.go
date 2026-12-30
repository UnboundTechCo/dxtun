//go:build unix && !darwin

package direct

func withoutHeader(int, bool) error { return nil }
