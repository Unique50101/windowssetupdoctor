//go:build !windows

package doctor

func platformVersion(_ string) (string, string) { return "", "" }

func platformLocalPath(_ string) bool { return true }

func platformLongPath(path string) string { return path }
