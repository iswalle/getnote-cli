package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNoteIncludeIsNotAFilter(t *testing.T) {
	const include = "classification,read_status"
	const note = `{"note_id":"123","source":"vendor_moan","classification":{"source":"recording_station"}}`
	t.Setenv("GETNOTE_API_KEY", "test-key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("include") != include {
			t.Errorf("missing include")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/open/api/v1/resource/note/list":
			w.Write([]byte(`{"success":true,"meta":{"capabilities":["pagination.v1"]},"data":{"notes":[` + note + `],"pagination":{"mode":"cursor","page_size":1,"returned_count":1,"has_more":true,"next_cursor":"d1.keep"},"applied_filters":{}}}`))
		case "/open/api/v1/resource/note/detail":
			w.Write([]byte(`{"success":true,"data":{"note":` + note + `,"partial":true,"warnings":["children_count_unavailable"]}}`))
		default:
			t.Error("unexpected path")
		}
	}))
	defer server.Close()
	t.Setenv("GETNOTE_API_URL", server.URL)
	c := New("")
	page, err := c.NoteListWithOptions(DiscoveryOptions{Include: include, PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Data.Cursor != "d1.keep" || len(page.Data.AppliedFilters) != 0 {
		t.Fatal("cursor or filters changed")
	}
	detail, err := c.NoteGetWithInclude("123", include)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Data.Partial || len(detail.Data.Warnings) != 1 {
		t.Fatal("missing partial status")
	}
	for _, v := range []any{page, detail} {
		b, err := json.Marshal(v)
		if err != nil || !strings.Contains(string(b), "recording_station") || !strings.Contains(string(b), "vendor_moan") {
			t.Fatal("missing public or legacy field")
		}
	}
	if _, err = c.NoteGetWithInclude("123", "unsupported"); err == nil {
		t.Error("invalid selection accepted")
	}
}
