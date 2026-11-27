package httputil

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultReadTimeoutSeconds       = 10
	defaultReadHeaderTimeoutSeconds = 5
	defaultWriteTimeoutSeconds      = 30
	defaultIdleTimeoutSeconds       = 60
	defaultShutdownTimeoutSeconds   = 30
	defaultAddr                     = ":8080"
)

// Error codes for ServerConfig validation. All config codes are classified
// as Rejection: an invalid config is unacceptable input.
const (
	codeServerAddrEmpty                 = Code("server.addr_empty")
	codeServerReadTimeoutNegative       = Code("server.read_timeout_negative")
	codeServerReadHeaderTimeoutNegative = Code("server.read_header_timeout_negative")
	codeServerWriteTimeoutNegative      = Code("server.write_timeout_negative")
	codeServerIdleTimeoutNegative       = Code("server.idle_timeout_negative")
	codeServerShutdownTimeoutNegative   = Code("server.shutdown_timeout_negative")
	codeServerTimeoutOrdering           = Code("server.timeout_ordering")
	codeServerTLSMinVersionInsecure     = Code("server.tls_min_version_insecure")
	codeServerShutdownFailed            = Code("server.shutdown_failed")
	codeServerAlreadyStarted            = Code("server.already_started")
	codeServerListenerNil               = Code("server.listener_nil")
	codeServerListenerConsumed          = Code("server.listener_consumed")
)

var (
	errReadTimeoutNegative = codeServerReadTimeoutNegative.Rejection(
		"ServerConfig.ReadTimeout must not be negative",
	)
	errReadHeaderTimeoutNegative = codeServerReadHeaderTimeoutNegative.Rejection(
		"ServerConfig.ReadHeaderTimeout must not be negative",
	)
	errWriteTimeoutNegative = codeServerWriteTimeoutNegative.Rejection(
		"ServerConfig.WriteTimeout must not be negative",
	)
	errIdleTimeoutNegative = codeServerIdleTimeoutNegative.Rejection(
		"ServerConfig.IdleTimeout must not be negative",
	)
	errShutdownTimeoutNegative = codeServerShutdownTimeoutNegative.Rejection(
		"ServerConfig.ShutdownTimeout must not be negative",
	)
	errServerAddrEmpty = codeServerAddrEmpty.Rejection(
		"ServerConfig.Addr must not be empty (e.g. \":8080\" or \":http\")",
	)
	errServerTimeoutOrdering = codeServerTimeoutOrdering.Rejection(
		"ServerConfig.ReadHeaderTimeout must be <= ReadTimeout (RFC 7230 §6)",
	)
	errTLSMinVersionInsecure = codeServerTLSMinVersionInsecure.Rejection(
		"ServerConfig.TLSConfig.MinVersion must be at least TLS 1.2 (RFC 8996)",
	)
	// errServerShutdownFailed wraps shutdown failures as Infrastructure: the
	// surrounding process state, not the request, is what failed.
	errServerShutdownFailed = codeServerShutdownFailed.Infrastructure("server shutdown failed")
	errServerAlreadyStarted = codeServerAlreadyStarted.Rejection(
		"server is already started: Start or StartTLS was called twice",
	)
	errServerListenerNil = codeServerListenerNil.Rejection(
		"NewServerListener: listener must not be nil",
	)
	errServerListenerConsumed = codeServerListenerConsumed.Rejection(
		"the injected listener was already served: Serve closes it when serving ends",
	)
)

// ServerConfig holds the configuration for an HTTP server.
type ServerConfig struct {
	// Addr is the listen address. DefaultServerConfig sets ":8080"; NewServer
	// rejects an empty Addr.
	Addr string
	// TLSConfig is passed to http.Server when StartTLS is used. ServeTLS
	// appends h2 to TLSConfig.NextProtos, so do not share one *tls.Config
	// with a TLS client.
	TLSConfig *tls.Config
	// ReadTimeout is the maximum duration for reading an entire request,
	// header and body. Zero means no timeout. DefaultServerConfig sets 10s.
	ReadTimeout time.Duration
	// ReadHeaderTimeout is the maximum duration for reading the request
	// headers. Zero means no timeout; keep it non-zero on any server
	// reachable from the internet, because a slow client otherwise holds a
	// connection open indefinitely. DefaultServerConfig sets 5s.
	ReadHeaderTimeout time.Duration
	// WriteTimeout is the maximum duration before a response write times
	// out, measured from the end of the request header read. It ends any
	// response that runs longer, including SSE and other streams: set it to
	// zero on a server that streams. DefaultServerConfig sets 30s.
	WriteTimeout time.Duration
	// IdleTimeout is the maximum time to wait for the next request on a
	// keep-alive connection. Zero uses ReadTimeout. DefaultServerConfig sets 60s.
	IdleTimeout time.Duration
	// ShutdownTimeout is how long Shutdown waits for in-flight requests
	// when called without its own deadline. Zero means no wait.
	// DefaultServerConfig sets 30s.
	ShutdownTimeout time.Duration
}

