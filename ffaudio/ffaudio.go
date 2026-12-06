// Package ffaudio decodes through FFmpeg's C libraries, loaded with
// purego as MyGo loads its own native libraries: no cgo, so the Windows
// cross-build stays pure Go. FFmpeg's demuxers seek through the seek
// tables the files carry, and its decoders run at C speed, which is what
// makes a jump land at once instead of decoding and dropping the window
// between a guess and the target.
//
// The format is registered before MyGo's own decoders (this package is
// imported first), so it wins where the libraries are there; without
// them, or for a file FFmpeg refuses, the pure-Go decoders take over.
package ffaudio

import (
	"io"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/audio"
)

// Fallback opens a reader with the pure-Go decoders, for a file FFmpeg
// refuses. The app sets it once the decoder packages are imported.
var Fallback func(io.ReadSeeker) (audio.Decoder, error)

// The struct offsets of FFmpeg 9 (libavformat 63, libavcodec 63,
// libavutil 61, libswresample 7), measured against its headers: purego
// reads C structs by hand, and the layout is the one thing that must
// match the library's major version.
const (
	fcNbStreams = 44
	fcStreams   = 48
	fcDuration  = 104

	stCodecpar = 16
	stDuration = 48
	stTimeBase = 32

	cpCodecType  = 0
	cpCodecID    = 4
	cpSampleRate = 152
	cpFormat     = 44
	cpChLayout   = 128

	ccSampleRate = 344
	ccSampleFmt  = 348
	ccChLayout   = 352

	frData       = 0
	frNbSamples  = 112
	frSampleRate = 180
	frFormat     = 116
	frChLayout   = 384
	frPts        = 136

	pktData        = 24
	pktSize        = 32
	pktStreamIndex = 36

	clOrder      = 0
	clNbChannels = 4
	clMask       = 8

	mediaAudio   = 1
	fmtFLT       = 3
	orderNative  = 1
	layoutStereo = 3
	timeBase     = 1000000
	errEOF       = -541478725
	errEAGAIN    = -11
)

var (
	libOnce sync.Once
	libOK   bool

	avformatAllocContext   func() uintptr
	avformatOpenInput      func(ctx *uintptr, url *byte, fmt, opts uintptr) int32
	avformatFindStreamInfo func(ctx uintptr, opts uintptr) int32
	avFindBestStream       func(ctx uintptr, typ, wanted, related int32, codecRet, flags uintptr) int32
	avformatSeekFile       func(ctx uintptr, stream int32, min, ts, max int64, flags int32) int32
	avformatCloseInput     func(ctx *uintptr)
	avReadFrame            func(ctx, pkt uintptr) int32
	avcodecFindDecoder     func(id int32) uintptr
	avcodecAllocContext3   func(codec uintptr) uintptr
	avcodecParametersToCtx func(ctx, par uintptr) int32
	avcodecOpen2           func(ctx, codec, opts uintptr) int32
	avcodecFreeContext     func(ctx *uintptr)
	avcodecSendPacket      func(ctx, pkt uintptr) int32
	avcodecReceiveFrame    func(ctx, frame uintptr) int32
	avcodecFlushBuffers    func(ctx uintptr)
	avPacketAlloc          func() uintptr
	avPacketFree           func(pkt *uintptr)
	avPacketUnref          func(pkt uintptr)
	avFrameAlloc           func() uintptr
	avFrameFree            func(frame *uintptr)
	avFrameUnref           func(frame uintptr)
	swrAllocSetOpts2       func(swr *uintptr, outLayout uintptr, outFmt, outRate int32, inLayout uintptr, inFmt, inRate int32, logOffset int32, logCtx uintptr) int32
	swrInit                func(swr uintptr) int32
	swrConvert             func(swr uintptr, out uintptr, outCount int32, in uintptr, inCount int32) int32
	swrFree                func(swr *uintptr)
)

// load tries the sonames the libraries carry, unversioned first (the
// development outputs) then the majors of FFmpeg 7 through 9.
func load() bool {
	libOnce.Do(func() { libOK = loadLibs() })
	return libOK
}

