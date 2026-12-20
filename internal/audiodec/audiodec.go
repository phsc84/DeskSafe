// Package audiodec decodes MP3 and FLAC audio with DeskSafe's WASM forks of
// mpg123 and libFLAC (SPEC-audio RG-7 to RG-9). The modules see only the
// audio, never the tags: Go passes the audio region of an MP3, and "fLaC",
// STREAMINFO and the audio frames of a FLAC. They read it through the host
// function env.ds_read, have no file system and at most 32 MB of memory.
package audiodec

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/tetratelabs/wazero/api"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/wasmrt"
	"github.com/phsc84/desksafe/third_party/libflac"
	"github.com/phsc84/desksafe/third_party/mpg123"
)

// abiVersion is the shim ABI this package speaks (RG-9).
const abiVersion = 1

// memoryLimit is the most memory one decoder instance may use (RG-9).
const memoryLimit = 32 << 20

// MD5 is what libFLAC found when it compared the decoded audio with the MD5
// in STREAMINFO (RG-8).
type MD5 int32

const (
	MD5OK       MD5 = 0
	MD5Mismatch MD5 = 1
	MD5None     MD5 = 2 // no MD5 in the file (all zeros), or MP3
)

// Info describes a stream, as the decoder reports it after opening.
type Info struct {
	SampleRate    int
	Channels      int
	BitsPerSample int   // 0 for MP3
	HasMD5        bool  // FLAC with an MD5 in STREAMINFO
	Samples       int64 // per channel; 0 when unknown
}

// Result is what a whole decode found.
type Result struct {
	Info    Info
	Frames  int64 // samples per channel decoded
	MD5     MD5
	Damaged int // FLAC frames libFLAC reported as damaged (lost sync, CRC); mpg123 reports none
}

// ErrDecode wraps the decoder's message when a file can't be decoded.
var ErrDecode = errors.New("can't be decoded")

// stream is the input of one decode; ds_read finds it in the context of
// the call into the module.
type stream struct {
	ctx context.Context
	r   io.Reader
}

type streamKey struct{}

// dsRead is env.ds_read: it copies up to n bytes of the stream into the
// module's memory at ptr. It returns 0 at the end and −1 on a read error or
// when the decode was cancelled, which ends it within one call (RG-9).
func dsRead(ctx context.Context, m api.Module, ptr, n uint32) int32 {
	st, _ := ctx.Value(streamKey{}).(*stream)
	if st == nil || st.ctx.Err() != nil {
		return -1
	}
	buf, ok := m.Memory().Read(ptr, n) // a view of the module's memory
	if !ok {
		return -1
	}
	k, err := st.r.Read(buf)
	switch {
	case k > 0:
		return int32(k)
	case errors.Is(err, io.EOF):
		return 0
	case err == nil:
		k, err = io.ReadAtLeast(st.r, buf, 1)
		if k > 0 {
			return int32(k)
		}
		if errors.Is(err, io.EOF) {
			return 0
		}
	}
	return -1
}

func newModule(name string, wasm []byte) *wasmrt.Module {
	return wasmrt.New(name, wasm, wasmrt.Options{
		MemoryLimit:     memoryLimit,
		Uninterruptible: true, // a cancel reaches the module at its next ds_read
		HostFunctions:   []wasmrt.HostFunction{{Name: "ds_read", Fn: dsRead}},
	})
}

var (
	flacModule = newModule("libFLAC", libflac.Wasm)
	mp3Module  = newModule("mpg123", mpg123.Wasm)
)

// Compile compiles both modules now, so that the first file of a run
// doesn't wait for it.
func Compile() error {
	if err := flacModule.Compile(); err != nil {
		return err
	}
	return mp3Module.Compile()
}

// Input returns what the decoder of f's format gets to read (RG-9).
func Input(src io.ReaderAt, f *audiotag.File) (io.Reader, error) {
	audio := io.NewSectionReader(src, f.AudioStart, f.AudioEnd-f.AudioStart)
	switch f.Format {
	case audiotag.MP3:
		return audio, nil
	case audiotag.FLAC:
		for _, b := range f.Blocks {
			if b.Type == audiotag.BlockStreamInfo {
				head := []byte("fLaC")
				n := len(b.Data)
				head = append(head, 0x80|audiotag.BlockStreamInfo, byte(n>>16), byte(n>>8), byte(n))
				head = append(head, b.Data...)
				return io.MultiReader(bytes.NewReader(head), audio), nil
			}
		}
		return nil, fmt.Errorf("%w: no STREAMINFO", ErrDecode)
	}
	return nil, fmt.Errorf("%w: unknown format", ErrDecode)
}

