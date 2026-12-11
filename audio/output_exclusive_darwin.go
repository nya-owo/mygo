package audio

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Exclusive mode on macOS (SetExclusive): the default output in hog mode,
// this process alone playing through it, at the rate asked for where the
// device takes it (its nominal rate, set for each track), in the physical
// format of the most bits it takes at that rate. The audio queue plays at
// the device's rate in floats, which the HAL hands the device in its own
// format, nothing mixed in: a sample of 24 bits or fewer, at volume 1,
// reaches it as decoded. What the device was set to is set back when the
// output gives it up.

const (
	kAudioObjectSystemObject = 1

	kAudioObjectPropertyScopeGlobal = 0x676C6F62 // 'glob'
	kAudioObjectPropertyScopeOutput = 0x6F757470 // 'outp'

	kAudioHardwarePropertyDefaultOutputDevice       = 0x644F7574 // 'dOut'
	kAudioDevicePropertyHogMode                     = 0x6F696E6B // 'oink'
	kAudioDevicePropertyNominalSampleRate           = 0x6E737274 // 'nsrt'
	kAudioDevicePropertyAvailableNominalSampleRates = 0x6E737223 // 'nsr#'
	kAudioDevicePropertyStreams                     = 0x73746D23 // 'stm#'
	kAudioStreamPropertyPhysicalFormat              = 0x70667420 // 'pft '
	kAudioStreamPropertyAvailablePhysicalFormats    = 0x70667423 // 'pft#'

	kAudioDevicePermissionsError = 0x21686F67 // '!hog'

	kAudioFormatFlagIsNonMixable = 1 << 6

	// settleTime is how long a device is given to take a rate or format
	// set: it changes them in its own time.
	settleTime = 2 * time.Second
	// keepTime is how long a device given up for the output to open again
	// at once, as at another rate, stays the output's: it is given back
	// after it if nothing opens it.
	keepTime = 2 * time.Second
)

type propAddr struct{ selector, scope, element uint32 }

type audioValueRange struct{ min, max float64 }

type audioStreamRangedDescription struct {
	format    audioStreamBasicDescription
	rateRange audioValueRange
}

var (
	halLoad sync.Once
	halErr  error

	audioObjectGetPropertyData     func(obj uint32, addr *propAddr, qualSize uint32, qual uintptr, size *uint32, data unsafe.Pointer) int32
	audioObjectGetPropertyDataSize func(obj uint32, addr *propAddr, qualSize uint32, qual uintptr, size *uint32) int32
	audioObjectSetPropertyData     func(obj uint32, addr *propAddr, qualSize uint32, qual uintptr, size uint32, data unsafe.Pointer) int32
)

// loadHAL loads the Core Audio HAL, which iOS has none of.
func loadHAL() error {
	halLoad.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			halErr = err
			return
		}
		for name, fn := range map[string]any{
			"AudioObjectGetPropertyData":     &audioObjectGetPropertyData,
			"AudioObjectGetPropertyDataSize": &audioObjectGetPropertyDataSize,
			"AudioObjectSetPropertyData":     &audioObjectSetPropertyData,
		} {
			if _, err := purego.Dlsym(lib, name); err != nil {
				halErr = err
				return
			}
			purego.RegisterLibFunc(fn, lib, name)
		}
	})
	return halErr
}

func getProp[T any](obj, selector, scope uint32, v *T) int32 {
	size := uint32(unsafe.Sizeof(*v))
	return audioObjectGetPropertyData(obj, &propAddr{selector, scope, 0}, 0, 0, &size, unsafe.Pointer(v))
}

func setProp[T any](obj, selector, scope uint32, v *T) int32 {
	return audioObjectSetPropertyData(obj, &propAddr{selector, scope, 0}, 0, 0, uint32(unsafe.Sizeof(*v)), unsafe.Pointer(v))
}

func getList[T any](obj, selector, scope uint32) []T {
	addr := propAddr{selector, scope, 0}
	var size uint32
	if audioObjectGetPropertyDataSize(obj, &addr, 0, 0, &size) != 0 {
		return nil
	}
	var zero T
	n := int(size / uint32(unsafe.Sizeof(zero)))
	if n == 0 {
		return nil
	}
	l := make([]T, n)
	if audioObjectGetPropertyData(obj, &addr, 0, 0, &size, unsafe.Pointer(&l[0])) != 0 {
		return nil
	}
	return l[:int(size/uint32(unsafe.Sizeof(zero)))]
}

func osStatus(what string, st int32) error {
	return fmt.Errorf("audio: %s failed (OSStatus %d)", what, st)
}

