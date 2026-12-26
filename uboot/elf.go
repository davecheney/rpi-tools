package uboot

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// loadable returns a copy of the ELF file in r that has only its loadable
// segments. U-Boot can start it with bootelf -p, which ignores sections.
func loadable(r io.ReaderAt) ([]byte, error) {
	f, err := elf.NewFile(r)
	if err != nil {
		return nil, err
	}
	arm := f.Class == elf.ELFCLASS32 && f.Machine == elf.EM_ARM
	arm64 := f.Class == elf.ELFCLASS64 && f.Machine == elf.EM_AARCH64
	if !(arm || arm64) || f.Type != elf.ET_EXEC {
		return nil, fmt.Errorf("not an ARM or ARM64 executable: %v %v %v", f.Class, f.Machine, f.Type)
	}
	var segs []*elf.Prog
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Memsz > 0 {
			segs = append(segs, p)
		}
	}
	if len(segs) == 0 {
		return nil, errors.New("no loadable segments")
	}

	ehdrSize, phdrSize := binary.Size(elf.Header32{}), binary.Size(elf.Prog32{})
	if arm64 {
		ehdrSize, phdrSize = binary.Size(elf.Header64{}), binary.Size(elf.Prog64{})
	}

	var ident [elf.EI_NIDENT]byte
	copy(ident[:], elf.ELFMAG)
	ident[elf.EI_CLASS] = byte(f.Class)
	ident[elf.EI_DATA] = byte(f.Data)
	ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)

	var head, body bytes.Buffer
	if arm64 {
		binary.Write(&head, f.ByteOrder, &elf.Header64{
			Ident:     ident,
			Type:      uint16(f.Type),
			Machine:   uint16(f.Machine),
			Version:   uint32(elf.EV_CURRENT),
			Entry:     f.Entry,
			Phoff:     uint64(ehdrSize),
			Ehsize:    uint16(ehdrSize),
			Phentsize: uint16(phdrSize),
			Phnum:     uint16(len(segs)),
		})
	} else {
		binary.Write(&head, f.ByteOrder, &elf.Header32{
			Ident:     ident,
			Type:      uint16(f.Type),
			Machine:   uint16(f.Machine),
			Version:   uint32(elf.EV_CURRENT),
			Entry:     uint32(f.Entry),
			Phoff:     uint32(ehdrSize),
			Ehsize:    uint16(ehdrSize),
			Phentsize: uint16(phdrSize),
			Phnum:     uint16(len(segs)),
		})
	}
	const align = 8
	bodyOff := (ehdrSize + phdrSize*len(segs) + align - 1) &^ (align - 1)
	for _, p := range segs {
		off := bodyOff + body.Len()
		if arm64 {
			binary.Write(&head, f.ByteOrder, &elf.Prog64{
				Type:   uint32(p.Type),
				Flags:  uint32(p.Flags),
				Off:    uint64(off),
				Vaddr:  p.Vaddr,
				Paddr:  p.Paddr,
				Filesz: p.Filesz,
				Memsz:  p.Memsz,
				Align:  align,
			})
		} else {
			binary.Write(&head, f.ByteOrder, &elf.Prog32{
				Type:   uint32(p.Type),
				Off:    uint32(off),
				Vaddr:  uint32(p.Vaddr),
				Paddr:  uint32(p.Paddr),
				Filesz: uint32(p.Filesz),
				Memsz:  uint32(p.Memsz),
				Flags:  uint32(p.Flags),
				Align:  align,
			})
		}
		if _, err := io.Copy(&body, p.Open()); err != nil {
			return nil, err
		}
		for body.Len()%align != 0 {
			body.WriteByte(0)
		}
	}
	for head.Len() < bodyOff {
		head.WriteByte(0)
	}
	return append(head.Bytes(), body.Bytes()...), nil
}
