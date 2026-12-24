package uboot

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// board simulates U-Boot on a serial port.
type board struct {
	t        *testing.T
	out      []byte // to the host
	in       []byte // from the host
	running  bool   // a program runs, U-Boot does not answer
	resets   int
	receive  bool // YMODEM transfer
	size     int
	started  bool // the YMODEM header arrived
	file     []byte
	commands []string
	nak      bool // refuse the next data block once
}

func (b *board) Read(p []byte) (int, error) {
	n := copy(p, b.out)
	b.out = b.out[n:]
	if n == 0 {
		time.Sleep(time.Millisecond)
	}
	return n, nil
}

func (b *board) ResetInputBuffer() error { b.out = nil; return nil }

func (b *board) SetRTS(on bool) error {
	if !on {
		b.resets++
		b.running = false
		b.out = append(b.out, "\x00U-Boot 2027.01\r\nU-Boot> "...)
	}
	return nil
}

func (b *board) Break(time.Duration) error { return io.ErrUnexpectedEOF }

func (b *board) Write(p []byte) (int, error) {
	if b.running {
		return len(p), nil
	}
	b.in = append(b.in, p...)
	for b.step() {
	}
	return len(p), nil
}

func (b *board) step() bool {
	if b.receive {
		return b.block()
	}
	i := bytes.IndexByte(b.in, '\r')
	if i < 0 {
		return false
	}
	cmd := string(b.in[:i])
	b.in = b.in[i+1:]
	b.out = append(b.out, cmd+"\r\n"...)
	switch {
	case strings.HasPrefix(cmd, "loady"):
		b.receive, b.started, b.file = true, false, nil
		b.out = append(b.out, "## Ready for binary (ymodem) download\r\nC"...)
	case strings.Contains(cmd, "bootelf"):
		b.running = true
		b.out = append(b.out, "hello\r\n"...)
	case strings.HasPrefix(cmd, "fatwrite"):
		b.out = append(b.out, "1 bytes written\r\nU-Boot> "...)
	case strings.HasPrefix(cmd, "fatload"):
		b.out = append(b.out, fmt.Sprintf("Total of %d byte(s) were the same\r\nU-Boot> ", b.size)...)
	default:
		b.out = append(b.out, prompt...)
	}
	if cmd != "" {
		b.commands = append(b.commands, cmd)
	}
	return true
}

func (b *board) block() bool {
	if len(b.in) == 0 {
		return false
	}
	n := 128
	switch b.in[0] {
	case eot:
		b.in = b.in[1:]
		b.out = append(b.out, ack, 'C')
		return true
	case stx:
		n = 1024
	case soh:
	default:
		b.t.Fatalf("unexpected block type %#x", b.in[0])
	}
	if len(b.in) < n+5 {
		return false
	}
	seq, data := b.in[1], b.in[3:3+n]
	if b.in[2] != ^seq || crc16(b.in[3:5+n]) != 0 {
		b.t.Fatal("damaged block")
	}
	b.in = b.in[n+5:]
	switch {
	case !b.started:
		fmt.Sscan(string(bytes.Split(data, []byte{0})[1]), &b.size)
		b.started = true
		b.out = append(b.out, ack, 'C')
	case n == 128:
		b.receive = false
		b.out = append(b.out, ack)
		b.out = append(b.out, fmt.Sprintf("## Total Size      = %#x = %d Bytes\r\nU-Boot> ", b.size, b.size)...)
	case b.nak:
		b.nak = false
		b.out = append(b.out, 0x15)
	default:
		b.file = append(b.file, data...)
		b.out = append(b.out, ack)
	}
	return true
}

func TestFlash(t *testing.T) {
	image := bytes.Repeat([]byte("0123456789"), 500)
	for _, tt := range []struct {
		name   string
		board  board
		save   string
		resets int
	}{
		{name: "at the prompt"},
		{name: "program runs", board: board{running: true}, resets: 1},
		{name: "block sent again", board: board{nak: true}},
		{name: "save", save: "tinygo.elf"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := &tt.board
			b.t = t
			var log bytes.Buffer
			if err := flash(b, "main", image, Options{Save: tt.save, Log: &log}); err != nil {
				t.Fatal(err)
			}
			if b.resets != tt.resets {
				t.Errorf("got %d resets, want %d", b.resets, tt.resets)
			}
			if b.size != len(image) || !bytes.HasPrefix(b.file, image) {
				t.Errorf("got %d bytes, want the image of %d bytes", b.size, len(image))
			}
			if !strings.HasSuffix(log.String(), "hello\r\n") {
				t.Errorf("log has no program output: %q", log.String())
			}
			if saved := strings.Contains(strings.Join(b.commands, "\n"), "fatwrite mmc 0:1 ${loadaddr} tinygo.elf"); saved != (tt.save != "") {
				t.Errorf("saved = %v, commands %q", saved, b.commands)
			}
		})
	}
}

func TestLoadable(t *testing.T) {
	var in bytes.Buffer
	h := elf.Header32{
		Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_ARM), Version: 1, Entry: 0x8000,
		Phoff: ehdrSize, Ehsize: ehdrSize, Phentsize: phdrSize, Phnum: 3,
	}
	copy(h.Ident[:], "\x7fELF\x01\x01\x01")
	binary.Write(&in, binary.LittleEndian, &h)
	for _, p := range []elf.Prog32{
		{Type: uint32(elf.PT_LOAD), Off: 1000, Vaddr: 0x8000, Paddr: 0x8000, Filesz: 5, Memsz: 5},
		{Type: uint32(elf.PT_GNU_STACK)},
		{Type: uint32(elf.PT_LOAD), Off: 2000, Vaddr: 0x9000, Paddr: 0xa000, Filesz: 4, Memsz: 64},
	} {
		binary.Write(&in, binary.LittleEndian, &p)
	}
	in.Write(make([]byte, 3000))
	copy(in.Bytes()[1000:], "text!")
	copy(in.Bytes()[2000:], "data")

	out, err := loadable(bytes.NewReader(in.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if f.Entry != 0x8000 || len(f.Progs) != 2 {
		t.Fatalf("got entry %#x and %d segments", f.Entry, len(f.Progs))
	}
	for i, want := range []struct {
		data         string
		paddr, memsz uint64
	}{{"text!", 0x8000, 5}, {"data", 0xa000, 64}} {
		p := f.Progs[i]
		data, _ := io.ReadAll(p.Open())
		if string(data) != want.data || p.Paddr != want.paddr || p.Memsz != want.memsz {
			t.Errorf("segment %d: got %q at %#x, size %d", i, data, p.Paddr, p.Memsz)
		}
	}
}