// defaultOutput returns the system's default output device, or 0.
func defaultOutput() uint32 {
	if loadHAL() != nil {
		return 0
	}
	var dev uint32
	if getProp(kAudioObjectSystemObject, kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, &dev) != 0 {
		return 0
	}
	return dev
}

// nominalRate returns the rate dev plays at, or 0.
func nominalRate(dev uint32) float64 {
	var r float64
	if getProp(dev, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, &r) != 0 {
		return 0
	}
	return r
}

// outputStream returns the first output stream of dev, or 0.
func outputStream(dev uint32) uint32 {
	if s := getList[uint32](dev, kAudioDevicePropertyStreams, kAudioObjectPropertyScopeOutput); len(s) > 0 {
		return s[0]
	}
	return 0
}

// physicalFormat returns the format stream hands its device, and whether it
// said.
func physicalFormat(stream uint32) (audioStreamBasicDescription, bool) {
	var f audioStreamBasicDescription
	if stream == 0 || getProp(stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, &f) != 0 {
		return f, false
	}
	return f, true
}

// formatOf says what a device plays in, at rate.
func formatOf(rate int, f audioStreamBasicDescription) Format {
	return Format{Rate: rate, Bits: int(f.bitsPerChannel), Float: f.formatFlags&kAudioFormatFlagIsFloat != 0, Channels: int(f.channelsPerFrame)}
}

// sharedFormat says what dev plays in for every app, as the system set it.
func sharedFormat(dev uint32) Format {
	f := Format{Rate: sampleRate, Bits: 32, Float: true, Channels: channels}
	if dev == 0 {
		return f
	}
	if r := nominalRate(dev); r > 0 {
		f.Rate = int(r + 0.5)
	}
	if p, ok := physicalFormat(outputStream(dev)); ok && p.bitsPerChannel > 0 {
		f = formatOf(f.Rate, p)
	}
	return f
}

func inRanges(ranges []audioValueRange, rate int) bool {
	for _, r := range ranges {
		if float64(rate) >= r.min-0.5 && float64(rate) <= r.max+0.5 {
			return true
		}
	}
	return false
}

// A hog is an output device the process has to itself, with what it was
// set to before, to set back when it gives it up.
type hog struct {
	dev    uint32
	rate   float64 // its nominal rate before, 0 if unchanged
	stream uint32
	format audioStreamBasicDescription // its stream's physical format before
	reset  bool                        // whether format is to be set back
}

var (
	keptMu    sync.Mutex
	kept      *hog        // given up for the output to open again at once
	keptTimer *time.Timer // gives kept back if nothing does
	openRates []audioValueRange
)

func init() {
	rateRefused = func(rate int) bool {
		keptMu.Lock()
		defer keptMu.Unlock()
		return openRates != nil && !inRanges(openRates, rate)
	}
}

// keep holds h for the output opening again: it keeps the device, at the
// rate it plays, for keepTime.
func keep(h *hog) {
	keptMu.Lock()
	defer keptMu.Unlock()
	if kept != nil && kept != h {
		kept.giveBack()
	}
	kept = h
	if keptTimer != nil {
		keptTimer.Stop()
	}
	keptTimer = time.AfterFunc(keepTime, func() {
		keptMu.Lock()
		defer keptMu.Unlock()
		if kept == h {
			kept = nil
			h.giveBack()
		}
	})
}

// takeKept returns the device kept, if it is dev, giving it back
// otherwise.
func takeKept(dev uint32) *hog {
	keptMu.Lock()
	defer keptMu.Unlock()
	h := kept
	kept = nil
	if keptTimer != nil {
		keptTimer.Stop()
	}
	if h != nil && (h.dev != dev || dev == 0) {
		h.giveBack()
		return nil
	}
	return h
}

func setOpenRates(r []audioValueRange) {
	keptMu.Lock()
	defer keptMu.Unlock()
	openRates = r
}