// Decode decodes the audio of file f, read from src, and calls block for
// each decoded block: interleaved float32 samples, nominally in [−1, 1]
// (MP3 may exceed it). The slice is reused; block must not keep it. An
// error from block ends the decode and is returned. A file that can't be
// decoded returns an error wrapping ErrDecode with the decoder's message; a
// cancel returns ctx.Err(). An MD5 mismatch is not an error: see
// Result.MD5.
func Decode(ctx context.Context, src io.ReaderAt, f *audiotag.File, block func(info Info, samples []float32) error) (Result, error) {
	in, err := Input(src, f)
	if err != nil {
		return Result{}, err
	}
	mod := mp3Module
	if f.Format == audiotag.FLAC {
		mod = flacModule
	}
	return decode(ctx, mod, in, block)
}

func decode(ctx context.Context, mod *wasmrt.Module, in io.Reader, block func(Info, []float32) error) (Result, error) {
	var res Result
	inst, err := mod.Instantiate(ctx)
	if err != nil {
		return res, err
	}
	defer inst.Close(context.Background()) //nolint:errcheck
	cctx := context.WithValue(ctx, streamKey{}, &stream{ctx: ctx, r: in})
	call := func(name string) (int32, error) {
		fn := inst.ExportedFunction(name)
		if fn == nil {
			return 0, fmt.Errorf("%w: the module has no %s", ErrDecode, name)
		}
		r, err := fn.Call(cctx)
		if err != nil {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			return 0, fmt.Errorf("the decoder failed: %w", err) // a trap (TP-8)
		}
		return int32(r[0]), nil
	}
	fail := func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := "unknown error"
		if p, err := call("ds_error"); err == nil {
			msg = cString(inst.Memory(), uint32(p))
		}
		return fmt.Errorf("%w: %s", ErrDecode, msg)
	}

	if v, err := call("ds_abi_version"); err != nil {
		return res, err
	} else if v != abiVersion {
		return res, fmt.Errorf("%w: the module speaks ABI %d, not %d", ErrDecode, v, abiVersion)
	}
	if rc, err := call("ds_open"); err != nil {
		return res, err
	} else if rc != 0 {
		return res, fail()
	}
	p, err := call("ds_info")
	if err != nil {
		return res, err
	}
	raw, ok := inst.Memory().Read(uint32(p), 24)
	if !ok {
		return res, fmt.Errorf("%w: bad info pointer", ErrDecode)
	}
	le := binary.LittleEndian
	res.Info = Info{
		SampleRate:    int(int32(le.Uint32(raw))),
		Channels:      int(int32(le.Uint32(raw[4:]))),
		BitsPerSample: int(int32(le.Uint32(raw[8:]))),
		HasMD5:        le.Uint32(raw[12:]) != 0,
		Samples:       int64(le.Uint64(raw[16:])),
	}
	if res.Info.Channels < 1 || res.Info.Channels > 8 || res.Info.SampleRate < 1 {
		return res, fmt.Errorf("%w: %d channels at %d Hz", ErrDecode, res.Info.Channels, res.Info.SampleRate)
	}
	bp, err := call("ds_buffer")
	if err != nil {
		return res, err
	}
	var samples []float32
	for {
		n, err := call("ds_decode")
		if err != nil {
			return res, err
		}
		if n < 0 {
			return res, fail()
		}
		if n == 0 {
			break
		}
		count := int(n) * res.Info.Channels
		raw, ok := inst.Memory().Read(uint32(bp), uint32(count*4))
		if !ok {
			return res, fmt.Errorf("%w: block outside the module's memory", ErrDecode)
		}
		samples = samples[:0]
		for i := 0; i < len(raw); i += 4 {
			samples = append(samples, math.Float32frombits(le.Uint32(raw[i:])))
		}
		res.Frames += int64(n)
		if err := block(res.Info, samples); err != nil {
			return res, err
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
	}
	damaged, err := call("ds_errors")
	if err != nil {
		return res, err
	}
	res.Damaged = int(damaged)
	md5, err := call("ds_close")
	if err != nil {
		return res, err
	}
	res.MD5 = MD5(md5)
	return res, nil
}

// cString reads a NUL-terminated string of at most 256 bytes.
func cString(mem api.Memory, p uint32) string {
	size := mem.Size()
	if p >= size {
		return ""
	}
	b, _ := mem.Read(p, min(256, size-p))
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
