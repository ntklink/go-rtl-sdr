// Package rtlsdr provides Go bindings for the rtl-sdr library
// (https://github.com/osmocom/rtl-sdr), allowing you to turn your
// Realtek RTL2832 based DVB dongle into a Software Defined Radio receiver.
package rtlsdr

/*
#cgo pkg-config: librtlsdr libusb-1.0
#include <stdlib.h>
#include <string.h>
#include <rtl-sdr.h>

// The following declarations allow us to use the async callback trampoline
// from Go code. The trampoline is a C function that forwards to an
// exported Go function.

// goRtlsdrAsyncCallback is implemented in Go (see rtlsdr_async.go) and
// is exported for C to call.
extern void goRtlsdrAsyncCallback(unsigned char *buf, unsigned int len, void *ctx);

// async_trampoline is the C function pointer we pass to rtlsdr_read_async.
// It simply forwards to the Go callback.
static void async_trampoline(unsigned char *buf, uint32_t len, void *ctx) {
	goRtlsdrAsyncCallback(buf, (unsigned int)len, ctx);
}

// get_async_trampoline returns the trampoline as the correct function pointer
// type, avoiding CGO function-pointer cast issues.
static rtlsdr_read_async_cb_t get_async_trampoline(void) {
	return async_trampoline;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// TunerType represents the tuner type of an RTL-SDR device.
type TunerType int

// Tuner types supported by rtl-sdr.
const (
	TunerUnknown TunerType = C.RTLSDR_TUNER_UNKNOWN
	TunerE4000   TunerType = C.RTLSDR_TUNER_E4000
	TunerFC0012  TunerType = C.RTLSDR_TUNER_FC0012
	TunerFC0013  TunerType = C.RTLSDR_TUNER_FC0013
	TunerFC2580  TunerType = C.RTLSDR_TUNER_FC2580
	TunerR820T   TunerType = C.RTLSDR_TUNER_R820T
	TunerR828D   TunerType = C.RTLSDR_TUNER_R828D
)

// String returns the human-readable name of the tuner type.
func (t TunerType) String() string {
	switch t {
	case TunerE4000:
		return "E4000"
	case TunerFC0012:
		return "FC0012"
	case TunerFC0013:
		return "FC0013"
	case TunerFC2580:
		return "FC2580"
	case TunerR820T:
		return "R820T"
	case TunerR828D:
		return "R828D"
	case TunerUnknown:
		return "Unknown"
	default:
		return fmt.Sprintf("Unknown(%d)", int(t))
	}
}

// DirectSamplingMode controls the direct sampling mode of the RTL2832.
type DirectSamplingMode int

// Direct sampling modes.
const (
	DirectSamplingDisabled DirectSamplingMode = 0 // Disabled
	DirectSamplingI        DirectSamplingMode = 1 // I-ADC input enabled
	DirectSamplingQ        DirectSamplingMode = 2 // Q-ADC input enabled
)

// Device represents an open RTL-SDR device handle.
type Device struct {
	handle *C.rtlsdr_dev_t
}

// USBStrings holds the USB descriptor strings of a device.
type USBStrings struct {
	Manufacturer string
	Product      string
	Serial       string
}

// XtalFreq holds the crystal oscillator frequencies for the RTL2832 and tuner.
type XtalFreq struct {
	RTLFreq   uint32 // frequency used to clock the RTL2832 in Hz
	TunerFreq uint32 // frequency used to clock the tuner IC in Hz
}

// ---------------------------------------------------------------------------
// Error helpers
// ---------------------------------------------------------------------------

// cError converts a negative C return value to a Go error.
func cError(prefix string, ret C.int) error {
	if ret >= 0 {
		return nil
	}
	return fmt.Errorf("%s: %s (code %d)", prefix, cErrnoString(ret), int(ret))
}

// cErrnoString maps common negative errno values to a human-readable string.
func cErrnoString(ret C.int) string {
	switch int(ret) {
	case -1:
		return "device handle is invalid"
	case -2:
		return "EEPROM size exceeded or already running"
	case -3:
		return "no EEPROM found"
	case -22:
		return "invalid argument (EINVAL)"
	case -12:
		return "out of memory (ENOMEM)"
	case -110:
		return "operation timed out"
	default:
		return "unknown error"
	}
}

// ---------------------------------------------------------------------------
// Device enumeration (static functions, no device handle needed)
// ---------------------------------------------------------------------------

// GetDeviceCount returns the number of available RTL-SDR devices.
func GetDeviceCount() int {
	return int(C.rtlsdr_get_device_count())
}

// GetDeviceName returns the name of the device at the given index.
func GetDeviceName(index int) string {
	cname := C.rtlsdr_get_device_name(C.uint32_t(index))
	if cname == nil {
		return ""
	}
	return C.GoString(cname)
}

// GetDeviceUSBStrings returns the USB descriptor strings (manufacturer,
// product, serial) for the device at the given index. Any of the returned
// strings may be empty if the device does not provide them.
func GetDeviceUSBStrings(index int) (USBStrings, error) {
	var manufact, product, serial [256]byte
	ret := C.rtlsdr_get_device_usb_strings(
		C.uint32_t(index),
		(*C.char)(unsafe.Pointer(&manufact[0])),
		(*C.char)(unsafe.Pointer(&product[0])),
		(*C.char)(unsafe.Pointer(&serial[0])),
	)
	if ret != 0 {
		return USBStrings{}, fmt.Errorf("rtlsdr_get_device_usb_strings: failed (code %d)", int(ret))
	}
	return USBStrings{
		Manufacturer: cStrFromBuf(manufact[:]),
		Product:      cStrFromBuf(product[:]),
		Serial:       cStrFromBuf(serial[:]),
	}, nil
}

// GetIndexBySerial returns the device index for the device matching the
// given serial string.
//
// Returns an error if no device matches or no devices are found.
func GetIndexBySerial(serial string) (int, error) {
	cserial := C.CString(serial)
	defer C.free(unsafe.Pointer(cserial))
	ret := C.rtlsdr_get_index_by_serial(cserial)
	if ret >= 0 {
		return int(ret), nil
	}
	switch int(ret) {
	case -1:
		return -1, errors.New("serial is NULL")
	case -2:
		return -1, errors.New("no devices found")
	case -3:
		return -1, fmt.Errorf("no device found with serial %q", serial)
	default:
		return -1, fmt.Errorf("rtlsdr_get_index_by_serial: error code %d", int(ret))
	}
}

// cStrFromBuf converts a NUL-terminated byte buffer to a Go string.
func cStrFromBuf(b []byte) string {
	for i, v := range b {
		if v == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Open / Close
// ---------------------------------------------------------------------------

// Open opens the RTL-SDR device at the given index.
func Open(index int) (*Device, error) {
	var dev *C.rtlsdr_dev_t
	ret := C.rtlsdr_open(&dev, C.uint32_t(index))
	if ret != 0 {
		return nil, fmt.Errorf("rtlsdr_open: %s (code %d)", cErrnoString(ret), int(ret))
	}
	return &Device{handle: dev}, nil
}

// Close closes the device and releases all resources.
func (d *Device) Close() error {
	if d.handle == nil {
		return errors.New("device already closed or not opened")
	}
	ret := C.rtlsdr_close(d.handle)
	d.handle = nil
	if ret != 0 {
		return fmt.Errorf("rtlsdr_close: %s (code %d)", cErrnoString(ret), int(ret))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Crystal oscillator
// ---------------------------------------------------------------------------

// SetXtalFreq sets the crystal oscillator frequencies used for the RTL2832
// and the tuner IC. Usually both ICs use the same clock.
//
// NOTE: Call this function only if you fully understand the implications.
func (d *Device) SetXtalFreq(rtl_freq, tuner_freq uint32) error {
	ret := C.rtlsdr_set_xtal_freq(d.handle, C.uint32_t(rtl_freq), C.uint32_t(tuner_freq))
	return cError("rtlsdr_set_xtal_freq", ret)
}

// GetXtalFreq returns the crystal oscillator frequencies used for the
// RTL2832 and the tuner IC.
func (d *Device) GetXtalFreq() (XtalFreq, error) {
	var rtl_freq, tuner_freq C.uint32_t
	ret := C.rtlsdr_get_xtal_freq(d.handle, &rtl_freq, &tuner_freq)
	if ret != 0 {
		return XtalFreq{}, cError("rtlsdr_get_xtal_freq", ret)
	}
	return XtalFreq{
		RTLFreq:   uint32(rtl_freq),
		TunerFreq: uint32(tuner_freq),
	}, nil
}

// ---------------------------------------------------------------------------
// USB strings
// ---------------------------------------------------------------------------

// GetUSBStrings returns the USB descriptor strings (manufacturer, product,
// serial) for the open device.
func (d *Device) GetUSBStrings() (USBStrings, error) {
	var manufact, product, serial [256]byte
	ret := C.rtlsdr_get_usb_strings(
		d.handle,
		(*C.char)(unsafe.Pointer(&manufact[0])),
		(*C.char)(unsafe.Pointer(&product[0])),
		(*C.char)(unsafe.Pointer(&serial[0])),
	)
	if ret != 0 {
		return USBStrings{}, cError("rtlsdr_get_usb_strings", ret)
	}
	return USBStrings{
		Manufacturer: cStrFromBuf(manufact[:]),
		Product:      cStrFromBuf(product[:]),
		Serial:       cStrFromBuf(serial[:]),
	}, nil
}

// ---------------------------------------------------------------------------
// EEPROM
// ---------------------------------------------------------------------------

// WriteEEPROM writes data to the device EEPROM at the given offset.
func (d *Device) WriteEEPROM(data []byte, offset uint8) error {
	if len(data) == 0 {
		return errors.New("no data to write")
	}
	ret := C.rtlsdr_write_eeprom(
		d.handle,
		(*C.uint8_t)(unsafe.Pointer(&data[0])),
		C.uint8_t(offset),
		C.uint16_t(len(data)),
	)
	return cError("rtlsdr_write_eeprom", ret)
}

// ReadEEPROM reads len bytes from the device EEPROM starting at offset.
func (d *Device) ReadEEPROM(offset uint8, length uint16) ([]byte, error) {
	if length == 0 {
		return nil, errors.New("length must be > 0")
	}
	buf := make([]byte, length)
	ret := C.rtlsdr_read_eeprom(
		d.handle,
		(*C.uint8_t)(unsafe.Pointer(&buf[0])),
		C.uint8_t(offset),
		C.uint16_t(length),
	)
	if ret != 0 {
		return nil, cError("rtlsdr_read_eeprom", ret)
	}
	return buf, nil
}

// ---------------------------------------------------------------------------
// Frequency
// ---------------------------------------------------------------------------

// SetCenterFreq sets the center frequency the device is tuned to, in Hz.
func (d *Device) SetCenterFreq(freq uint32) error {
	ret := C.rtlsdr_set_center_freq(d.handle, C.uint32_t(freq))
	return cError("rtlsdr_set_center_freq", ret)
}

// GetCenterFreq returns the actual frequency the device is tuned to, in Hz.
// Returns 0 on error.
func (d *Device) GetCenterFreq() uint32 {
	return uint32(C.rtlsdr_get_center_freq(d.handle))
}

// SetFreqCorrection sets the frequency correction value in parts per million (ppm).
func (d *Device) SetFreqCorrection(ppm int) error {
	ret := C.rtlsdr_set_freq_correction(d.handle, C.int(ppm))
	return cError("rtlsdr_set_freq_correction", ret)
}

// GetFreqCorrection returns the actual frequency correction value in ppm.
func (d *Device) GetFreqCorrection() int {
	return int(C.rtlsdr_get_freq_correction(d.handle))
}

// ---------------------------------------------------------------------------
// Tuner
// ---------------------------------------------------------------------------

// GetTunerType returns the tuner type of the device.
func (d *Device) GetTunerType() TunerType {
	return TunerType(C.rtlsdr_get_tuner_type(d.handle))
}

// GetTunerGains returns the list of gain values (in tenths of a dB) supported
// by the tuner. For example, 115 means 11.5 dB.
func (d *Device) GetTunerGains() ([]int, error) {
	// First call with NULL to get the number of supported gains
	count := C.rtlsdr_get_tuner_gains(d.handle, nil)
	if count <= 0 {
		return nil, fmt.Errorf("rtlsdr_get_tuner_gains: no gains available (code %d)", int(count))
	}
	gains := make([]C.int, int(count))
	ret := C.rtlsdr_get_tuner_gains(d.handle, &gains[0])
	if ret <= 0 {
		return nil, fmt.Errorf("rtlsdr_get_tuner_gains: failed (code %d)", int(ret))
	}
	result := make([]int, int(ret))
	for i := 0; i < int(ret); i++ {
		result[i] = int(gains[i])
	}
	return result, nil
}

// SetTunerGain sets the gain for the device. Manual gain mode must be
// enabled for this to work. Gain is in tenths of a dB (115 = 11.5 dB).
func (d *Device) SetTunerGain(gain int) error {
	ret := C.rtlsdr_set_tuner_gain(d.handle, C.int(gain))
	return cError("rtlsdr_set_tuner_gain", ret)
}

// SetTunerBandwidth sets the bandwidth for the device in Hz.
// A value of 0 means automatic bandwidth selection.
func (d *Device) SetTunerBandwidth(bw uint32) error {
	ret := C.rtlsdr_set_tuner_bandwidth(d.handle, C.uint32_t(bw))
	return cError("rtlsdr_set_tuner_bandwidth", ret)
}

// GetTunerGain returns the actual gain the device is configured to,
// in tenths of a dB. Returns 0 on error.
func (d *Device) GetTunerGain() int {
	return int(C.rtlsdr_get_tuner_gain(d.handle))
}

// SetTunerIFGain sets the intermediate frequency gain for the device.
// stage is the IF gain stage number (1 to 6 for E4000).
// gain is in tenths of a dB (-30 means -3.0 dB).
func (d *Device) SetTunerIFGain(stage, gain int) error {
	ret := C.rtlsdr_set_tuner_if_gain(d.handle, C.int(stage), C.int(gain))
	return cError("rtlsdr_set_tuner_if_gain", ret)
}

// SetTunerGainMode sets the gain mode (automatic/manual) for the device.
// Set manual to true to enable manual gain mode.
func (d *Device) SetTunerGainMode(manual bool) error {
	var v C.int
	if manual {
		v = 1
	}
	ret := C.rtlsdr_set_tuner_gain_mode(d.handle, v)
	return cError("rtlsdr_set_tuner_gain_mode", ret)
}

// ---------------------------------------------------------------------------
// Sample rate
// ---------------------------------------------------------------------------

// SetSampleRate sets the sample rate for the device.
// Possible values are:
//   - 225001 – 300000 Hz
//   - 900001 – 3200000 Hz
//
// Sample loss is to be expected for rates > 2400000.
func (d *Device) SetSampleRate(rate uint32) error {
	ret := C.rtlsdr_set_sample_rate(d.handle, C.uint32_t(rate))
	return cError("rtlsdr_set_sample_rate", ret)
}

// GetSampleRate returns the actual sample rate the device is configured to, in Hz.
// Returns 0 on error.
func (d *Device) GetSampleRate() uint32 {
	return uint32(C.rtlsdr_get_sample_rate(d.handle))
}

// ---------------------------------------------------------------------------
// Test mode / AGC / Direct sampling / Offset tuning
// ---------------------------------------------------------------------------

// SetTestmode enables or disables the test mode that returns an 8 bit counter
// instead of real samples. The counter is generated inside the RTL2832.
func (d *Device) SetTestmode(on bool) error {
	var v C.int
	if on {
		v = 1
	}
	ret := C.rtlsdr_set_testmode(d.handle, v)
	return cError("rtlsdr_set_testmode", ret)
}

// SetAGCMode enables or disables the internal digital AGC of the RTL2832.
func (d *Device) SetAGCMode(on bool) error {
	var v C.int
	if on {
		v = 1
	}
	ret := C.rtlsdr_set_agc_mode(d.handle, v)
	return cError("rtlsdr_set_agc_mode", ret)
}

// SetDirectSampling enables or disables direct sampling mode.
// When enabled, the IF mode of the RTL2832 is activated, and SetCenterFreq
// will control the IF-frequency of the DDC, which can be used to tune from
// 0 to 28.8 MHz (xtal frequency of the RTL2832).
func (d *Device) SetDirectSampling(mode DirectSamplingMode) error {
	ret := C.rtlsdr_set_direct_sampling(d.handle, C.int(mode))
	return cError("rtlsdr_set_direct_sampling", ret)
}

// GetDirectSampling returns the state of the direct sampling mode.
// Returns DirectSamplingDisabled, DirectSamplingI, DirectSamplingQ, or an error.
func (d *Device) GetDirectSampling() (DirectSamplingMode, error) {
	ret := C.rtlsdr_get_direct_sampling(d.handle)
	if ret < 0 {
		return 0, cError("rtlsdr_get_direct_sampling", ret)
	}
	return DirectSamplingMode(ret), nil
}

// SetOffsetTuning enables or disables offset tuning for zero-IF tuners,
// which allows avoiding problems caused by the DC offset of the ADCs
// and 1/f noise.
func (d *Device) SetOffsetTuning(on bool) error {
	var v C.int
	if on {
		v = 1
	}
	ret := C.rtlsdr_set_offset_tuning(d.handle, v)
	return cError("rtlsdr_set_offset_tuning", ret)
}

// GetOffsetTuning returns whether offset tuning is enabled.
func (d *Device) GetOffsetTuning() (bool, error) {
	ret := C.rtlsdr_get_offset_tuning(d.handle)
	if ret < 0 {
		return false, cError("rtlsdr_get_offset_tuning", ret)
	}
	return ret == 1, nil
}

// ---------------------------------------------------------------------------
// Bias tee
// ---------------------------------------------------------------------------

// SetBiasTee enables or disables the bias tee on GPIO PIN 0.
func (d *Device) SetBiasTee(on bool) error {
	var v C.int
	if on {
		v = 1
	}
	ret := C.rtlsdr_set_bias_tee(d.handle, v)
	return cError("rtlsdr_set_bias_tee", ret)
}

// SetBiasTeeGPIO enables or disables the bias tee on the given GPIO pin.
func (d *Device) SetBiasTeeGPIO(gpio int, on bool) error {
	var v C.int
	if on {
		v = 1
	}
	ret := C.rtlsdr_set_bias_tee_gpio(d.handle, C.int(gpio), v)
	return cError("rtlsdr_set_bias_tee_gpio", ret)
}

// ---------------------------------------------------------------------------
// Streaming — synchronous
// ---------------------------------------------------------------------------

// ResetBuffer resets the internal USB buffer. This must be called after
// configuring the device and before starting to read samples.
func (d *Device) ResetBuffer() error {
	ret := C.rtlsdr_reset_buffer(d.handle)
	return cError("rtlsdr_reset_buffer", ret)
}

// ReadSync reads samples synchronously into buf. Returns the number of
// bytes actually read.
//
// The RTL-SDR returns 8-bit unsigned IQ samples (interleaved I, Q, I, Q, …),
// so the number of bytes returned is twice the number of complex samples.
func (d *Device) ReadSync(buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, errors.New("buffer length must be > 0")
	}
	var n_read C.int
	ret := C.rtlsdr_read_sync(
		d.handle,
		unsafe.Pointer(&buf[0]),
		C.int(len(buf)),
		&n_read,
	)
	if ret != 0 {
		return int(n_read), cError("rtlsdr_read_sync", ret)
	}
	return int(n_read), nil
}

// ---------------------------------------------------------------------------
// Streaming — asynchronous
// ---------------------------------------------------------------------------

// ReadAsync reads samples from the device asynchronously. This function
// blocks until CancelAsync is called (from another goroutine) or an error
// occurs. The callback cb is invoked for each buffer of samples received.
//
// buf_num is the optional buffer count (0 for default of 15).
// buf_len is the optional buffer length, must be a multiple of 512 and
// should be a multiple of 16384 (0 for default of 16*32*512).
//
// The callback receives raw 8-bit unsigned IQ sample bytes.
func (d *Device) ReadAsync(cb func([]byte), buf_num, buf_len uint32) error {
	if cb == nil {
		return errors.New("callback must not be nil")
	}

	// Register the callback and obtain a context pointer.
	ctx_ptr := registerAsyncCallback(cb)
	defer unregisterAsyncCallback(ctx_ptr)

	ret := C.rtlsdr_read_async(
		d.handle,
		C.get_async_trampoline(),
		ctx_ptr,
		C.uint32_t(buf_num),
		C.uint32_t(buf_len),
	)
	return cError("rtlsdr_read_async", ret)
}

// CancelAsync cancels all pending asynchronous operations on the device.
// This causes a blocking ReadAsync call to return.
func (d *Device) CancelAsync() error {
	ret := C.rtlsdr_cancel_async(d.handle)
	return cError("rtlsdr_cancel_async", ret)
}
