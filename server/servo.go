//go:build darwin || linux

package server

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	servoProtocolVersion = 1

	servoTokenHeader = "X-Backend-Token"
	servoTokenLength = 64

	servoHandshakeTimeout = 5 * time.Second
	servoReadTimeout      = 10 * time.Second
	servoWriteTimeout     = 30 * time.Second
	servoShutdownTimeout  = 4 * time.Second

	servoPollInterval = 100 * time.Millisecond
)

func init() {

	ctx := context.Background()

	err := RegisterServer(ctx, "servo", NewServoServer)

	if err != nil {
		panic(err)
	}
}

// ServoServer implements the Server interface for applications
// running as managed HTTP sidecars of a Servo desktop application.
//
// A ServoServer is configured using a servo:// URI.
//
// The server listens exclusively on the IPv4 loopback interface
// using a dynamically allocated port.
//
// The parent application is responsible for launching the process,
// supplying an authentication token, forwarding HTTP requests and
// coordinating shutdown.
//
// Standard input and standard output are reserved for communication
// with the parent application. Application logging should be directed
// to standard error.
//
// A ServoServer instance may only be started once.
type ServoServer struct {
	listener net.Listener

	stdin  servoInput
	stdout io.Writer

	token []byte

	mu      sync.Mutex
	started bool
}

// Ensure that ServoServer implements the Server interface.
var _ Server = (*ServoServer)(nil)

// servoInput represents a source of protocol messages whose reads
// can be interrupted by context cancellation.
type servoInput interface {
	ReadContext(context.Context, []byte) (int, error)
}

// servoPipe implements servoInput for an inherited Unix pipe.
type servoPipe struct {
	file *os.File
}

// servoContextReader adapts a servoInput to io.Reader while retaining
// the cancellation semantics of the supplied context.
type servoContextReader struct {
	ctx   context.Context
	input servoInput
}

// servoReadyMessage describes the notification sent to the parent
// application when the server is ready to accept HTTP requests.
type servoReadyMessage struct {
	Status   string `json:"status"`
	Protocol int    `json:"protocol"`
	Port     int    `json:"port"`
}

// NewServoServer returns a new ServoServer instance configured using
// a servo:// URI.
//
// The constructor allocates a listening socket but does not perform
// the parent-process handshake. The handshake is deferred until
// ListenAndServe is called.
//
// This allows callers to retrieve the assigned listening address
// immediately following construction.
func NewServoServer(ctx context.Context, uri string) (Server, error) {

	if uri != "servo://" {
		return nil, fmt.Errorf("invalid Servo server URI %q", uri)
	}

	stdin := &servoPipe{
		file: os.Stdin,
	}

	return newServoServer(ctx, stdin, os.Stdout)
}

