package api

import "testing"

func TestMatchCode(t *testing.T) {
	meta := []byte{0xa2, 0x64, 0x01, 0x02, 0x00, 0x04} // 4-byte CBOR + length 0x0004
	body := []byte{0x60, 0x80, 0x60, 0x40, 0, 0, 0, 0, 0x56}
	compiled := append(append([]byte{}, body...), meta...)
	onchain := append([]byte{}, compiled...)
	copy(onchain[4:8], []byte{1, 2, 3, 4}) // immutable written at deploy time
	if m := matchCode(onchain, compiled, [][2]int{{4, 4}}); m != "full" {
		t.Fatalf("immutable masked: %q", m)
	}
	if m := matchCode(onchain, compiled, nil); m != "" {
		t.Fatalf("unmasked immutable must not match: %q", m)
	}
	other := append(append([]byte{}, compiled[:len(body)]...), 0xa2, 0x64, 0x09, 0x09, 0x00, 0x04)
	if m := matchCode(other, compiled, nil); m != "partial" {
		t.Fatalf("metadata-only difference: %q", m)
	}
	if m := matchCode(compiled[:5], compiled, nil); m != "" {
		t.Fatal("length mismatch matched")
	}
}
