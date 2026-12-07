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

const (
	maxMessageBytes         = 8 * 1024 * 1024
	serverReadTimeout       = 30 * time.Second
	serverWriteTimeout      = 30 * time.Second
	serverErrorWriteTimeout = 5 * time.Second
)

type Server struct {
	socketPath string
	ln         net.Listener
	handler    *Handler
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	once       sync.Once
}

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
	s := &Server{socketPath: sockPath, ln: ln, handler: handler, ctx: ctx, cancel: cancel}
	s.wg.Add(1)
	go s.acceptLoop()
	return s, nil
}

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
		go func(c net.Conn) { defer s.wg.Done(); s.serveConn(c) }(conn)
	}
}

func encodeRPCResponseLine(res any, callErr error) []byte {
	var rpcErr *RPCError
	if callErr != nil {
		rpcErr = encodeError(callErr)
	} else if payload, err := json.Marshal(res); err != nil {
		rpcErr = &RPCError{Code: ErrCodeInternal, Message: err.Error()}
	} else {
		frame := make([]byte, 0, len(payload)+12)
		frame = append(frame, `{"result":`...)
		frame = append(frame, payload...)
		return append(frame, "}\n"...)
	}
	frame, err := json.Marshal(rpcResponse{Error: rpcErr})
	if err != nil {
		return []byte(`{"error":{"code":"internal","message":"failed to encode error response"}}` + "\n")
	}
	return append(frame, '\n')
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	defer context.AfterFunc(s.ctx, func() { _ = conn.Close() })()
	reader := bufio.NewReaderSize(conn, 64*1024)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(serverReadTimeout))
		line, err := ReadLineLimited(reader, maxMessageBytes)
		if err != nil {
			if !errors.Is(err, io.EOF) && s.ctx.Err() == nil {
				_ = conn.SetWriteDeadline(time.Now().Add(serverErrorWriteTimeout))
				_, _ = conn.Write(encodeRPCResponseLine(nil, &RPCError{Code: ErrCodeInvalid, Message: err.Error()}))
			}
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
		_ = conn.SetWriteDeadline(time.Now().Add(serverWriteTimeout))
		if _, err := conn.Write(encodeRPCResponseLine(res, callErr)); err != nil {
			return
		}
	}
}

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

func ReadLineLimited(r *bufio.Reader, limit int) ([]byte, error) {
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
