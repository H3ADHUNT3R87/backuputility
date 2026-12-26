//go:build !windows

package core

func SteamDir() string            { return "" }
func SteamSaveGames() []SteamGame { return nil }
