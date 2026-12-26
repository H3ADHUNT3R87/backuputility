//go:build !windows

package core

func SteamDir() string                        { return "" }
func SteamSaveGames() []SteamGame             { return nil }
func SteamInstalledGames() []SteamGame        { return nil }
func SteamExternalSaves() map[string][]string { return nil }
