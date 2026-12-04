// Package mcp implements a minimal MCP (Model Context Protocol) server that
// exposes container operations as tools and resources over Streamable HTTP and
// SSE transports.
//
// The protocol layer speaks JSON-RPC 2.0 and supports the MCP methods used by
// major clients (Claude Code, Codex, Cursor, Kimi) — initialize, tools/list,
// tools/call, and (when configured) resources/list, resources/templates/list,
// and resources/read. Tool and resource definitions are registered by the
// caller (see NewContainerServer), keeping the protocol core transport-agnostic.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// JSON-RPC 2.0 standard error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// ResourceContent is a text or base64-encoded binary resource payload, used
// both in resources/read results and in embedded "resource" tool content blocks.
type ResourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// Content is a single piece of tool result content. MCP defines text, image,
// and embedded resource blocks; supporting all three lets binary downloads
// return native images to multimodal clients and binary blobs cleanly.
type Content struct {
	Type     string           `json:"type"`
	Text     string           `json:"text,omitempty"`
	Data     string           `json:"data,omitempty"`
	MimeType string           `json:"mimeType,omitempty"`
	Resource *ResourceContent `json:"resource,omitempty"`
}

// CallResult is the result payload of a tools/call request.
type CallResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// ToolAnnotations conveys behavioral hints to MCP clients (per MCP 2025-06-18).
type ToolAnnotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool `json:"openWorldHint,omitempty"`
}

