package lep

import (
	"encoding/binary"
	"testing"
)

func cpu64Complete() []byte {
	v := make([]byte, 4+36*8)
	v[0], v[1], v[2], v[3] = 1, 0x01, 5, 8
	binary.LittleEndian.PutUint64(v[4+2*8:], 0xdeadbeef)          // x2
	binary.LittleEndian.PutUint64(v[4+31*8:], 0x1234567890abcdef) // x31
	binary.LittleEndian.PutUint64(v[4+32*8:], 0x8000000000000001) // mstatus
	binary.LittleEndian.PutUint64(v[4+33*8:], 2)                  // mcause
	binary.LittleEndian.PutUint64(v[4+34*8:], 0xfeed)             // mtval
	binary.LittleEndian.PutUint64(v[4+35*8:], 0x1000)             // mepc
	return v
}

func TestSemanticTLV16CPU64Complete(t *testing.T) {
	c := DecodeCPU64(cpu64Complete())
	if c == nil || !c.Complete {
		t.Fatal("expected complete CPU64")
	}
	if c.Encoding != 1 || c.Architecture != 5 || c.WordSize != 8 {
		t.Fatalf("header fields wrong: %+v", c)
	}
	if c.Registers[2] != 0xdeadbeef || c.Registers[31] != 0x1234567890abcdef {
		t.Fatalf("registers wrong: x2=%x x31=%x", c.Registers[2], c.Registers[31])
	}
	if c.Registers[32] != 0x8000000000000001 || c.Registers[33] != 2 || c.Registers[34] != 0xfeed || c.Registers[35] != 0x1000 {
		t.Fatalf("csrs wrong: %+v", c.Registers[32:])
	}
}

func TestSemanticTLV16CPU64Unavailable(t *testing.T) {
	c := DecodeCPU64([]byte{1, 0x02, 5, 8})
	if c == nil || c.Complete || len(c.Registers) != 36 || c.Registers[2] != 0 {
		t.Fatalf("unavailable must not infer upper words: %+v", c)
	}
	if DecodeCPU64([]byte{1, 0x02, 5, 8, 9}) != nil {
		t.Fatal("unavailable with trailing bytes must be rejected")
	}
}

func TestSemanticTLV23PowerfailSeal(t *testing.T) {
	v := make([]byte, 13)
	v[0], v[1], v[2] = 1, 1, 1
	binary.LittleEndian.PutUint16(v[3:], 3300)
	binary.LittleEndian.PutUint32(v[5:], 7)
	binary.LittleEndian.PutUint32(v[9:], 0xdeadbeef)
	s := DecodePowerfailSeal(v)
	if s == nil {
		t.Fatal("expected seal")
	}
	if s.Encoding != 1 || s.Reason != 1 || s.Tier != 1 || s.VCAPmv != 3300 || s.BootID != 7 || s.Fault != 0xdeadbeef {
		t.Fatalf("fields wrong: %+v", s)
	}
	if DecodePowerfailSeal(v[:12]) != nil {
		t.Fatal("structurally invalid seal must be ignored")
	}
}

func TestSemanticTLV24Capabilities(t *testing.T) {
	v := make([]byte, 8)
	v[0], v[1], v[2], v[3] = 1, 2, 5, 0
	binary.LittleEndian.PutUint32(v[4:], 0x00000109)
	c := DecodeCapabilities(v)
	if c == nil {
		t.Fatal("expected capabilities")
	}
	if c.Encoding != 1 || c.Profile != 2 || c.Architecture != 5 || c.FeatureBits != 0x00000109 {
		t.Fatalf("fields wrong: %+v", c)
	}
	if DecodeCapabilities(v[:7]) != nil {
		t.Fatal("structurally invalid capabilities must be rejected")
	}
}
