// Package mcp implements Aion's local stdio Model Context Protocol (MCP) server.
package mcp

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"aion/ipc"
)

const (
	defaultProtocolVersion = "2025-03-26"
	maxFrameBytes          = 8 * 1024 * 1024
	errParse               = -32700
	errInvalidRequest      = -32600
	errMethodNotFound      = -32601
	errInvalidParams       = -32602
	serverInstructions     = "Aion is a local-first macOS and Windows personal workbench with Projects/Kanban Tasks and Job Applications (求职). " +
		"Start with get_workspace_summary to inspect active projects and job applications before creating items. " +
		"All update_* tools perform partial updates (omitted fields are preserved; when editing subtasks, read get_task first and preserve existing subtask id values). " +
		"All dates use YYYY-MM-DD (local calendar date). " +
		"For job timelines, use change_job_stage to advance the current stage, add_job_note for notes without stage change, backfill_job_stage for historical stages without overwriting current progress, and close_job_application (with stage_override='offer' for offer outcomes if needed) / reopen_job_application for lifecycle transitions. " +
		"Deletions are soft-deletes into Trash and can be undone with restore_trash_item."
)

var supportedProtocolVersions = map[string]bool{"2025-06-18": true, "2025-03-26": true, "2024-11-05": true}

type Caller interface {
	Call(ctx context.Context, method string, params any) (json.RawMessage, error)
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Server struct {
	caller   Caller
	info     ServerInfo
	tools    []toolSpec
	toolByID map[string]toolSpec
}

func NewServer(caller Caller, info ServerInfo) *Server {
	info.Name, info.Version = cmp.Or(strings.TrimSpace(info.Name), "aion"), cmp.Or(strings.TrimSpace(info.Version), "dev")
	tools := builtinTools()
	byID := make(map[string]toolSpec, len(tools))
	for _, t := range tools {
		byID[t.Name] = t
	}
	return &Server{caller: caller, info: info, tools: tools, toolByID: byID}
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func rpcErrResp(id json.RawMessage, code int, msg string) jsonRPCResponse {
	return jsonRPCResponse{JSONRPC: "2.0", ID: id, Error: &jsonRPCError{Code: code, Message: msg}}
}

func (s *Server) Serve(ctx context.Context, in io.ReadCloser, out io.Writer) error {
	defer context.AfterFunc(ctx, func() { _ = in.Close() })()
	reader, encoder := bufio.NewReaderSize(in, 64*1024), json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := ipc.ReadLineLimited(reader, maxFrameBytes)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		var req jsonRPCRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = encoder.Encode(rpcErrResp(json.RawMessage("null"), errParse, "parse error: "+err.Error()))
			continue
		}
		isNotif := len(bytes.TrimSpace(req.ID)) == 0
		if req.JSONRPC != "" && req.JSONRPC != "2.0" {
			if !isNotif {
				_ = encoder.Encode(rpcErrResp(req.ID, errInvalidRequest, "unsupported jsonrpc version"))
			}
			continue
		}
		if resp, reply := s.handleRequest(ctx, req, isNotif); reply {
			if err := encoder.Encode(resp); err != nil {
				return err
			}
		}
	}
}

func (s *Server) handleRequest(ctx context.Context, req jsonRPCRequest, isNotif bool) (jsonRPCResponse, bool) {
	if isNotif || strings.HasPrefix(req.Method, "notifications/") {
		return jsonRPCResponse{}, false
	}
	okResp := func(result any) (jsonRPCResponse, bool) {
		return jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: result}, true
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		proto := defaultProtocolVersion
		if supportedProtocolVersions[p.ProtocolVersion] {
			proto = p.ProtocolVersion
		}
		return okResp(M{
			"protocolVersion": proto, "capabilities": M{"tools": M{"listChanged": false}},
			"serverInfo": s.info, "instructions": serverInstructions,
		})
	case "ping":
		return okResp(M{})
	case "tools/list":
		return okResp(M{"tools": s.tools})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
			return rpcErrResp(req.ID, errInvalidParams, "tools/call requires name and optional arguments object"), true
		}
		spec, ok := s.toolByID[p.Name]
		if !ok {
			return rpcErrResp(req.ID, errInvalidParams, fmt.Sprintf("unknown tool %q", p.Name)), true
		}
		args := json.RawMessage(bytes.TrimSpace(p.Arguments))
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		rawRes, callErr := s.caller.Call(ctx, spec.ipcMethod, args)
		text, isErr := prettyJSON(rawRes), false
		if callErr != nil {
			text, isErr = callErr.Error(), true
		}
		return okResp(M{"content": []M{{"type": "text", "text": text}}, "isError": isErr})
	case "resources/list":
		return okResp(M{"resources": []any{}})
	case "prompts/list":
		return okResp(M{"prompts": []any{}})
	default:
		return rpcErrResp(req.ID, errMethodNotFound, fmt.Sprintf("method %q not found", req.Method)), true
	}
}

func prettyJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") != nil {
		return string(raw)
	}
	return buf.String()
}
