package shortcut

import (
	"testing"
	"unicode/utf16"
)

func TestIsScoopManagedPath(t *testing.T) {
	if !isScoopManagedPath(`C:\Users\alice\scoop\apps\agent-quota\current\agent-quota.exe`) {
		t.Fatalf("expected scoop path to be detected")
	}
	if isScoopManagedPath(`D:\Tools\agent-quota\agent-quota.exe`) {
		t.Fatalf("expected standalone path not to be treated as scoop")
	}
}

func TestBytesContainPath(t *testing.T) {
	target := `D:\Tools\Agent Quota\agent-quota.exe`
	u16 := utf16.Encode([]rune(target))
	raw := make([]byte, 16+len(u16)*2)
	for i, r := range u16 {
		raw[16+i*2] = byte(r)
		raw[16+i*2+1] = byte(r >> 8)
	}
	if !bytesContainPath(raw, target) {
		t.Fatalf("expected UTF-16LE path to match")
	}
	if bytesContainPath(raw, `C:\Other\agent-quota.exe`) {
		t.Fatalf("expected different path not to match")
	}
}
