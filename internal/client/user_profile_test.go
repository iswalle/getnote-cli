package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestProfileAndStatsUseSeparateReadRoutes(t *testing.T) {
	var paths []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Method != "GET" || r.URL.RawQuery != "" {
			t.Error("unexpected request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true,"data":{"profile_available":false,"profile_unavailable_reason":"not_generated"}}`))
	}))
	defer s.Close()
	t.Setenv("GETNOTE_API_URL", s.URL)
	c := New("")
	if _, e := c.UserProfile(); e != nil {
		t.Fatal(e)
	}
	if _, e := c.MemoryAssets(); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(paths, []string{"/open/api/v1/resource/user/profile", "/open/api/v1/resource/user/memory-assets"}) {
		t.Fatal(paths)
	}
}
func TestGenerateUserProfileSendsOnePost(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "{}" || r.Method != http.MethodPost ||
			r.URL.Path != "/open/api/v1/resource/user/profile/generate" || r.URL.RawQuery != "" {
			t.Errorf("unexpected generation request: %s %s %q (%v)", r.Method, r.URL, body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"success":false,"error":{"code":10202,"reason":"qps_exceeded","message":"limited","retryable":true,"rate_limit_detail":{"dimension":"qps","retryable":true,"request_execution":"not_started","retry_action":"retry_same_operation"}}}`))
	}))
	defer s.Close()
	t.Setenv("GETNOTE_API_URL", s.URL)
	if _, err := New("").GenerateUserProfile(); err == nil {
		t.Fatal("expected rate limit error")
	}
	if calls != 1 {
		t.Fatalf("expected one generation request, got %d", calls)
	}
}

func TestAppendConflictDoesNotReadOrRetry(t *testing.T) {
	calls := 0
	want := NoteAppendRequest{NoteID: "1922071641760757698", Content: "\n新增进展\n", ExpectedVersion: 0, ClientRequestID: "progress:123"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var got NoteAppendRequest
		json.NewDecoder(r.Body).Decode(&got)
		if got != want || r.Method != "POST" || r.URL.Path != "/open/api/v1/resource/note/append" {
			t.Errorf("unexpected request %#v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(409)
		w.Write([]byte(`{"success":false,"error":{"code":10000,"reason":"note_version_conflict","message":"conflict"}}`))
	}))
	defer s.Close()
	t.Setenv("GETNOTE_API_URL", s.URL)
	if _, e := New("").NoteAppend(want); e == nil {
		t.Fatal("conflict accepted")
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	for _, bad := range []NoteAppendRequest{{NoteID: "01"}, {NoteID: want.NoteID, Content: "x", ExpectedVersion: -1, ClientRequestID: "a"}, {NoteID: want.NoteID, Content: "x", ClientRequestID: "中文"}, {NoteID: want.NoteID, Content: strings.Repeat("x", 1048577), ClientRequestID: "a"}} {
		if _, e := New("").NoteAppend(bad); e == nil {
			t.Fatal("invalid append accepted")
		}
	}
	if calls != 1 {
		t.Fatal("invalid request reached network")
	}
}
func TestTitleTagLiteralAndIntersection(t *testing.T) {
	q, f, e := (DiscoveryOptions{Title: " 100%_周报 ", TagID: "9"}).values()
	if e != nil {
		t.Fatal(e)
	}
	if q.Get("title") != " 100%_周报 " || f["title_match"] != "exact" || f["tag_id"] != "9" {
		t.Fatal(q, f)
	}
	for _, o := range []DiscoveryOptions{{TitleMatch: "prefix"}, {Title: " "}, {Title: "x", TitleMatch: "regex"}, {TagID: "工作"}, {TagID: "9", CourseID: "123"}} {
		if _, _, e := o.values(); e == nil {
			t.Fatal("invalid filter accepted", o)
		}
	}
}
