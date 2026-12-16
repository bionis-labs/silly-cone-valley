package mcpgateway

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"slices"
	"sort"
)

const (
	codeParse    = -32700
	codeMethod   = -32601
	codeParams   = -32602
	codeInternal = -32603
)

type request struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id,omitzero"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params,omitzero"`
}

type response struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Result  any            `json:"result,omitzero"`
	Error   *rpcError      `json:"error,omitzero"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolView struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema jsontext.Value `json:"inputSchema"`
}

type callParams struct {
	Name      string         `json:"name"`
	Arguments jsontext.Value `json:"arguments,omitzero"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (g *Gateway) serveMCP(w http.ResponseWriter, r *http.Request) {
	tools, ok := g.toolsFor(bearer(r))
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
		g.post(w, r, tools)
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
	default:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "this server answers POST only", http.StatusMethodNotAllowed)
	}
}

func (g *Gateway) post(w http.ResponseWriter, r *http.Request, tools map[string]Tool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var req request
	if err == nil {
		err = json.Unmarshal(body, &req)
	}
	if err != nil {
		reply(w, response{JSONRPC: "2.0", ID: jsontext.Value("null"), Error: &rpcError{Code: codeParse, Message: "the body is not a JSON-RPC request"}})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	res := response{JSONRPC: "2.0", ID: req.ID}
	res.Result, res.Error = g.dispatch(r, req, tools)
	reply(w, res)
}

func (g *Gateway) dispatch(r *http.Request, req request, tools map[string]Tool) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return initialize(req.Params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": listing(tools)}, nil
	case "tools/call":
		return g.call(r, req.Params, tools)
	default:
		return nil, &rpcError{Code: codeMethod, Message: "method not supported: " + req.Method}
	}
}

func initialize(params jsontext.Value) any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	version := defaultProtocol
	if slices.Contains(supportedProtocols, p.ProtocolVersion) {
		version = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": serverName, "version": "0.1.0"},
	}
}

func listing(tools map[string]Tool) []toolView {
	out := make([]toolView, 0, len(tools))
	for _, t := range tools {
		schema := t.InputSchema
		if len(schema) == 0 {
			schema = jsontext.Value(`{"type":"object"}`)
		}
		out = append(out, toolView{Name: t.Name, Description: t.Description, InputSchema: schema})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (g *Gateway) call(r *http.Request, params jsontext.Value, tools map[string]Tool) (any, *rpcError) {
	var p callParams
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeParams, Message: "tools/call needs a tool name"}
	}
	tool, ok := tools[p.Name]
	if !ok {
		return nil, &rpcError{Code: codeParams, Message: "unknown tool " + p.Name}
	}
	args := p.Arguments
	if len(args) == 0 {
		args = jsontext.Value("{}")
	}
	result, err := tool.Call(r.Context(), args)
	if err != nil {
		g.log.ErrorContext(r.Context(), "mcpgateway: a tool failed", "tool", p.Name, "error", err)
		return nil, &rpcError{Code: codeInternal, Message: "the tool failed, the owner can see why in the engine log"}
	}
	return map[string]any{"content": []contentBlock{{Type: "text", Text: result.Text}}, "isError": result.IsError}, nil
}

func reply(w http.ResponseWriter, res response) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, res)
}
