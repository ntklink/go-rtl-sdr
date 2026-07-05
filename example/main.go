// Example: read IQ samples from an RTL-SDR device and print basic info.
//
// This example demonstrates:
//   - Device enumeration
//   - Opening / configuring a device
//   - Synchronous and asynchronous reading
//   - Signal handler to gracefully cancel async reads
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	rtlsdr "github.com/ntklink/go-rtl-sdr"
)

func main() {
	count := rtlsdr.GetDeviceCount()
	if count == 0 {
		fmt.Fprintln(os.Stderr, "No RTL-SDR devices found.")
		os.Exit(1)
	}
	fmt.Printf("Found %d device(s):\n", count)

	for i := 0; i < count; i++ {
		name := rtlsdr.GetDeviceName(i)
		strs, err := rtlsdr.GetDeviceUSBStrings(i)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  [%d] %s (failed to get USB strings: %v)\n", i, name, err)
			continue
		}
		fmt.Printf("  [%d] %s  manufacturer=%s  product=%s  serial=%s\n",
			i, name, strs.Manufacturer, strs.Product, strs.Serial)
	}

	// Open the first device.
	dev, err := rtlsdr.Open(0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open device 0: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := dev.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close device: %v\n", err)
		}
	}()

	// Print device info.
	tuner := dev.GetTunerType()
	fmt.Printf("Tuner type: %s\n", tuner)

	gains, err := dev.GetTunerGains()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to get tuner gains: %v\n", err)
	} else {
		fmt.Printf("Supported gains (tenths of dB): %v\n", gains)
	}

	// Configure the device.
	const (
		freq     = 100_000_000 // 100 MHz (FM broadcast band)
		sampleHz = 2_048_000   // 2.048 Msps
	)

	if err := dev.SetSampleRate(sampleHz); err != nil {
		fmt.Fprintf(os.Stderr, "SetSampleRate failed: %v\n", err)
		os.Exit(1)
	}
	if err := dev.SetCenterFreq(freq); err != nil {
		fmt.Fprintf(os.Stderr, "SetCenterFreq failed: %v\n", err)
		os.Exit(1)
	}

	// Enable automatic gain control.
	if err := dev.SetTunerGainMode(false); err != nil {
		fmt.Fprintf(os.Stderr, "SetTunerGainMode failed: %v\n", err)
	}
	if err := dev.SetAGCMode(true); err != nil {
		fmt.Fprintf(os.Stderr, "SetAGCMode failed: %v\n", err)
	}

	// Reset buffer before reading.
	if err := dev.ResetBuffer(); err != nil {
		fmt.Fprintf(os.Stderr, "ResetBuffer failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nTuned to %.1f MHz, sampling at %.3f Msps\n",
		float64(dev.GetCenterFreq())/1e6,
		float64(dev.GetSampleRate())/1e6)

	// --- Synchronous read example ---
	fmt.Println("\n--- Synchronous read (1 buffer) ---")
	buf := make([]byte, 16*16384) // 256 KB
	n, err := dev.ReadSync(buf)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ReadSync failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Read %d bytes (%d complex samples)\n", n, n/2)
	printStats(buf[:n])

	// --- Asynchronous read example ---
	fmt.Println("\n--- Asynchronous read (Ctrl+C to stop) ---")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	total_bytes := 0
	buf_count := 0

	go func() {
		<-sigCh
		fmt.Println("\nCanceling async read...")
		if err := dev.CancelAsync(); err != nil {
			fmt.Fprintf(os.Stderr, "CancelAsync failed: %v\n", err)
		}
	}()

	err = dev.ReadAsync(func(data []byte) {
		total_bytes += len(data)
		buf_count++
		if buf_count <= 3 {
			fmt.Printf("  async buffer #%d: %d bytes\n", buf_count, len(data))
		}
	}, 0, 0)

	if err != nil {
		fmt.Fprintf(os.Stderr, "ReadAsync returned error: %v\n", err)
	}
	fmt.Printf("Total async data: %d bytes in %d buffers\n", total_bytes, buf_count)
}

// printStats prints simple statistics for raw IQ samples.
func printStats(buf []byte) {
	if len(buf) == 0 {
		return
	}
	var sum_i, sum_q uint64
	var min_i, min_q byte = 255, 255
	var max_i, max_q byte
	for i := 0; i+1 < len(buf); i += 2 {
		iv, qv := buf[i], buf[i+1]
		sum_i += uint64(iv)
		sum_q += uint64(qv)
		if iv < min_i {
			min_i = iv
		}
		if iv > max_i {
			max_i = iv
		}
		if qv < min_q {
			min_q = qv
		}
		if qv > max_q {
			max_q = qv
		}
	}
	samples := len(buf) / 2
	fmt.Printf("  I: avg=%.1f min=%d max=%d\n", float64(sum_i)/float64(samples), min_i, max_i)
	fmt.Printf("  Q: avg=%.1f min=%d max=%d\n", float64(sum_q)/float64(samples), min_q, max_q)
}