func loadLibs() bool {
	var err error
	pick := func(names []string) uintptr {
		for _, n := range names {
			var h uintptr
			h, err = loadLib(n)
			if err == nil {
				return h
			}
		}
		return 0
	}
	// Linux sonames and Windows dll names, in one list each.
	lf := pick([]string{"libavformat.so", "libavformat.so.63", "libavformat.so.62", "libavformat.so.61", "libavformat.so.60", "avformat-63.dll", "avformat-62.dll", "avformat-61.dll", "avformat-60.dll"})
	lc := pick([]string{"libavcodec.so", "libavcodec.so.63", "libavcodec.so.62", "libavcodec.so.61", "libavcodec.so.60", "avcodec-63.dll", "avcodec-62.dll", "avcodec-61.dll", "avcodec-60.dll"})
	lu := pick([]string{"libavutil.so", "libavutil.so.61", "libavutil.so.60", "libavutil.so.59", "libavutil.so.58", "avutil-61.dll", "avutil-60.dll", "avutil-59.dll", "avutil-58.dll"})
	ls := pick([]string{"libswresample.so", "libswresample.so.7", "libswresample.so.6", "libswresample.so.5", "libswresample.so.4", "swresample-7.dll", "swresample-6.dll", "swresample-5.dll", "swresample-4.dll"})
	if lf == 0 || lc == 0 || lu == 0 || ls == 0 {
		return false
	}
	err = nil
	reg := func(h uintptr, name string, fn any) {
		if err != nil {
			return
		}
		var addr uintptr
		addr, err = libSym(h, name)
		if err == nil {
			purego.RegisterFunc(fn, addr)
		}
	}
	reg(lf, "avformat_alloc_context", &avformatAllocContext)
	reg(lf, "avformat_open_input", &avformatOpenInput)
	reg(lf, "avformat_find_stream_info", &avformatFindStreamInfo)
	reg(lf, "av_find_best_stream", &avFindBestStream)
	reg(lf, "avformat_seek_file", &avformatSeekFile)
	reg(lf, "avformat_close_input", &avformatCloseInput)
	reg(lf, "av_read_frame", &avReadFrame)
	reg(lc, "avcodec_find_decoder", &avcodecFindDecoder)
	reg(lc, "avcodec_alloc_context3", &avcodecAllocContext3)
	reg(lc, "avcodec_parameters_to_context", &avcodecParametersToCtx)
	reg(lc, "avcodec_open2", &avcodecOpen2)
	reg(lc, "avcodec_free_context", &avcodecFreeContext)
	reg(lc, "avcodec_send_packet", &avcodecSendPacket)
	reg(lc, "avcodec_receive_frame", &avcodecReceiveFrame)
	reg(lc, "avcodec_flush_buffers", &avcodecFlushBuffers)
	reg(lc, "av_packet_alloc", &avPacketAlloc)
	reg(lc, "av_packet_free", &avPacketFree)
	reg(lc, "av_packet_unref", &avPacketUnref)
	reg(lc, "av_frame_alloc", &avFrameAlloc)
	reg(lc, "av_frame_free", &avFrameFree)
	reg(lc, "av_frame_unref", &avFrameUnref)
	reg(ls, "swr_alloc_set_opts2", &swrAllocSetOpts2)
	reg(ls, "swr_init", &swrInit)
	reg(ls, "swr_convert", &swrConvert)
	reg(ls, "swr_free", &swrFree)
	return err == nil
}

