package lspserver

import (
	"encoding/json"

	"pagezero/internal/lsp"
)

// JSON-RPC and LSP error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeNotInitialized = -32002
	codeRequestFailed  = -32803
)

// rpcError is an answer that is an error. The text is for the person at the
// editor: it says what to do next.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

func failed(msg string) *rpcError { return &rpcError{Code: codeRequestFailed, Message: msg} }

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// Protocol structures, only the parts the server reads or writes.

type textDocumentID struct {
	URI string `json:"uri"`
}

type textDocumentPosition struct {
	TextDocument textDocumentID `json:"textDocument"`
	Position     lsp.Position   `json:"position"`
}

type location struct {
	URI   string    `json:"uri"`
	Range lsp.Range `json:"range"`
}

type markupContent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type hoverResult struct {
	Contents markupContent `json:"contents"`
	Range    *lsp.Range    `json:"range,omitempty"`
}

type textEdit struct {
	Range   lsp.Range `json:"range"`
	NewText string    `json:"newText"`
}

type workspaceEdit struct {
	Changes map[string][]textEdit `json:"changes"`
}

type diagnostic struct {
	Range    lsp.Range `json:"range"`
	Severity int       `json:"severity"`
	Source   string    `json:"source"`
	Code     string    `json:"code,omitempty"`
	Message  string    `json:"message"`
}

// Severities of the protocol.
const (
	sevError   = 1
	sevWarning = 2
	sevInfo    = 3
	sevHint    = 4
)

type documentSymbol struct {
	Name           string    `json:"name"`
	Detail         string    `json:"detail,omitempty"`
	Kind           int       `json:"kind"`
	Range          lsp.Range `json:"range"`
	SelectionRange lsp.Range `json:"selectionRange"`
}

type symbolInformation struct {
	Name          string   `json:"name"`
	Kind          int      `json:"kind"`
	Location      location `json:"location"`
	ContainerName string   `json:"containerName,omitempty"`
}

type completionItem struct {
	Label      string    `json:"label"`
	Kind       int       `json:"kind,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	FilterText string    `json:"filterText,omitempty"`
	TextEdit   *textEdit `json:"textEdit,omitempty"`
}

type inlayHint struct {
	Position     lsp.Position `json:"position"`
	Label        string       `json:"label"`
	PaddingLeft  bool         `json:"paddingLeft,omitempty"`
	PaddingRight bool         `json:"paddingRight,omitempty"`
	Tooltip      string       `json:"tooltip,omitempty"`
}
