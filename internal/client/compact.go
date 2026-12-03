package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type CompactFields struct {
	ResponseMode        string `json:"response_mode,omitempty"`
	MaxResponseBytes    int    `json:"max_response_bytes,omitempty"`
	ResponseBudgetScope string `json:"response_budget_scope,omitempty"`
}

func verifyCompactRequest(req *http.Request, raw []byte) error {
	mode := req.URL.Query().Get("response_mode")
	if req.Method == "POST" && req.GetBody != nil {
		b, e := req.GetBody()
		if e != nil {
			return e
		}
		var v CompactFields
		e = json.NewDecoder(b).Decode(&v)
		b.Close()
		if e == nil {
			mode = v.ResponseMode
		}
	}
	if mode != "compact" {
		return nil
	}
	var env struct {
		Meta *ResponseMeta   `json:"meta"`
		Data json.RawMessage `json:"data"`
	}
	var data CompactFields
	if json.Unmarshal(raw, &env) != nil || json.Unmarshal(env.Data, &data) != nil {
		return fmt.Errorf("invalid compact response")
	}
	if requireCapabilities(env.Meta, "response.compact.v1") != nil || data.ResponseMode != "compact" || data.MaxResponseBytes != 18432 || data.ResponseBudgetScope != "data_utf8_json" {
		return fmt.Errorf("server did not acknowledge response.compact.v1; do not retry without compact")
	}
	compact, e := json.Marshal(env.Data)
	if e != nil || len(compact) > 18432 {
		return fmt.Errorf("server exceeded compact UTF-8 data budget")
	}
	return nil
}

// The CLI envelope and decorations are included. Never write a partial JSON result.
func EncodeCompact(w io.Writer, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b)+1 > 40*1024 {
		return fmt.Errorf("compact output exceeds 40 KiB; use smaller pages preserving filters or outline/section reads; result not read completely")
	}
	b = append(b, '\n')
	_, e = w.Write(b)
	return e
}
