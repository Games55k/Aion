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
	"time"

	"aion/backend"
)

type Router struct {
	dataDir      string
	now          func() time.Time
	retryTimeout time.Duration
}

type RouterOptions struct {
	DataDir      string
	Now          func() time.Time
	RetryTimeout time.Duration
}

func NewRouter(opts RouterOptions) (*Router, error) {
	dir := opts.DataDir
	if dir == "" {
		var err error
		if dir, err = backend.DefaultDataDir(); err != nil {
			return nil, err
		}
	}
	timeout := opts.RetryTimeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &Router{dataDir: dir, now: opts.Now, retryTimeout: timeout}, nil
}

func (r *Router) DataDir() string { return r.dataDir }

func (r *Router) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	var rawParams json.RawMessage
	if params != nil {
		if raw, ok := params.(json.RawMessage); ok {
			rawParams = raw
		} else {
			b, err := json.Marshal(params)
			if err != nil {
				return nil, fmt.Errorf("%w: marshal params: %v", &RPCError{Code: ErrCodeInvalid, Message: err.Error()}, err)
			}
			rawParams = b
		}
	}
	sockPath, err := SocketPath(r.dataDir)
	if err != nil {
		return nil, err
	}
	deadline, backoff := time.Now().Add(r.retryTimeout), 20*time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if res, unavailable, callErr := callViaSocket(ctx, sockPath, method, rawParams); !unavailable {
			return res, callErr
		}
		app, openErr := backend.Open(ctx, backend.Options{DataDir: r.dataDir, DisableScheduler: true, Now: r.now})
		if openErr == nil {
			val, execErr := NewHandler(app, nil).Call(ctx, method, rawParams)
			closeErr := app.Close()
			if execErr != nil {
				return nil, execErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
			return json.Marshal(val)
		}
		if !isLockBusyError(openErr) || time.Now().After(deadline) {
			return nil, openErr
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 150*time.Millisecond)
	}
}

func callViaSocket(ctx context.Context, sockPath, method string, rawParams json.RawMessage) (json.RawMessage, bool, error) {
	if err := validateSocketPath(sockPath); err != nil {
		return nil, errors.Is(err, os.ErrNotExist), err
	}
	conn, err := (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext(ctx, "unix", sockPath)
	if err != nil {
		return nil, isSocketUnavailable(err), err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}
	reqBytes, err := json.Marshal(rpcRequest{Method: method, Params: rawParams})
	if err != nil {
		return nil, false, err
	}
	if _, err := conn.Write(append(reqBytes, '\n')); err != nil {
		return nil, false, err
	}
	line, err := bufio.NewReaderSize(conn, 64*1024).ReadBytes('\n')
	if err != nil && (!errors.Is(err, io.EOF) || len(line) == 0) {
		return nil, false, fmt.Errorf("decode ipc response: %w", err)
	}
	var resp rpcResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, false, fmt.Errorf("decode ipc response: %w", err)
	}
	if resp.Error != nil {
		return nil, false, resp.Error
	}
	return resp.Result, false, nil
}