// settle waits until done says the device took what was set, or settleTime
// passes.
func settle(done func() bool) bool {
	for deadline := time.Now().Add(settleTime); ; time.Sleep(10 * time.Millisecond) {
		if done() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// takeDevice takes dev to the process alone at rate, or the nearest it
// takes, and returns it with the format it plays in, or why not.
func takeDevice(dev uint32, rate int) (*hog, Format, error) {
	h := takeKept(dev)
	if dev == 0 {
		return nil, Format{}, errNoExclusive
	}
	if h == nil {
		pid := int32(syscall.Getpid())
		owner := int32(-1)
		if st := getProp(dev, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, &owner); st != 0 {
			return nil, Format{}, osStatus("reading hog mode", st)
		}
		if owner != -1 && owner != pid {
			return nil, Format{}, ErrDeviceInUse
		}
		if owner != pid {
			// Setting it takes it where no process has it.
			v := pid
			if st := setProp(dev, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, &v); st != 0 {
				if uint32(st) == kAudioDevicePermissionsError {
					return nil, Format{}, ErrExclusiveNotAllowed
				}
				return nil, Format{}, osStatus("setting hog mode", st)
			}
			if v != pid {
				return nil, Format{}, ErrDeviceInUse
			}
		}
		h = &hog{dev: dev, stream: outputStream(dev)}
	}
	f, err := h.play(rate)
	if err != nil {
		h.giveBack()
		return nil, Format{}, err
	}
	return h, f, nil
}

// play sets the device to rate, or the nearest it takes, in the format of
// the most bits it takes there.
func (h *hog) play(rate int) (Format, error) {
	ranges := getList[audioValueRange](h.dev, kAudioDevicePropertyAvailableNominalSampleRates, kAudioObjectPropertyScopeGlobal)
	cur := nominalRate(h.dev)
	r := 0
	for _, c := range candidateRates(rate, int(cur+0.5)) {
		if inRanges(ranges, c) {
			r = c
			break
		}
	}
	if r == 0 {
		return Format{}, ErrNoExclusiveFormat
	}
	setOpenRates(ranges)
	if int(cur+0.5) != r {
		if h.rate == 0 {
			h.rate = cur
		}
		v := float64(r)
		if st := setProp(h.dev, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, &v); st != 0 {
			return Format{}, osStatus("setting the sample rate", st)
		}
		if !settle(func() bool { return int(nominalRate(h.dev)+0.5) == r }) {
			return Format{}, fmt.Errorf("audio: the output did not change to %d Hz", r)
		}
	}
	p := h.deepest(r)
	if p.bitsPerChannel == 0 {
		// The stream says nothing of its format: what the queue plays.
		return Format{Rate: r, Bits: 32, Float: true, Channels: channels, Exclusive: true}, nil
	}
	f := formatOf(r, p)
	f.Exclusive = true
	return f, nil
}

// deepest sets the stream to the format of the most bits it takes at rate,
// integers before floats, in the channels it has, and returns the format
// it hands the device then.
func (h *hog) deepest(rate int) audioStreamBasicDescription {
	cur, ok := physicalFormat(h.stream)
	if !ok {
		return cur
	}
	best := cur
	for _, a := range getList[audioStreamRangedDescription](h.stream, kAudioStreamPropertyAvailablePhysicalFormats, kAudioObjectPropertyScopeGlobal) {
		f := a.format
		if f.formatID != kAudioFormatLinearPCM || f.formatFlags&kAudioFormatFlagIsNonMixable != 0 ||
			f.channelsPerFrame != cur.channelsPerFrame ||
			float64(rate) < a.rateRange.min-0.5 || float64(rate) > a.rateRange.max+0.5 {
			continue
		}
		deeper := f.bitsPerChannel > best.bitsPerChannel
		integer := f.bitsPerChannel == best.bitsPerChannel &&
			f.formatFlags&kAudioFormatFlagIsFloat == 0 && best.formatFlags&kAudioFormatFlagIsFloat != 0
		if deeper || integer {
			best = f
		}
	}
	best.sampleRate = float64(rate)
	if best.bitsPerChannel == cur.bitsPerChannel && best.formatFlags == cur.formatFlags {
		return cur
	}
	if !h.reset {
		h.format, h.reset = cur, true
		if h.rate > 0 {
			// As it was before the rate changed too.
			h.format.sampleRate = h.rate
		}
	}
	if setProp(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, &best) != 0 {
		return cur
	}
	settle(func() bool {
		f, ok := physicalFormat(h.stream)
		return ok && f.bitsPerChannel == best.bitsPerChannel && f.formatFlags == best.formatFlags
	})
	f, _ := physicalFormat(h.stream)
	return f
}

// giveBack sets the device back as it was and lets other apps play
// through it. It takes no lock: keep and takeKept call it holding keptMu.
func (h *hog) giveBack() {
	if h.reset {
		f := h.format
		setProp(h.stream, kAudioStreamPropertyPhysicalFormat, kAudioObjectPropertyScopeGlobal, &f)
	}
	if h.rate > 0 {
		r := h.rate
		setProp(h.dev, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, &r)
	}
	pid := int32(syscall.Getpid())
	owner := int32(-1)
	if getProp(h.dev, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, &owner) == 0 && owner == pid {
		// Setting it gives it up where the process has it.
		setProp(h.dev, kAudioDevicePropertyHogMode, kAudioObjectPropertyScopeGlobal, &owner)
	}
}
