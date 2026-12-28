package shortcut

import (
	"bytes"
	"strings"
	"unicode/utf16"
)

const DisplayName = "Agent Quota"

// isScoopManagedPath returns true when the executable is managed by Scoop,
// which already creates its own Start Menu shortcut under "Scoop Apps".
func isScoopManagedPath(exePath string) bool {
	norm := strings.ToLower(strings.ReplaceAll(exePath, "/", `\`))
	return strings.Contains(norm, `\scoop\apps\agent-quota\`)
}

// bytesContainPath checks whether a Windows .lnk binary already embeds targetPath
// in either UTF-16LE or ASCII form (case-insensitive on ASCII fallback).
func bytesContainPath(data []byte, targetPath string) bool {
	if len(data) == 0 || targetPath == "" {
		return false
	}
	if bytes.Contains(bytes.ToLower(data), bytes.ToLower([]byte(targetPath))) {
		return true
	}
	u16 := utf16.Encode([]rune(targetPath))
	buf := make([]byte, len(u16)*2)
	for i, r := range u16 {
		buf[i*2] = byte(r)
		buf[i*2+1] = byte(r >> 8)
	}
	return bytes.Contains(data, buf)
}
