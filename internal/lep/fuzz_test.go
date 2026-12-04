package lep_test

import (
	"testing"

	"github.com/laststate/trace/internal/lep"
)

// FuzzValidate ensures the LEP envelope validator never panics on arbitrary
// byte input; it must only return (Header, error).
func FuzzValidate(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("LSTP"))
	f.Add([]byte{0x4c, 0x53, 0x54, 0x50}) // magic only
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = lep.Validate(data)
	})
}

// FuzzPayload ensures payload extraction never panics on arbitrary input.
func FuzzPayload(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("LSTP"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = lep.Payload(data)
	})
}

// FuzzParseTLVs ensures TLV parsing never panics on arbitrary input.
func FuzzParseTLVs(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0x00, 0x01, 0x00, 0x00})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = lep.ParseTLVs(data)
	})
}