// newServoServer creates a ServoServer using the supplied protocol
// streams. Supplying streams explicitly allows the sidecar protocol
// to be tested independently of a running Servo application.
func newServoServer(
	ctx context.Context,
	stdin servoInput,
	stdout io.Writer,
) (*ServoServer, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if stdin == nil {
		return nil, errors.New("missing Servo input stream")
	}

	if stdout == nil {
		return nil, errors.New("missing Servo output stream")
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")

	if err != nil {
		return nil, fmt.Errorf(
			"failed to create Servo listener: %w",
			err,
		)
	}

	s := &ServoServer{
		listener: listener,
		stdin:    stdin,
		stdout:   stdout,
	}

	return s, nil
}

// Address returns the fully-qualified HTTP URI allocated to the
// server, for example http://127.0.0.1:53219.
func (s *ServoServer) Address() string {

	return "http://" + s.listener.Addr().String()
}

// Close releases the underlying listener when initialization is
// abandoned before ListenAndServe is called.
//
// Once ListenAndServe has started, callers should cancel its
// context to initiate graceful shutdown.
func (s *ServoServer) Close() error {

	return s.listener.Close()
}

// ListenAndServe starts the server and listens for requests using
// the supplied HTTP handler for routing.
//
// Before serving requests, the server reads an authentication token
// from the parent application and announces its listening port.
//
// The server shuts down when the supplied context is cancelled or
// when the parent application's communication pipe is closed.
func (s *ServoServer) ListenAndServe(
	ctx context.Context,
	handler http.Handler,
) error {

	s.mu.Lock()

	if s.started {
		s.mu.Unlock()
		return errors.New("Servo server already started")
	}

	s.started = true

	s.mu.Unlock()

	defer s.listener.Close()

	if err := ctx.Err(); err != nil {
		return err
	}

	if handler == nil {
		return errors.New("missing HTTP handler")
	}

	// The Rust parent expects the complete startup sequence to
	// finish within ten seconds. Limit the token handshake to five.

	handshakeCtx, cancelHandshake := context.WithTimeout(
		ctx,
		servoHandshakeTimeout,
	)

	err := s.readToken(handshakeCtx)

	cancelHandshake()

	if err != nil {
		return fmt.Errorf(
			"failed to complete Servo handshake: %w",
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	srv := &http.Server{
		Handler:      s.authenticate(handler),
		ReadTimeout:  servoReadTimeout,
		WriteTimeout: servoWriteTimeout,
	}

	// Notify the parent only after the authentication token has
	// been validated and the HTTP handler has been initialized.

	err = s.notifyReady()

	if err != nil {
		return fmt.Errorf(
			"failed to notify Servo parent: %w",
			err,
		)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	serveDone := make(chan error, 1)
	parentDone := make(chan error, 1)

	go func() {
		serveDone <- srv.Serve(s.listener)
	}()

	go func() {
		parentDone <- s.monitorParent(ctx)
	}()

	// The HTTP server, the parent process and the application
	// context can each independently initiate termination.

	var parentErr error
	var serveErr error

	select {
	case <-ctx.Done():

	case parentErr = <-parentDone:

	case serveErr = <-serveDone:

		cancel()

		if errors.Is(serveErr, http.ErrServerClosed) {
			return nil
		}

		return fmt.Errorf(
			"failed to serve HTTP requests: %w",
			serveErr,
		)
	}

	// Stop monitoring the parent if shutdown was initiated by
	// cancellation of the application context.

	cancel()

	// Use an independent context because the application's context
	// may already have been cancelled. The shutdown deadline must
	// be shorter than the parent's five-second termination deadline.

	shutdownCtx, stop := context.WithTimeout(
		context.Background(),
		servoShutdownTimeout,
	)

	defer stop()

	err = srv.Shutdown(shutdownCtx)

	if err != nil {

		// Shutdown does not forcibly close active connections
		// when its context expires.

		closeErr := srv.Close()

		return errors.Join(
			fmt.Errorf("failed to shut down Servo server: %w", err),
			closeErr,
		)
	}

	serveErr = <-serveDone

	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf(
			"failed to serve HTTP requests: %w",
			serveErr,
		)
	}

	if parentErr != nil &&
		!errors.Is(parentErr, context.Canceled) &&
		!errors.Is(parentErr, context.DeadlineExceeded) {

		return fmt.Errorf(
			"failed to monitor Servo parent: %w",
			parentErr,
		)
	}

	return nil
}

// authenticate returns HTTP middleware that verifies the per-launch
// authentication token supplied by the Servo parent application.
//
// Listening on localhost alone does not prevent other processes
// on the same machine from making requests to the server.
func (s *ServoServer) authenticate(
	handler http.Handler,
) http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		values := req.Header.Values(servoTokenHeader)

		if len(values) != 1 {

			http.Error(
				rsp,
				"Forbidden",
				http.StatusForbidden,
			)

			return
		}

		token := []byte(values[0])

		if subtle.ConstantTimeCompare(token, s.token) != 1 {

			http.Error(
				rsp,
				"Forbidden",
				http.StatusForbidden,
			)

			return
		}

		// The authentication token belongs to the sidecar protocol
		// and should not be exposed to application handlers.

		req.Header.Del(servoTokenHeader)

		handler.ServeHTTP(rsp, req)
	}

	return http.HandlerFunc(fn)
}

// readToken reads the per-launch authentication token supplied
// by the Servo parent application.
//
// The token consists of 32 cryptographically random bytes encoded
// as 64 hexadecimal characters followed by a single newline.
//
// The token is transmitted through stdin instead of a command-line
// argument to avoid exposing it in process listings and diagnostic
// reports.
//
// The hexadecimal representation is retained because it is also
// used in the X-Backend-Token HTTP request header.
func (s *ServoServer) readToken(ctx context.Context) error {

	reader := &servoContextReader{
		ctx:   ctx,
		input: s.stdin,
	}

	buf := make([]byte, servoTokenLength+1)

	_, err := io.ReadFull(reader, buf)

	if err != nil {
		return fmt.Errorf(
			"failed to read authentication token: %w",
			err,
		)
	}

	if buf[servoTokenLength] != '\n' {
		return errors.New("invalid authentication token terminator")
	}

	token := buf[:servoTokenLength]

	_, err = hex.DecodeString(string(token))

	if err != nil {
		return errors.New("invalid hexadecimal authentication token")
	}

	s.token = token

	return nil
}

// notifyReady writes a newline-terminated JSON message to standard
// output indicating that the server is ready to accept requests.
//
// For example:
//
//	{"status":"ready","protocol":1,"port":53219}
//
// Standard output is reserved for the sidecar protocol. Application
// logging should be directed to standard error.
func (s *ServoServer) notifyReady() error {

	addr, ok := s.listener.Addr().(*net.TCPAddr)

	if !ok {
		return errors.New("invalid Servo listener address")
	}

	msg := servoReadyMessage{
		Status:   "ready",
		Protocol: servoProtocolVersion,
		Port:     addr.Port,
	}

	enc := json.NewEncoder(s.stdout)

	return enc.Encode(msg)
}

// monitorParent waits for the parent application to close its
// standard input pipe.
//
// The parent keeps the pipe open after transmitting the initial
// authentication token. EOF indicates either an orderly shutdown
// or unexpected termination of the parent process.
//
// Monitoring can also be interrupted by cancelling the supplied
// context, without closing the application's global stdin stream.
func (s *ServoServer) monitorParent(ctx context.Context) error {

	reader := &servoContextReader{
		ctx:   ctx,
		input: s.stdin,
	}

	_, err := io.Copy(io.Discard, reader)

	return err
}

// Read implements io.Reader using a context-aware input stream.
func (r *servoContextReader) Read(buf []byte) (int, error) {

	return r.input.ReadContext(r.ctx, buf)
}

// ReadContext reads from the inherited parent-process pipe.
//
// An inherited stdin descriptor is not guaranteed to support Go's
// SetReadDeadline mechanism. Polling the descriptor allows blocked
// reads to be interrupted by cancellation without closing os.Stdin
// or abandoning a goroutine blocked in Read.
//
// The sidecar protocol requires exclusive ownership of stdin reads.
func (p *servoPipe) ReadContext(
	ctx context.Context,
	buf []byte,
) (int, error) {

	if len(buf) == 0 {
		return 0, nil
	}

	fds := []unix.PollFd{
		{
			Fd:     int32(p.file.Fd()),
			Events: unix.POLLIN,
		},
	}

	for {

		if err := ctx.Err(); err != nil {
			return 0, err
		}

		timeout := servoPollInterval

		if deadline, ok := ctx.Deadline(); ok {

			remaining := time.Until(deadline)

			if remaining <= 0 {
				return 0, context.DeadlineExceeded
			}

			if remaining < timeout {
				timeout = remaining
			}
		}

		// Round up to the next millisecond so that a short
		// remaining deadline does not cause a busy loop.

		ms := int((timeout + time.Millisecond - 1) / time.Millisecond)

		n, err := unix.Poll(fds, ms)

		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			return 0, err
		}

		if n == 0 {
			continue
		}

		if err := ctx.Err(); err != nil {
			return 0, err
		}

		events := fds[0].Revents

		if events&unix.POLLNVAL != 0 {
			return 0, os.ErrInvalid
		}

		if events&unix.POLLERR != 0 {
			return 0, errors.New("Servo parent pipe error")
		}

		// POLLHUP and POLLIN can occur together when the parent
		// closes the pipe while unread data remains. Read the
		// remaining data before reporting EOF.

		if events&(unix.POLLIN|unix.POLLHUP) != 0 {
			return p.file.Read(buf)
		}
	}
}