// DefaultServerConfig returns a ServerConfig with sensible production defaults.
func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		Addr:              defaultAddr,
		TLSConfig:         nil,
		ReadTimeout:       defaultReadTimeoutSeconds * time.Second,
		ReadHeaderTimeout: defaultReadHeaderTimeoutSeconds * time.Second,
		WriteTimeout:      defaultWriteTimeoutSeconds * time.Second,
		IdleTimeout:       defaultIdleTimeoutSeconds * time.Second,
		ShutdownTimeout:   defaultShutdownTimeoutSeconds * time.Second,
	}
}

// Validate checks the ServerConfig for invalid values. Returns nil if the
// config is usable, or a descriptive error identifying the first issue found.
//
// Validates:
//   - Addr is non-empty (empty Addr would bind to a random port — usually a bug)
//   - All timeouts are non-negative
//   - ReadHeaderTimeout <= ReadTimeout (the underlying http.Server enforces
//     this internally; checking here surfaces the misconfiguration clearly)
//   - TLSConfig.MinVersion (when set) is at least TLS 1.2 (RFC 8996 deprecates
//     TLS 1.0/1.1; a zero MinVersion defaults to TLS 1.2 in Go 1.18+, which is safe)
func (c ServerConfig) Validate() error {
	if c.Addr == "" {
		return errServerAddrEmpty
	}

	if c.ReadTimeout < 0 {
		return errReadTimeoutNegative.WithContextAny("read_timeout", c.ReadTimeout)
	}

	if c.ReadHeaderTimeout < 0 {
		return errReadHeaderTimeoutNegative.WithContextAny(
			"read_header_timeout",
			c.ReadHeaderTimeout,
		)
	}

	if c.WriteTimeout < 0 {
		return errWriteTimeoutNegative.WithContextAny("write_timeout", c.WriteTimeout)
	}

	if c.IdleTimeout < 0 {
		return errIdleTimeoutNegative.WithContextAny("idle_timeout", c.IdleTimeout)
	}

	if c.ShutdownTimeout < 0 {
		return errShutdownTimeoutNegative.WithContextAny("shutdown_timeout", c.ShutdownTimeout)
	}

	if c.ReadTimeout > 0 && c.ReadHeaderTimeout > c.ReadTimeout {
		return errServerTimeoutOrdering.
			WithContextAny("read_header_timeout", c.ReadHeaderTimeout).
			WithContextAny("read_timeout", c.ReadTimeout)
	}

	if c.TLSConfig != nil && c.TLSConfig.MinVersion != 0 &&
		c.TLSConfig.MinVersion < tls.VersionTLS12 {
		return errTLSMinVersionInsecure.WithContextf(
			"min_version",
			"0x%04x",
			c.TLSConfig.MinVersion,
		)
	}

	return nil
}

// Server wraps an http.Server with lifecycle helpers.
type Server struct {
	httpServer       *http.Server
	shutdownTimeout  time.Duration
	mu               sync.Mutex
	listener         net.Listener
	injectedListener net.Listener
	started          atomic.Bool
	consumed         atomic.Bool
}

// newHTTPServer maps a validated ServerConfig onto an http.Server with every
// field set explicitly, so config coverage is visible at a glance.
func newHTTPServer(cfg ServerConfig, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:                         cfg.Addr,
		Handler:                      handler,
		DisableGeneralOptionsHandler: false,
		TLSConfig:                    cfg.TLSConfig,
		ReadTimeout:                  cfg.ReadTimeout,
		ReadHeaderTimeout:            cfg.ReadHeaderTimeout,
		WriteTimeout:                 cfg.WriteTimeout,
		IdleTimeout:                  cfg.IdleTimeout,
		MaxHeaderBytes:               0,
		MaxHeaderValueCount:          0,
		DisableClientPriority:        false,
		TLSNextProto:                 nil,
		ConnState:                    nil,
		ErrorLog:                     nil,
		BaseContext:                  nil,
		ConnContext:                  nil,
		HTTP2:                        nil,
		Protocols:                    nil,
	}
}

