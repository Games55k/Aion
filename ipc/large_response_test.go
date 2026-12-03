package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"

	"aion/backend"
	"aion/backend/jobapplications"
)

// Large legitimate list responses must be identical through a live socket and offline per-call routing.
func TestLargeResponseLiveAndOffline(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	app, err := backend.Open(ctx, backend.Options{DataDir: root, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	for range 9 {
		if _, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{CompanyName: "large", PositionName: "engineer", Notes: strings.Repeat("x", 1024*1024)}); err != nil {
			t.Fatal(err)
		}
	}
	server, err := StartServer(root, NewHandler(app, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	router, err := NewRouter(RouterOptions{DataDir: root})
	if err != nil {
		t.Fatal(err)
	}
	online, err := router.Call(ctx, MethodJobsList, ListJobsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(online) <= maxMessageBytes {
		t.Fatalf("fixture too small: %d", len(online))
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	offline, err := router.Call(ctx, MethodJobsList, ListJobsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(online, offline) {
		t.Fatal("online/offline response differs")
	}
	reopened, err := backend.Open(ctx, backend.Options{DataDir: root, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
}

// Removing the response limit must retain the request bound and reject truncated JSON without offline fallback.
func TestRequestLimitAndIncompleteResponse(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		root := t.TempDir()
		app, err := backend.Open(context.Background(), backend.Options{DataDir: root, DisableScheduler: true})
		if err != nil {
			t.Fatal(err)
		}
		defer app.Close()
		server, err := StartServer(root, NewHandler(app, nil))
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		conn, err := net.Dial("unix", server.SocketPath())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		done := make(chan struct{})
		go func() { defer close(done); _, _ = io.WriteString(conn, strings.Repeat("x", maxMessageBytes+1)+"\n") }()
		var response rpcResponse
		if err := json.NewDecoder(conn).Decode(&response); err != nil {
			t.Fatal(err)
		}
		if response.Error == nil || response.Error.Code != ErrCodeInvalid {
			t.Fatalf("response=%+v", response)
		}
		_ = conn.Close()
		<-done
	})
	t.Run("truncated", func(t *testing.T) {
		root := t.TempDir()
		path, err := SocketPath(root)
		if err != nil {
			t.Fatal(err)
		}
		listener, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		done := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()
			var req rpcRequest
			err = json.NewDecoder(conn).Decode(&req)
			if err == nil {
				_, err = io.WriteString(conn, `{"result":{"applications":[`)
			}
			done <- err
		}()
		router, err := NewRouter(RouterOptions{DataDir: root})
		if err != nil {
			t.Fatal(err)
		}
		_, err = router.Call(context.Background(), MethodJobsList, nil)
		if err == nil || !strings.Contains(err.Error(), "decode ipc response") {
			t.Fatalf("error=%v", err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

// Pre-encoding IPC responses must produce valid newline-delimited rpcResponse frames
// matching offline json.Marshal output (including HTML characters) and error envelopes.
func TestEncodeRPCResponseLineParityAndErrors(t *testing.T) {
	sample := map[string]string{"html": "<b>a & b</b>"}
	wantPayload, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	line := encodeRPCResponseLine(sample, nil)
	if !bytes.HasSuffix(line, []byte("\n")) {
		t.Fatalf("expected newline terminator, got %q", line)
	}
	var got rpcResponse
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("unmarshal encoded line: %v", err)
	}
	if got.Error != nil || !bytes.Equal(got.Result, wantPayload) {
		t.Fatalf("got=%+v wantPayload=%s", got, wantPayload)
	}

	errLine := encodeRPCResponseLine(nil, &RPCError{Code: ErrCodeInvalid, Message: "bad input"})
	if !bytes.HasSuffix(errLine, []byte("\n")) {
		t.Fatalf("expected newline terminator on error line, got %q", errLine)
	}
	var gotErr rpcResponse
	if err := json.Unmarshal(errLine, &gotErr); err != nil {
		t.Fatalf("unmarshal error line: %v", err)
	}
	if gotErr.Error == nil || gotErr.Error.Code != ErrCodeInvalid || gotErr.Error.Message != "bad input" {
		t.Fatalf("unexpected error envelope: %+v", gotErr)
	}
}
