package client

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ExtensionResponse preserves the server response without inventing counts or profile fields.
type ExtensionResponse struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Meta    *ResponseMeta   `json:"meta,omitempty"`
}

func (c *Client) UserProfile() (*ExtensionResponse, error) {
	return doGet[ExtensionResponse](c, "/open/api/v1/resource/user/profile", nil)
}
func (c *Client) GenerateUserProfile() (*ExtensionResponse, error) {
	return doPost[ExtensionResponse](c, "/open/api/v1/resource/user/profile/generate", struct{}{})
}

func (c *Client) MemoryAssets() (*ExtensionResponse, error) {
	return doGet[ExtensionResponse](c, "/open/api/v1/resource/user/memory-assets", nil)
}
func (c *Client) ListNoteTags(query string, page, pageSize int) (*ExtensionResponse, error) {
	if page < 1 || page > 100000 || pageSize < 1 || pageSize > 100 || utf8.RuneCountInString(query) > 64 {
		return nil, fmt.Errorf("invalid tag directory query or pagination")
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(pageSize)}}
	if query != "" {
		q.Set("query", query)
	}
	return doGet[ExtensionResponse](c, "/open/api/v1/resource/note/tags", q)
}

type NoteAppendRequest struct {
	NoteID          string `json:"note_id"`
	Content         string `json:"content"`
	ExpectedVersion int64  `json:"expected_version"`
	ClientRequestID string `json:"client_request_id"`
}

func (c *Client) NoteAppend(req NoteAppendRequest) (*ExtensionResponse, error) {
	id, err := strconv.ParseInt(req.NoteID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != req.NoteID {
		return nil, fmt.Errorf("note_id must be a positive decimal string")
	}
	if req.ExpectedVersion < 0 || req.ExpectedVersion > 9007199254740991 {
		return nil, fmt.Errorf("expected_version must be the safe integer version from note detail")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`).MatchString(req.ClientRequestID) {
		return nil, fmt.Errorf("client_request_id must be 1..128 letters, digits or ._:-")
	}
	if !utf8.ValidString(req.Content) || strings.TrimSpace(req.Content) == "" || strings.ContainsRune(req.Content, 0) || len(req.Content) > 1<<20 {
		return nil, fmt.Errorf("append content must be nonblank UTF-8, no NUL, at most 1 MiB")
	}
	// A write is sent once. Never fetch a newer version or generate a new request ID to retry.
	return doPost[ExtensionResponse](c, "/open/api/v1/resource/note/append", req)
}
