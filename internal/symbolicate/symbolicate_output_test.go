package symbolicate

import "testing"

func TestCappedBufferBoundsStoredOutput(t *testing.T) {
	var b cappedBuffer
	b.limit = 4

	n, err := b.Write([]byte("abcd"))
	if err != nil || n != 4 || b.String() != "abcd" || b.overflow {
		t.Fatalf("exact-limit write = (%d, %v, %q, overflow=%t)", n, err, b.String(), b.overflow)
	}

	n, err = b.Write([]byte("efgh"))
	if err != nil || n != 4 || b.String() != "abcd" || !b.overflow {
		t.Fatalf("overflow write = (%d, %v, %q, overflow=%t)", n, err, b.String(), b.overflow)
	}
}
