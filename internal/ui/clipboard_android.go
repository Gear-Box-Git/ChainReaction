package ui

func clipboardAvailable() bool { return system != nil }

func readClipboard() string { return system.ReadClipboard() }

func writeClipboard(s string) bool { return system.WriteClipboard(s) }
