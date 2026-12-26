//go:build !windows

package core

func IsElevated() bool { return false }
