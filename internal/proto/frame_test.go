package proto

import (
	"bytes"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	f := &Frame{Type: TypeData, TTL: MaxTTL, Src: 0x1122334455667788, Dst: 0x8877665544332211}
	f.Nonce[0] = 0xaa
	f.Payload = []byte("ciphertext")

	got, err := Decode(f.Encode())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Type != f.Type || got.TTL != f.TTL || got.Src != f.Src || got.Dst != f.Dst {
		t.Fatalf("header mismatch: %+v", got)
	}
	if got.Nonce != f.Nonce {
		t.Fatal("nonce mismatch")
	}
	if !bytes.Equal(got.Payload, f.Payload) {
		t.Fatal("payload mismatch")
	}
}

func TestDecodeRejectsShortFrame(t *testing.T) {
	if _, err := Decode(make([]byte, HeaderLen-1)); err != ErrShortFrame {
		t.Fatalf("err = %v, want ErrShortFrame", err)
	}
}