// Resource describes a static readable resource advertised by resources/list.
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// ResourceTemplate describes a parameterized URI template advertised by
// resources/templates/list.
type ResourceTemplate struct {
	URITemplate string `json:"uriTemplate"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// ResourceReader resolves a resource URI into one or more ResourceContent blocks.
type ResourceReader func(ctx context.Context, uri string) ([]ResourceContent, error)

// Tool is a named, callable MCP tool backed by a Go handler.
type Tool struct {
	Name        string
	Description string
	// InputSchema is the JSON Schema for the tool's arguments, serialized as
	// RawMessage so it is embedded verbatim in the tools/list response.
	InputSchema json.RawMessage
	// Annotations carries optional MCP tool behavioral hints.
	Annotations *ToolAnnotations
	// Handler executes the tool. It receives the raw arguments object and must
	// return a CallResult (never a transport-level error — tool failures are
	// reported as IsError=true content, per the MCP spec).
	Handler func(ctx context.Context, args json.RawMessage) (*CallResult, error)
}

// Server is an MCP server with a fixed set of registered tools and optional
// resources.
type Server struct {
	name              string
	version           string
	tools             []Tool
	instructions      string
	resources         []Resource
	resourceTemplates []ResourceTemplate
	resourceReader    ResourceReader
	// onCall, when set, is invoked synchronously before each tools/call
	// dispatch. Callers use it to write an audit trail (which tool, on whose
	// behalf) since the transport otherwise has no visibility into individual
	// tool invocations — only that "some request" reached the token.
	onCall func(toolName string, args json.RawMessage)
}

// SetAuditHook registers a callback fired on every tools/call before the tool
// handler runs. fn must be safe to call from concurrent requests.
func (s *Server) SetAuditHook(fn func(toolName string, args json.RawMessage)) {
	s.onCall = fn
}

// NewServer builds a server with the given identity and tool set.
func NewServer(name, version string, tools []Tool) *Server {
	return &Server{name: name, version: version, tools: tools}
}

// WithInstructions adds server-level guidance returned during initialize.
func (s *Server) WithInstructions(instructions string) *Server {
	s.instructions = instructions
	return s
}

// WithResources registers MCP resources and templates and enables the
// resources/list, resources/templates/list, and resources/read methods.
func (s *Server) WithResources(resources []Resource, templates []ResourceTemplate, reader ResourceReader) *Server {
	s.resources = resources
	s.resourceTemplates = templates
	s.resourceReader = reader
	return s
}

func (s *Server) hasResources() bool {
	return s.resourceReader != nil || len(s.resources) > 0 || len(s.resourceTemplates) > 0
}

// rpcRequest is the JSON-RPC 2.0 request envelope.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// rpcResponse is the JSON-RPC 2.0 response envelope.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Handle parses a JSON-RPC request body and returns the response body. A nil
// response body signals a notification (a request without an id) that needs no
// reply. The HTTP status is always 200 for a well-formed request — errors are
// conveyed inside the JSON-RPC error object, per the spec.
func (s *Server) Handle(ctx context.Context, body []byte) ([]byte, int, bool) {
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		// Parse error: the request could not be decoded. Per the JSON-RPC spec
		// this is still a delivered response (id null), not a notification.
		resp := rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: codeParseError, Message: "Parse error"}}
		out, _ := json.Marshal(resp)
		return out, http.StatusOK, true
	}

	// A notification has no "id" (or a literal null). We still process it but
	// the caller does not need to write a body back.
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		return s.errorResponse(req.ID, codeInvalidRequest, "jsonrpc must be \"2.0\""), http.StatusOK, !isNotification
	}

	var result any
	switch req.Method {
	case "initialize":
		result = s.handleInitialize(req.Params)
	case "notifications/initialized":
		// Client confirms initialization completed. No response needed.
		return nil, http.StatusOK, false
	case "tools/list":
		result = s.handleToolsList()
	case "tools/call":
		r, err := s.handleToolsCall(ctx, req.Params)
		if err != nil {
			return s.errorResponse(req.ID, codeInternalError, err.Error()), http.StatusOK, !isNotification
		}
		result = r
	case "resources/list":
		if !s.hasResources() {
			return s.errorResponse(req.ID, codeMethodNotFound, "method not found: "+req.Method), http.StatusOK, !isNotification
		}
		res := s.resources
		if res == nil {
			res = []Resource{}
		}
		result = map[string]any{"resources": res}
	case "resources/templates/list":
		if !s.hasResources() {
			return s.errorResponse(req.ID, codeMethodNotFound, "method not found: "+req.Method), http.StatusOK, !isNotification
		}
		tpl := s.resourceTemplates
		if tpl == nil {
			tpl = []ResourceTemplate{}
		}
		result = map[string]any{"resourceTemplates": tpl}
	case "resources/read":
		if !s.hasResources() || s.resourceReader == nil {
			return s.errorResponse(req.ID, codeMethodNotFound, "method not found: "+req.Method), http.StatusOK, !isNotification
		}
		r, code, err := s.handleResourcesRead(ctx, req.Params)
		if err != nil {
			return s.errorResponse(req.ID, code, err.Error()), http.StatusOK, !isNotification
		}
		result = r
	case "ping":
		result = map[string]any{}
	default:
		return s.errorResponse(req.ID, codeMethodNotFound, "method not found: "+req.Method), http.StatusOK, !isNotification
	}

	if isNotification {
		return nil, http.StatusOK, false
	}
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
	out, err := json.Marshal(resp)
	if err != nil {
		return s.errorResponse(req.ID, codeInternalError, "marshal response: "+err.Error()), http.StatusOK, true
	}
	return out, http.StatusOK, true
}

func (s *Server) errorResponse(id json.RawMessage, code int, msg string) []byte {
	resp := rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
	out, _ := json.Marshal(resp)
	return out
}

// handleInitialize returns the server capabilities and protocol version agreed
// upon during the MCP handshake.
func (s *Server) handleInitialize(_ json.RawMessage) any {
	caps := map[string]any{
		"tools": map[string]any{
			"listChanged": false,
		},
	}
	if s.hasResources() {
		caps["resources"] = map[string]any{
			"subscribe":   false,
			"listChanged": false,
		}
	}
	out := map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    caps,
		"serverInfo": map[string]any{
			"name":    s.name,
			"version": s.version,
		},
	}
	if s.instructions != "" {
		out["instructions"] = s.instructions
	}
	return out
}

// toolListEntry is one element of the tools/list result.
type toolListEntry struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	InputSchema json.RawMessage  `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

func (s *Server) handleToolsList() any {
	entries := make([]toolListEntry, 0, len(s.tools))
	for _, t := range s.tools {
		schema := t.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		entries = append(entries, toolListEntry{
			Name: t.Name, Description: t.Description, InputSchema: schema, Annotations: t.Annotations,
		})
	}
	return map[string]any{"tools": entries}
}

type resourcesReadParams struct {
	URI string `json:"uri"`
}

func (s *Server) handleResourcesRead(ctx context.Context, params json.RawMessage) (any, int, error) {
	var p resourcesReadParams
	if err := json.Unmarshal(params, &p); err != nil || p.URI == "" {
		return nil, codeInvalidParams, fmt.Errorf("uri is required")
	}
	if s.onCall != nil {
		s.onCall("resources/read", params)
	}
	contents, err := s.resourceReader(ctx, p.URI)
	if err != nil {
		return nil, codeInternalError, err
	}
	if contents == nil {
		contents = []ResourceContent{}
	}
	return map[string]any{"contents": contents}, 0, nil
}

type toolsCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) handleToolsCall(ctx context.Context, params json.RawMessage) (*CallResult, error) {
	var p toolsCallParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid tools/call params: %w", err)
	}
	for _, t := range s.tools {
		if t.Name == p.Name {
			if s.onCall != nil {
				s.onCall(t.Name, p.Arguments)
			}
			res, err := t.Handler(ctx, p.Arguments)
			if err != nil {
				// Tool execution failure: surface it as an MCP error result
				// (IsError) so the client sees the message rather than a
				// transport error.
				return &CallResult{
					Content: []Content{{Type: "text", Text: err.Error()}},
					IsError: true,
				}, nil
			}
			if res == nil {
				return &CallResult{Content: []Content{{Type: "text", Text: "(no output)"}}}, nil
			}
			return res, nil
		}
	}
	return &CallResult{
		Content: []Content{{Type: "text", Text: "unknown tool: " + p.Name}},
		IsError: true,
	}, nil
}

// ServeHTTP implements http.Handler for the Streamable HTTP transport. It
// accepts a single JSON-RPC request per POST and writes the response back
// synchronously. SSE streaming is not implemented; this covers the common
// request/response interaction model used by MCP clients.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := readBody(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp, status, hasBody := s.Handle(r.Context(), body)
	if hasBody && resp != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(resp)
		return
	}
	// Notification: respond with 202 Accepted and no body.
	w.WriteHeader(http.StatusAccepted)
}
