//go:build windows

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	servoKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	servoPeekNamedPipe = servoKernel32.NewProc("PeekNamedPipe")
)

// ReadContext reads from the inherited Windows parent-process pipe.
//
// Windows does not provide a direct equivalent to Unix poll() for
// anonymous pipe handles. PeekNamedPipe allows us to determine
// whether data is available without consuming it.
//
// Checking availability before reading allows context cancellation
// and handshake timeouts without closing the application's global
// stdin handle or leaving a goroutine blocked in Read.
//
// The sidecar protocol requires exclusive ownership of stdin reads.
func (p *servoPipe) ReadContext(ctx context.Context, buf []byte) (int, error) {

	if len(buf) == 0 {
		return 0, nil
	}

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	ticker := time.NewTicker(servoPollInterval)
	defer ticker.Stop()

	for {

		if err := ctx.Err(); err != nil {
			return 0, err
		}

		available, err := p.available()

		if err != nil {

			// Windows reports a broken or disconnected pipe
			// when the parent closes its write handle.
			//
			// Translate this into EOF to provide the same
			// behavior as the Unix implementation.

			if errors.Is(err, windows.ERROR_BROKEN_PIPE) ||
				errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED) {

				return 0, io.EOF
			}

			return 0, fmt.Errorf("failed to inspect Servo parent pipe: %w", err)
		}

		if available > 0 {

			// Only request bytes that are already available.
			// This avoids waiting for additional input.

			if uint64(available) < uint64(len(buf)) {
				buf = buf[:available]
			}

			return p.file.Read(buf)
		}

		// No data is currently available. Wait for the next
		// polling interval or cancellation of the context.

		select {
		case <-ctx.Done():
			return 0, ctx.Err()

		case <-ticker.C:
		}
	}
}

// available returns the number of bytes currently available for
// reading from the inherited pipe.
//
// PeekNamedPipe supports both named and anonymous Windows pipes.
// Passing a nil data buffer queries the number of available bytes
// without consuming any of them.
func (p *servoPipe) available() (uint32, error) {

	conn, err := p.file.SyscallConn()

	if err != nil {
		return 0, err
	}

	var available uint32
	var peekErr error

	err = conn.Control(func(handle uintptr) {

		result, _, callErr := servoPeekNamedPipe.Call(
			handle,                              // hNamedPipe
			0,                                   // lpBuffer
			0,                                   // nBufferSize
			0,                                   // lpBytesRead
			uintptr(unsafe.Pointer(&available)), // lpTotalBytesAvail
			0,                                   // lpBytesLeftThisMessage
		)

		runtime.KeepAlive(&available)

		if result == 0 {
			peekErr = callErr
		}
	})

	if err != nil {
		return 0, err
	}

	if peekErr != nil {
		return 0, peekErr
	}

	return available, nil
}