// NewServer creates a new Server with the given configuration and handler.
// The handler is typically a *http.ServeMux or a middleware-wrapped handler.
func NewServer(cfg ServerConfig, handler http.Handler) (*Server, error) {
	err := cfg.Validate()
	if err != nil {
		return nil, err
	}

	server := &Server{
		httpServer:       newHTTPServer(cfg, handler),
		shutdownTimeout:  cfg.ShutdownTimeout,
		mu:               sync.Mutex{},
		listener:         nil,
		injectedListener: nil,
		started:          atomic.Bool{},
		consumed:         atomic.Bool{},
	}

	return server, nil
}

// NewServerListener creates a Server that serves on an already-bound listener
// instead of binding its own. It is the composition seam for wrappers that
// need to own the bind: synchronous bind-failure classification, readiness
// state observable before serving starts, or pre-serve startup hooks that
// inspect the bound address. All Server lifecycle semantics apply unchanged:
// Start and StartTLS serve on the injected listener (they never bind),
// Shutdown drains in-flight requests and closes it, and ListenerAddr reports
// the injected listener from construction onward.
//
// cfg.Addr is derived from listener.Addr().String() because the bound listener
// is the authority on the address; every other ServerConfig field applies as
// with NewServer. On success the Server owns the listener: net/http's Serve
// closes it when serving ends, so a Server built here serves its listener
// exactly once — a later Start or StartTLS after the first serve finished
// returns the classified server.listener_consumed rejection instead of
// rebinding. Create a new Server (and listener) to serve again. On error, the
// listener is untouched and remains the caller's to close.
func NewServerListener(listener net.Listener, cfg ServerConfig, handler http.Handler) (*Server, error) {
	if listener == nil {
		return nil, errServerListenerNil
	}

	cfg.Addr = listener.Addr().String()

	err := cfg.Validate()
	if err != nil {
		return nil, err
	}

	server := &Server{
		httpServer:       newHTTPServer(cfg, handler),
		shutdownTimeout:  cfg.ShutdownTimeout,
		mu:               sync.Mutex{},
		listener:         listener,
		injectedListener: listener,
		started:          atomic.Bool{},
		consumed:         atomic.Bool{},
	}

	return server, nil
}

// Start begins listening on the configured address in a goroutine.
// It returns a channel that receives any non-shutdown error from Serve;
// a bind failure (e.g. address already in use) is delivered immediately.
// Use ListenerAddr to resolve ephemeral ports after a ":0" address.
// For a Server built by NewServerListener, no bind happens: Start serves on
// the injected listener instead.
//
// Error delivery implies full failure settlement: the listener is closed
// and ListenerAddr reports false before the error can be received, so the
// same Server can be started again after any failure (bind error, Serve
// error) without re-creating it. Starting a server that is currently
// listening returns the classified server.already_started error instead of
// binding an untracked orphan listener; that rejection leaves the server
// running and does not affect a later Start after Shutdown or a failure.
func (srv *Server) Start() <-chan error {
	errChan := make(chan error, 1)

	if !srv.started.CompareAndSwap(false, true) {
		errChan <- errServerAlreadyStarted

		return errChan
	}

	injected := srv.injectedListener != nil

	var listener net.Listener

	if injected {
		if srv.consumed.Load() {
			srv.started.Store(false)

			errChan <- errServerListenerConsumed

			return errChan
		}

		listener = srv.injectedListener
	} else {
		var listenConfig net.ListenConfig

		var err error

		listener, err = listenConfig.Listen(context.Background(), "tcp", srv.httpServer.Addr)
		if err != nil {
			srv.started.Store(false)

			errChan <- err

			return errChan
		}
	}

	srv.setListener(listener)

	go func() {
		// The listener and started flag are cleared before the error is
		// delivered: receiving a Serve error must imply the failure state is
		// settled, so ListenerAddr no longer reports a live listener. The
		// consumed mark is stored first, so a Start that wins the CAS after
		// this serve ended observes it and reports the classified rejection
		// instead of serving a closed listener.
		err := srv.httpServer.Serve(listener)

		if injected {
			srv.consumed.Store(true)
		}

		srv.clearListener()
		srv.started.Store(false)

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errChan <- err
		}
	}()

	return errChan
}