func init() {
	if load() {
		// Four wildcard bytes match any head, and this registration runs
		// before MyGo's decoders', so FFmpeg takes what it can open.
		audio.RegisterFormat("ffmpeg", "????", open)
	}
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// asPtr reinterprets a C address as a pointer without the uintptr-to-
// Pointer conversion vet rightly flags: the address goes through memory.
func asPtr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func i32(p uintptr, off int) int32 { return *(*int32)(unsafe.Add(asPtr(p), off)) }
func i64(p uintptr, off int) int64 { return *(*int64)(unsafe.Add(asPtr(p), off)) }
func ptr(p uintptr, off int) uintptr {
	return *(*uintptr)(unsafe.Add(asPtr(p), off))
}

func open(r io.ReadSeeker) (audio.Decoder, error) {
	named, ok := r.(interface{ Name() string })
	if !ok || !load() {
		return fallback(r)
	}
	d, err := openPath(named.Name())
	if err != nil {
		return fallback(r)
	}
	return d, nil
}

func fallback(r io.ReadSeeker) (audio.Decoder, error) {
	if Fallback != nil {
		return Fallback(r)
	}
	return nil, audio.ErrFormat
}

// decoder is one FFmpeg input: a demuxer, a decoder and a resampler to
// interleaved float32 stereo, the shape package audio reads.
type decoder struct {
	fc, cc, swr   uintptr
	pkt, frame    uintptr
	si            int32
	rate          int
	tbNum, tbDen  int32
	pend          []float32
	wantSkip      int64 // frames of the song the next decoded frame must reach
	flushed       bool
	closed        bool
	inFmt, inRate int32
	inNb          int32
	out           []float32
}

func openPath(path string) (*decoder, error) {
	fc := avformatAllocContext()
	if fc == 0 {
		return nil, audio.ErrFormat
	}
	if ret := avformatOpenInput(&fc, cstr(path), 0, 0); ret < 0 {
		return nil, audio.ErrFormat
	}
	if ret := avformatFindStreamInfo(fc, 0); ret < 0 {
		avformatCloseInput(&fc)
		return nil, audio.ErrFormat
	}
	si := avFindBestStream(fc, mediaAudio, -1, -1, 0, 0)
	if si < 0 {
		avformatCloseInput(&fc)
		return nil, audio.ErrFormat
	}
	streams := ptr(fc, fcStreams)
	st := ptr(streams, int(si)*8)
	par := ptr(st, stCodecpar)
	if i32(par, cpCodecType) != mediaAudio {
		avformatCloseInput(&fc)
		return nil, audio.ErrFormat
	}
	codec := avcodecFindDecoder(i32(par, cpCodecID))
	cc := avcodecAllocContext3(codec)
	if cc == 0 || avcodecParametersToCtx(cc, par) < 0 || avcodecOpen2(cc, codec, 0) < 0 {
		if cc != 0 {
			avcodecFreeContext(&cc)
		}
		avformatCloseInput(&fc)
		return nil, audio.ErrFormat
	}
	tb := st + stTimeBase
	d := &decoder{
		fc: fc, cc: cc, si: si,
		rate:  int(i32(par, cpSampleRate)),
		tbNum: i32(tb, 0), tbDen: i32(tb, 4),
		pkt: avPacketAlloc(), frame: avFrameAlloc(),
		wantSkip: -1,
	}
	if d.rate <= 0 {
		d.Close()
		return nil, audio.ErrFormat
	}
	return d, nil
}

func (d *decoder) SampleRate() int { return d.rate }
func (d *decoder) Channels() int   { return 2 }

func (d *decoder) Len() int64 {
	if us := i64(d.fc, fcDuration); us > 0 {
		return us * int64(d.rate) / timeBase
	}
	streams := ptr(d.fc, fcStreams)
	st := ptr(streams, int(d.si)*8)
	if n := i64(st, stDuration); n > 0 && d.tbDen > 0 {
		return n * int64(d.rate) * int64(d.tbNum) / int64(d.tbDen)
	}
	return -1
}

func (d *decoder) SetPosition(frame int64) error {
	if d.closed {
		return nil
	}
	// With a stream index, the timestamps are in that stream's time base,
	// not in AV_TIME_BASE: frames of sound become its ticks.
	ts := frame
	if d.tbNum > 0 && d.tbDen > 0 {
		ts = frame * int64(d.tbDen) / (int64(d.tbNum) * int64(d.rate))
	}
	if ret := avformatSeekFile(d.fc, d.si, math.MinInt64, ts, ts, 0); ret < 0 {
		return audio.ErrFormat
	}
	avcodecFlushBuffers(d.cc)
	d.pend = d.pend[:0]
	d.flushed = false
	d.wantSkip = frame
	return nil
}

// Read decodes into buf, interleaved stereo float32, dropping what a seek
// landed before the frame asked for.
func (d *decoder) Read(buf []float32) (int, error) {
	if d.closed {
		return 0, io.EOF
	}
	n := 0
	for n < len(buf) {
		if len(d.pend) == 0 {
			if err := d.more(); err != nil {
				return n, err
			}
			continue
		}
		c := copy(buf[n:], d.pend)
		d.pend = d.pend[c:]
		n += c
	}
	return n, nil
}

// more decodes one frame into pend.
func (d *decoder) more() error {
	for {
		ret := avcodecReceiveFrame(d.cc, d.frame)
		if ret == 0 {
			d.convert()
			avFrameUnref(d.frame)
			if len(d.pend) > 0 {
				return nil
			}
			continue
		}
		if ret == errEOF {
			return io.EOF
		}
		if ret != errEAGAIN {
			return audio.ErrFormat
		}
		if d.flushed {
			return io.EOF
		}
		pr := avReadFrame(d.fc, d.pkt)
		if pr == errEOF {
			avcodecSendPacket(d.cc, 0)
			d.flushed = true
			continue
		}
		if pr < 0 {
			return audio.ErrFormat
		}
		if i32(d.pkt, pktStreamIndex) == d.si {
			avcodecSendPacket(d.cc, d.pkt)
		}
		avPacketUnref(d.pkt)
	}
}

// convert resamples the frame to stereo float32 at its own rate, dropping
// the samples a seek landed before its target.
func (d *decoder) convert() {
	nb := i32(d.frame, frNbSamples)
	if nb <= 0 {
		return
	}
	rate := i32(d.frame, frSampleRate)
	format := i32(d.frame, frFormat)
	layout := d.frame + frChLayout
	if d.swr == 0 || format != d.inFmt || rate != d.inRate || i32(layout, clNbChannels) != d.inNb {
		if d.swr != 0 {
			swrFree(&d.swr)
		}
		out := layout
		// A native stereo mask of our own, whatever the frame carries.
		stereo := struct {
			order int32
			nb    int32
			mask  uint64
		}{orderNative, 2, layoutStereo}
		out = uintptr(unsafe.Pointer(&stereo))
		if ret := swrAllocSetOpts2(&d.swr, out, fmtFLT, rate, layout, format, rate, 0, 0); ret < 0 || swrInit(d.swr) < 0 {
			d.swr = 0
			return
		}
		d.inFmt, d.inRate, d.inNb = format, rate, i32(layout, clNbChannels)
	}
	need := int(nb) * 2
	if cap(d.out) < need {
		d.out = make([]float32, need)
	}
	out := d.out[:need]
	// swr_convert takes arrays of channel pointers: packed float has one.
	outPtrs := [1]uintptr{uintptr(unsafe.Pointer(&out[0]))}
	got := swrConvert(d.swr, uintptr(unsafe.Pointer(&outPtrs[0])), nb, d.frame+frData, nb)
	if got <= 0 {
		return
	}
	samples := out[:int(got)*2]
	if d.wantSkip >= 0 {
		pts := i64(d.frame, frPts)
		at := int64(0)
		if pts >= 0 && d.tbDen > 0 {
			at = pts * int64(d.rate) * int64(d.tbNum) / int64(d.tbDen)
		}
		drop := d.wantSkip - at
		d.wantSkip = -1
		if drop > 0 {
			if drop*2 >= int64(len(samples)) {
				return
			}
			samples = samples[drop*2:]
		}
	}
	d.pend = append(d.pend, samples...)
}

func (d *decoder) Close() {
	if d.closed {
		return
	}
	d.closed = true
	if d.swr != 0 {
		swrFree(&d.swr)
	}
	if d.frame != 0 {
		avFrameFree(&d.frame)
	}
	if d.pkt != 0 {
		avPacketFree(&d.pkt)
	}
	if d.cc != 0 {
		avcodecFreeContext(&d.cc)
	}
	if d.fc != 0 {
		avformatCloseInput(&d.fc)
	}
}
