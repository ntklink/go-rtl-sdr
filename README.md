# GO-RTL-SDR

Go bindings for the [rtl-sdr](https://github.com/osmocom/rtl-sdr) library, allowing you to turn your Realtek RTL2832 based DVB dongle into a Software Defined Radio (SDR) receiver.

## Features

- Complete coverage of the rtl-sdr C API
- Device enumeration (count, name, USB strings, serial lookup)
- Frequency / sample rate / gain / bandwidth configuration
- Crystal oscillator frequency settings
- EEPROM read/write
- Direct sampling, offset tuning, test mode, AGC
- Bias-T (GPIO bias) control
- Synchronous reading (`ReadSync`)
- Asynchronous reading (`ReadAsync`) — receive samples via a Go callback
- Type-safe Go API with automatic error handling

## Prerequisites

1. **Install the rtl-sdr library and headers**

   ```bash
   # Debian / Ubuntu
   sudo apt install librtlsdr-dev

   # Fedora / RHEL
   sudo dnf install rtl-sdr-devel

   # Arch Linux
   sudo pacman -S rtl-sdr

   # macOS (Homebrew)
   brew install librtlsdr
   ```

2. **Install libusb-1.0 development files**

   rtl-sdr depends on libusb-1.0. Most systems already have the runtime library installed, but the development headers and pkg-config file are needed for building:

   ```bash
   # Debian / Ubuntu
   sudo apt install libusb-1.0-0-dev

   # Fedora / RHEL
   sudo dnf install libusb1-devel

   # Arch Linux
   sudo pacman -S libusb

   # macOS (Homebrew)
   brew install libusb
   ```

3. **Udev rules** (to avoid requiring root on Linux)

   The `rtl-sdr.rules` file from the rtl-sdr source repository can be installed to `/etc/udev/rules.d/` to allow non-root users to access the device.

## Installation

```bash
go get github.com/ntklink/go-rtl-sdr
```

## Quick Start

```go
package main

import (
    "fmt"
    rtlsdr "github.com/ntklink/go-rtl-sdr"
)

func main() {
    fmt.Printf("Device count: %d\n", rtlsdr.GetDeviceCount())

    dev, err := rtlsdr.Open(0)
    if err != nil {
        panic(err)
    }
    defer dev.Close()

    dev.SetSampleRate(2048000)
    dev.SetCenterFreq(100_000_000) // 100 MHz
    dev.SetTunerGainMode(false)    // auto gain
    dev.ResetBuffer()

    buf := make([]byte, 16384)
    n, _ := dev.ReadSync(buf)
    fmt.Printf("Read %d bytes\n", n)
}
```

## API Reference

### Device Enumeration

| Function                                             | Description                             |
| ---------------------------------------------------- | --------------------------------------- |
| `GetDeviceCount() int`                               | Returns the number of available devices |
| `GetDeviceName(index int) string`                    | Returns the device name                 |
| `GetDeviceUSBStrings(index int) (USBStrings, error)` | Returns USB descriptor strings          |
| `GetIndexBySerial(serial string) (int, error)`       | Finds device index by serial number     |

### Device Operations

| Method                             | Description       |
| ---------------------------------- | ----------------- |
| `Open(index int) (*Device, error)` | Opens a device    |
| `Close() error`                    | Closes the device |

### Frequency

| Method                             | Description                            |
| ---------------------------------- | -------------------------------------- |
| `SetCenterFreq(freq uint32) error` | Sets the center frequency (Hz)         |
| `GetCenterFreq() uint32`           | Returns the center frequency (Hz)      |
| `SetFreqCorrection(ppm int) error` | Sets the frequency correction (ppm)    |
| `GetFreqCorrection() int`          | Returns the frequency correction (ppm) |

### Sample Rate

| Method                             | Description                  |
| ---------------------------------- | ---------------------------- |
| `SetSampleRate(rate uint32) error` | Sets the sample rate (Hz)    |
| `GetSampleRate() uint32`           | Returns the sample rate (Hz) |

### Gain

| Method                                  | Description                            |
| --------------------------------------- | -------------------------------------- |
| `GetTunerType() TunerType`              | Returns the tuner type                 |
| `GetTunerGains() ([]int, error)`        | Returns supported gain values (0.1 dB) |
| `SetTunerGain(gain int) error`          | Sets the gain (0.1 dB)                 |
| `GetTunerGain() int`                    | Returns the current gain (0.1 dB)      |
| `SetTunerIFGain(stage, gain int) error` | Sets the IF gain                       |
| `SetTunerGainMode(manual bool) error`   | Sets gain mode (auto/manual)           |
| `SetTunerBandwidth(bw uint32) error`    | Sets the bandwidth (Hz, 0=auto)        |

### Streaming

| Method                                                    | Description                                                                    |
| --------------------------------------------------------- | ------------------------------------------------------------------------------ |
| `ResetBuffer() error`                                     | Resets the USB buffer                                                          |
| `ReadSync(buf []byte) (int, error)`                       | Reads samples synchronously                                                    |
| `ReadAsync(cb func([]byte), bufNum, bufLen uint32) error` | Reads samples asynchronously (blocks; call CancelAsync from another goroutine) |
| `CancelAsync() error`                                     | Cancels an async read                                                          |

### Other

| Method                                                    | Description                                 |
| --------------------------------------------------------- | ------------------------------------------- |
| `SetXtalFreq(rtlFreq, tunerFreq uint32) error`            | Sets crystal oscillator frequencies         |
| `GetXtalFreq() (XtalFreq, error)`                         | Returns crystal oscillator frequencies      |
| `GetUSBStrings() (USBStrings, error)`                     | Returns USB strings for an open device      |
| `WriteEEPROM(data []byte, offset uint8) error`            | Writes to the EEPROM                        |
| `ReadEEPROM(offset uint8, length uint16) ([]byte, error)` | Reads from the EEPROM                       |
| `SetTestmode(on bool) error`                              | Enables/disables test mode                  |
| `SetAGCMode(on bool) error`                               | Enables/disables digital AGC                |
| `SetDirectSampling(mode DirectSamplingMode) error`        | Sets direct sampling mode                   |
| `GetDirectSampling() (DirectSamplingMode, error)`         | Returns the direct sampling mode            |
| `SetOffsetTuning(on bool) error`                          | Enables/disables offset tuning              |
| `GetOffsetTuning() (bool, error)`                         | Returns the offset tuning state             |
| `SetBiasTee(on bool) error`                               | Enables/disables the bias-T (GPIO 0)        |
| `SetBiasTeeGPIO(gpio int, on bool) error`                 | Enables/disables the bias-T on a given GPIO |

### Tuner Types

| Constant       | Description        |
| -------------- | ------------------ |
| `TunerUnknown` | Unknown            |
| `TunerE4000`   | Elonics E4000      |
| `TunerFC0012`  | Fitipower FC0012   |
| `TunerFC0013`  | Fitipower FC0013   |
| `TunerFC2580`  | FCI FC2580         |
| `TunerR820T`   | Rafael Micro R820T |
| `TunerR828D`   | Rafael Micro R828D |

### Direct Sampling Modes

| Constant                 | Description         |
| ------------------------ | ------------------- |
| `DirectSamplingDisabled` | Disabled            |
| `DirectSamplingI`        | I-ADC input enabled |
| `DirectSamplingQ`        | Q-ADC input enabled |

## Sample Format

RTL-SDR returns **8-bit unsigned** interleaved I/Q samples:

```
[I0, Q0, I1, Q1, I2, Q2, ...]
```

Each sample is an unsigned byte in the range 0–255 with a center value of 127.5. To convert samples to signed floating-point:

```go
for i := 0; i+1 < len(buf); i += 2 {
    f_i := float64(buf[i]) - 127.5
    f_q := float64(buf[i+1]) - 127.5
    // ... process complex sample f_i + 1j*f_q
}
```

## Async Read Example

```go
// Cancel from another goroutine
go func() {
    time.Sleep(10 * time.Second)
    dev.CancelAsync()
}()

dev.ReadAsync(func(data []byte) {
    fmt.Printf("Received %d bytes of samples\n", len(data))
}, 0, 0)
```

## License

GPL-2.0, consistent with the rtl-sdr library. See [LICENSE](LICENSE).
