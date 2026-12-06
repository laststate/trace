// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Last State contributors

package lep

import "encoding/binary"

// Semantic decoders for additive LEP v2 TLVs (protocol registry).
// Unknown/malformed values are rejected; unknown feature bits are preserved.

const (
	// CPU64FlagComplete / CPU64FlagUnavailable (registry TLV 16).
	CPU64FlagComplete    = 0x01
	CPU64FlagUnavailable = 0x02
	// LEPArchRISCV64 (registry architecture id 5).
	LEPArchRISCV64 = 5
)

// CPU64 is TLV 16. Complete appends 36 little-endian u64 (x0..x31 + mstatus,
// mcause, mtval, mepc). Unavailable is exactly 4 bytes; no upper words inferred.
type CPU64 struct {
	Encoding     uint8
	Flags        uint8
	Architecture uint8
	WordSize     uint8
	Complete     bool
	Registers    [36]uint64
}

// PowerfailSeal is TLV 23 (13 bytes).
type PowerfailSeal struct {
	Encoding uint8
	Reason   uint8
	Tier     uint8
	VCAPmv   uint16
	BootID   uint32
	Fault    uint32
}

// Capabilities is TLV 24 (8 bytes).
type Capabilities struct {
	Encoding     uint8
	Profile      uint8
	Architecture uint8
	Reserved     uint8
	FeatureBits  uint32
}

// DecodeCPU64 decodes TLV 16 value. Returns nil on structurally invalid input.
func DecodeCPU64(value []byte) *CPU64 {
	if len(value) < 4 {
		return nil
	}
	encoding, flags, arch, wordSize := value[0], value[1], value[2], value[3]
	if encoding != 1 {
		return nil
	}
	// Exactly one flag set.
	if flags != CPU64FlagComplete && flags != CPU64FlagUnavailable {
		return nil
	}
	out := &CPU64{Encoding: encoding, Flags: flags, Architecture: arch, WordSize: wordSize}
	if flags == CPU64FlagUnavailable {
		if len(value) != 4 {
			return nil
		}
		return out
	}
	// COMPLETE
	if len(value) != 4+36*8 {
		return nil
	}
	if arch != LEPArchRISCV64 || wordSize != 8 {
		return nil
	}
	out.Complete = true
	for i := 0; i < 36; i++ {
		out.Registers[i] = binary.LittleEndian.Uint64(value[4+i*8:])
	}
	return out
}

// DecodePowerfailSeal decodes TLV 23 (13 bytes). Structurally invalid -> nil.
func DecodePowerfailSeal(value []byte) *PowerfailSeal {
	if len(value) != 13 || value[0] != 1 {
		return nil
	}
	return &PowerfailSeal{
		Encoding: value[0],
		Reason:   value[1],
		Tier:     value[2],
		VCAPmv:   binary.LittleEndian.Uint16(value[3:5]),
		BootID:   binary.LittleEndian.Uint32(value[5:9]),
		Fault:    binary.LittleEndian.Uint32(value[9:13]),
	}
}

// DecodeCapabilities decodes TLV 24 (8 bytes). Unknown feature bits preserved.
func DecodeCapabilities(value []byte) *Capabilities {
	if len(value) != 8 || value[0] != 1 {
		return nil
	}
	return &Capabilities{
		Encoding:     value[0],
		Profile:      value[1],
		Architecture: value[2],
		Reserved:     value[3],
		FeatureBits:  binary.LittleEndian.Uint32(value[4:8]),
	}
}
