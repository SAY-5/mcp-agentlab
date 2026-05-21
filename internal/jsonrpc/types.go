// Package jsonrpc implements a minimal JSON-RPC 2.0 client over a duplex
// stream. The transport assumed by AgentLab is newline-delimited JSON on
// stdin/stdout of a subprocess (MCP-style stdio).
package jsonrpc

import "encoding/json"

// Standard JSON-RPC 2.0 error codes plus AgentLab tool codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603

	// AgentLab-specific codes (server reserved range -32000..-32099).
	CodeSchemaValidation = -32001
	CodePermanentTool    = -32002
)

// Request is a JSON-RPC 2.0 request envelope.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response envelope. Exactly one of Result or
// Error will be populated for a well-formed peer.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is the JSON-RPC 2.0 error object.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// IsTransient reports whether the error should be retried.
func (e *Error) IsTransient() bool {
	if e == nil {
		return false
	}
	switch e.Code {
	case CodeInternalError:
		return true
	default:
		return false
	}
}