// StartTLS begins listening on the configured address for HTTPS in a
// goroutine, using the certificate and key files at the given paths. The
// server's TLSConfig (validated to enforce TLS 1.2+ when set) applies to
// the listener. It returns a channel that receives any non-shutdown error
// from Serve; a bind failure (e.g. address already in use) is delivered
// immediately. Use ListenerAddr to resolve ephemeral ports after a ":0"
// address.
//
// The same settlement guarantee as Start applies: a delivered error
// (including a ServeTLS failure such as unreadable certificate files)
// implies the listener is already closed and ListenerAddr reports false,
// so retrying StartTLS on the same Server after a failure is safe. A
// start while listening returns the classified server.already_started
// error.
//
// With in-memory certificates, pass empty paths and set
// TLSConfig.GetCertificate (or Certificates) on the ServerConfig instead.
// For a Server built by NewServerListener, no bind happens: StartTLS wraps
// and serves on the injected listener instead.
func (srv *Server) StartTLS(certFile, keyFile string) <-chan error {
	errChan := make(chan error, 1)

	if !srv.started.CompareAndSwap(false, true) {
		errChan <- errServerAlreadyStarted

		return errChan
	}

	injected := srv.injectedListener != nil

	var listener net.Listener

	if injected {
		if srv.consumed.Load() {
			srv.started.Store(false)

			errChan <- errServerListenerConsumed

			return errChan
		}

		listener = srv.injectedListener
	} else {
		var listenConfig net.ListenConfig

		var err error

		listener, err = listenConfig.Listen(context.Background(), "tcp", srv.httpServer.Addr)
		if err != nil {
			srv.started.Store(false)

			errChan <- err

			return errChan
		}
	}

	srv.setListener(listener)

	go func() {
		// ServeTLS clones the TLS config, appends the h2 ALPN protocol, and
		// loads the certificate files when given, matching the stdlib
		// ListenAndServeTLS setup the previous implementation relied on.
		err := srv.httpServer.ServeTLS(listener, certFile, keyFile)

		// A ServeTLS failure (e.g. unreadable certificate files) must not
		// leave ListenerAddr reporting a live listener. Clearing before the
		// error is delivered guarantees a caller observing the error also
		// observes the cleared listener state. The consumed mark is stored
		// first so a retried start reports the classified rejection instead
		// of serving a closed listener.
		if injected {
			srv.consumed.Store(true)
		}

		srv.clearListener()
		srv.started.Store(false)

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errChan <- err
		}
	}()

	return errChan
}

// Shutdown gracefully shuts down the server. If the provided context has no
// deadline and the server was configured with a ShutdownTimeout, a timeout
// context is derived automatically to prevent indefinite hangs.
//
// Shutting down a Server that was never started is a no-op that returns nil:
// nothing was served, so for a Server built by NewServerListener the caller's
// listener stays open, addressable via ListenerAddr, and still servable by a
// later Start or StartTLS. Passing the call through to net/http instead would
// poison the shared http.Server — it marks itself shut down on any Shutdown
// call, and a later Serve would return ErrServerClosed at once, silently.
func (srv *Server) Shutdown(ctx context.Context) error {
	if !srv.started.Load() {
		return nil
	}

	if _, ok := ctx.Deadline(); !ok && srv.shutdownTimeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, srv.shutdownTimeout)
		defer cancel()
	}

	err := srv.httpServer.Shutdown(ctx)
	if err != nil {
		return errServerShutdownFailed.WithCause(err)
	}

	srv.clearListener()

	return nil
}

// Addr returns the configured listen address (e.g. ":8080" or ":0"); it is
// not rewritten when the OS picks an ephemeral port, so use ListenerAddr for
// the resolved address of the active listener. For a Server built by
// NewServerListener the value is derived from the injected listener at
// construction, not caller configuration.
func (srv *Server) Addr() string {
	return srv.httpServer.Addr
}

// ListenerAddr returns the resolved network address of the active listener
// (useful after binding an ephemeral port such as ":0"), and false when the
// server is not currently listening (failed to bind, or shut down; for a
// Server that binds its own listener, also before Start is called). A Server
// built by NewServerListener reports its injected listener from construction
// onward, because the listener exists before serving starts.
func (srv *Server) ListenerAddr() (net.Addr, bool) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	if srv.listener == nil {
		return nil, false
	}

	return srv.listener.Addr(), true
}

func (srv *Server) setListener(ln net.Listener) {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.listener = ln
}

func (srv *Server) clearListener() {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	srv.listener = nil
}
