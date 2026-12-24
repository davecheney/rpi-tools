package uboot

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	ehdrSize = 52
	phdrSize = 32
)

// loadable returns a copy of the ELF file in r that has only its loadable
// segments. U-Boot can start it with bootelf -p, which ignores sections.
func loadable(r io.ReaderAt) ([]byte, error) {
	f, err := elf.NewFile(r)
	if err != nil {
		return nil, err
	}
	if f.Class != elf.ELFCLASS32 || f.Machine != elf.EM_ARM || f.Type != elf.ET_EXEC {
		return nil, fmt.Errorf("not a 32-bit ARM executable: %v %v %v", f.Class, f.Machine, f.Type)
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

	hdr := elf.Header32{
		Type:      uint16(f.Type),
		Machine:   uint16(f.Machine),
		Version:   uint32(elf.EV_CURRENT),
		Entry:     uint32(f.Entry),
		Phoff:     ehdrSize,
		Ehsize:    ehdrSize,
		Phentsize: phdrSize,
		Phnum:     uint16(len(segs)),
	}
	copy(hdr.Ident[:], elf.ELFMAG)
	hdr.Ident[elf.EI_CLASS] = byte(f.Class)
	hdr.Ident[elf.EI_DATA] = byte(f.Data)
	hdr.Ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)

	var head, body bytes.Buffer
	binary.Write(&head, f.ByteOrder, &hdr)
	bodyOff := ehdrSize + phdrSize*len(segs)
	for _, p := range segs {
		binary.Write(&head, f.ByteOrder, &elf.Prog32{
			Type:   uint32(p.Type),
			Off:    uint32(bodyOff + body.Len()),
			Vaddr:  uint32(p.Vaddr),
			Paddr:  uint32(p.Paddr),
			Filesz: uint32(p.Filesz),
			Memsz:  uint32(p.Memsz),
			Flags:  uint32(p.Flags),
			Align:  4,
		})
		if _, err := io.Copy(&body, p.Open()); err != nil {
			return nil, err
		}
		for body.Len()%4 != 0 {
			body.WriteByte(0)
		}
	}
	return append(head.Bytes(), body.Bytes()...), nil
}
