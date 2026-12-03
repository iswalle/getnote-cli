package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompactContractAndLegacyOptIn(t *testing.T) {
	for _, mode := range []string{"ok", "missing_cap", "ignored", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var body BatchDetailOptions
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body.ResponseMode != "compact" || len(body.IDs) != 1 || body.IDs[0] != "9007199254740993" {
					t.Errorf("request changed: %+v", body)
				}
				caps := []string{"note.batch_detail.v1", "response.compact.v1"}
				if mode == "missing_cap" {
					caps = caps[:1]
				}
				data := map[string]any{"response_mode": "compact", "max_response_bytes": 18432, "response_budget_scope": "data_utf8_json", "items": []any{map[string]any{"note_id": "9007199254740993", "status": "deferred_budget"}}, "pending_ids": []string{"9007199254740993"}, "partial": true, "total_chars": 0}
				if mode == "ignored" {
					delete(data, "response_mode")
				}
				if mode == "oversized" {
					data["padding"] = strings.Repeat("中", 7000)
				}
				json.NewEncoder(w).Encode(map[string]any{"success": true, "meta": map[string]any{"capabilities": caps}, "data": data})
			}))
			defer s.Close()
			t.Setenv("GETNOTE_API_URL", s.URL)
			result, err := New("").NotesBatch(BatchDetailOptions{IDs: []string{"9007199254740993"}, ResponseMode: "compact", MaxTotalChars: 8000})
			if (err == nil) != (mode == "ok") {
				t.Fatalf("%s: %v", mode, err)
			}
			if calls != 1 {
				t.Fatalf("unexpected fallback or retry: %d", calls)
			}
			if err == nil && (result.Data.ResponseMode != "compact" || len(result.Data.PendingIDs) != 1 || result.Data.PendingIDs[0] != "9007199254740993") {
				t.Fatalf("lost compact metadata: %+v", result)
			}
		})
	}
	req, _ := http.NewRequest("GET", "https://example.test/list", nil)
	if err := verifyCompactRequest(req, []byte(`{"success":true,"data":{"legacy":true}}`)); err != nil {
		t.Fatal("legacy contract changed", err)
	}
	opts := DiscoveryOptions{ResponseMode: "compact", Source: "dedao", PageSize: 10, Cursor: "opaque"}
	q, filters, err := opts.values()
	if err != nil || q.Get("response_mode") != "compact" || q.Get("cursor") != "opaque" || filters["response_mode"] != "" || filters["source"] != "dedao" {
		t.Fatalf("mode polluted filters: %v %v %v", q, filters, err)
	}
}

func TestCompactOutputIsAtomicAndCountsEscapedUTF8(t *testing.T) {
	var out bytes.Buffer
	value := map[string]any{"note_id": "9007199254740993", "text": strings.Repeat("中😀\"\n", 1000)}
	if err := EncodeCompact(&out, value); err != nil {
		t.Fatal(err)
	}
	if out.Len() > 40*1024 || !json.Valid(bytes.TrimSpace(out.Bytes())) {
		t.Fatal("invalid compact output")
	}
	out.Reset()
	value["text"] = strings.Repeat("中😀\"\n", 5000)
	if err := EncodeCompact(&out, value); err == nil || out.Len() != 0 {
		t.Fatal("oversized result emitted partial success")
	}
}
