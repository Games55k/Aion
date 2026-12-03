package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

const maxMessageBytes = 8 * 1024 * 1024 // 8 MiB per local RPC request

// Server exposes a Handler on a local Unix domain socket owned by the running GUI process.
type Server struct {
	socketPath string
	ln         net.Listener
	handler    *Handler

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

// StartServer listens on the Unix domain socket for dataDir.
// Callers must already hold the data directory's .aion.lock (via backend.Open).
func StartServer(dataDir string, handler *Handler) (*Server, error) {
	if handler == nil {
		return nil, errors.New("ipc handler is required")
	}
	sockPath, err := SocketPath(dataDir)
	if err != nil {
		return nil, err
	}
	if err := validateSocketPath(sockPath); err != nil {
		return nil, err
	}
	// Because the caller already owns .aion.lock, any existing socket file for this
	// dataDir is stale from a previous crashed process and safe to remove.
	if _, err := os.Lstat(sockPath); err == nil {
		if err := os.Remove(sockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove stale socket: %w", err)
		}
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("listen unix socket: %w", err)
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return nil, fmt.Errorf("chmod unix socket: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		socketPath: sockPath,
		ln:         ln,
		handler:    handler,
		ctx:        ctx,
		cancel:     cancel,
	}
	s.wg.Add(1)
	go s.acceptLoop()
	return s, nil
}

// SocketPath returns the active Unix domain socket path.
func (s *Server) SocketPath() string {
	if s == nil {
		return ""
	}
	return s.socketPath
}

func (s *Server) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if s.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.serveConn(c)
		}(conn)
	}
}

const (
	serverReadTimeout       = 30 * time.Second
	serverWriteTimeout      = 30 * time.Second
	serverErrorWriteTimeout = 5 * time.Second
)

func encodeRPCResponseLine(res any, callErr error) []byte {
	var rpcErr *RPCError
	if callErr != nil {
		rpcErr = encodeError(callErr)
	} else {
		payload, mErr := json.Marshal(res)
		if mErr != nil {
			rpcErr = &RPCError{Code: ErrCodeInternal, Message: mErr.Error()}
		} else {
			const (
				prefix = `{"result":`
				suffix = "}\n"
			)
			frame := make([]byte, 0, len(prefix)+len(payload)+len(suffix))
			frame = append(frame, prefix...)
			frame = append(frame, payload...)
			frame = append(frame, suffix...)
			return frame
		}
	}
	frame, err := json.Marshal(rpcResponse{Error: rpcErr})
	if err != nil {
		return []byte(`{"error":{"code":"internal","message":"failed to encode error response"}}` + "\n")
	}
	return append(frame, '\n')
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	stop := context.AfterFunc(s.ctx, func() { _ = conn.Close() })
	defer stop()
	reader := bufio.NewReaderSize(conn, 64*1024)

	for {
		_ = conn.SetReadDeadline(time.Now().Add(serverReadTimeout))
		line, err := readLineLimited(reader, maxMessageBytes)
		if err != nil {
			if errors.Is(err, io.EOF) || s.ctx.Err() != nil {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(serverErrorWriteTimeout))
			_, _ = conn.Write(encodeRPCResponseLine(nil, &RPCError{Code: ErrCodeInvalid, Message: err.Error()}))
			return
		}
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = conn.SetWriteDeadline(time.Now().Add(serverErrorWriteTimeout))
			_, _ = conn.Write(encodeRPCResponseLine(nil, &RPCError{Code: ErrCodeInvalid, Message: "invalid JSON request"}))
			return
		}
		res, callErr := s.handler.Call(s.ctx, req.Method, req.Params)
		frame := encodeRPCResponseLine(res, callErr)
		_ = conn.SetWriteDeadline(time.Now().Add(serverWriteTimeout))
		if _, err := conn.Write(frame); err != nil {
			return
		}
	}
}

// Close stops accepting new connections, cancels in-flight handlers, waits for
// active connections to close, and removes the socket file. Repeated calls are safe.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	s.once.Do(func() {
		s.cancel()
		if s.ln != nil {
			closeErr = s.ln.Close()
		}
		s.wg.Wait()
		if err := os.Remove(s.socketPath); err != nil && !errors.Is(err, os.ErrNotExist) && closeErr == nil {
			closeErr = err
		}
	})
	return closeErr
}

func readLineLimited(r *bufio.Reader, limit int) ([]byte, error) {
	var out []byte
	for {
		frag, isPrefix, err := r.ReadLine()
		if err != nil {
			if len(out) > 0 && errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, err
		}
		if len(out)+len(frag) > limit {
			return nil, errors.New("request exceeds maximum size")
		}
		out = append(out, frag...)
		if !isPrefix {
			return out, nil
		}
	}
}
