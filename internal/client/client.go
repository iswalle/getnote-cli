// Package client provides an HTTP client for the getnote API.
package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/iswalle/getnote-cli/internal/config"
)

// MembershipPurchaseURL is the CLI-specific OpenAPI membership purchase channel.
const MembershipPurchaseURL = "https://www.biji.com/checkout?product_alias=9Ab36BB3ZD&spm=openapi_cli"

// StringID accepts snowflake IDs returned by the API as either JSON strings or
// JSON numbers, but always marshals them as strings. This keeps structured CLI
// output safe for JavaScript and other runtimes whose number type cannot
// represent every 64-bit integer exactly.
type StringID string

func (id StringID) String() string {
	return string(id)
}

func (id StringID) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(id))
}

func (id *StringID) UnmarshalJSON(data []byte) error {
	value := strings.TrimSpace(string(data))
	if value == "" || value == "null" {
		*id = ""
		return nil
	}
	if strings.HasPrefix(value, `"`) {
		var decoded string
		if err := json.Unmarshal(data, &decoded); err != nil {
			return err
		}
		*id = StringID(decoded)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return fmt.Errorf("invalid ID %q: %w", value, err)
	}
	*id = StringID(number.String())
	return nil
}

// APIError represents an error returned by the API.
type APIError struct {
	Code              int             `json:"code"`
	Message           string          `json:"message"`
	Reason            string          `json:"reason"`
	Retryable         bool            `json:"retryable"`
	Field             string          `json:"field,omitempty"`
	Constraint        string          `json:"constraint,omitempty"`
	ExpectedType      string          `json:"expected_type,omitempty"`
	MembershipURL     string          `json:"membership_url,omitempty"`
	SupportedValues   []string        `json:"supported_values,omitempty"`
	RetryAfterSeconds *int64          `json:"retry_after_seconds,omitempty"`
	RateLimitDetail   json.RawMessage `json:"rate_limit_detail,omitempty"`
}

// RequestError is returned whenever the API envelope reports success=false,
// including legacy endpoints that still use HTTP 200 for business failures.
type RequestError struct {
	APIError
	RequestID  string
	StatusCode int
}

func (e *RequestError) Error() string {
	parts := []string{fmt.Sprintf("API error %d", e.Code)}
	if e.Reason != "" {
		parts = append(parts, e.Reason)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	if e.Field != "" {
		parts = append(parts, "field="+e.Field)
	}
	if len(e.SupportedValues) > 0 {
		parts = append(parts, "supported_values="+strings.Join(e.SupportedValues, ","))
	}
	if e.RetryAfterSeconds != nil {
		parts = append(parts, fmt.Sprintf("retry_after_seconds=%d", *e.RetryAfterSeconds))
	}
	if e.RequestID != "" {
		parts = append(parts, "request_id="+e.RequestID)
	}
	return strings.Join(parts, ": ")
}

// Client is an HTTP client for the getnote API.
type Client struct {
	baseURL    string
	webBaseURL string
	apiKey     string
	clientID   string
	httpClient *http.Client
}

// New creates a new API client. It resolves the base URL in priority order:
//  1. GETNOTE_API_URL environment variable
//  2. envTarget ("dev" uses a dev URL)
//  3. Default production URL
func New(envTarget string) *Client {
	baseURL := config.DefaultAPIBaseURL
	if v := os.Getenv("GETNOTE_API_URL"); v != "" {
		baseURL = normalizeAPIHost(v)
	} else if envTarget == "dev" {
		baseURL = "http://entree.dev.didatrip.com"
	}

	cfg := config.Get()

	// API key priority: flag (passed via root cmd override) > env var > config file
	apiKey := cfg.APIKey
	if v := os.Getenv("GETNOTE_API_KEY"); v != "" {
		apiKey = v
	}

	// Client ID priority: env var > config file > default
	clientID := cfg.ClientID
	if v := os.Getenv("GETNOTE_CLIENT_ID"); v != "" {
		clientID = v
	}

	webBaseURL := strings.TrimRight(os.Getenv("GETNOTE_WEB_URL"), "/")
	if webBaseURL == "" {
		webBaseURL = webURLForAPI(baseURL)
	}

	return &Client{
		baseURL:    baseURL,
		webBaseURL: webBaseURL,
		apiKey:     apiKey,
		clientID:   clientID,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func webURLForAPI(apiURL string) string {
	value := strings.ToLower(apiURL)
	if strings.Contains(value, "dev.didatrip.com") || strings.Contains(value, "openapi-dev.biji.com") {
		return "http://biji.dev.didatrip.com"
	}
	return "https://www.biji.com"
}

// NoteURL returns the environment-correct browser URL for a note.
func (c *Client) NoteURL(noteID string) string {
	if noteID == "" {
		return ""
	}
	return c.webBaseURL + "/note/" + noteID
}

func normalizeAPIHost(value string) string {
	baseURL := strings.TrimRight(value, "/")
	baseURL = strings.TrimSuffix(baseURL, "/open/api/v1")
	baseURL = strings.TrimSuffix(baseURL, "/open")
	return baseURL
}

// ---------------------------------------------------------------------------
// Note API
// ---------------------------------------------------------------------------

// NoteTag represents a tag on a note.
type NoteTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // system | manual | ai
}

// Note represents a single note item.
// Tags can be []string (kb/notes API) or []NoteTag (note/list API);
// use TagNames() to get plain tag names regardless of format.
type Note struct {
	DiscoveryNoteFields
	rawFields map[string]json.RawMessage
	ID        StringID          `json:"id"`
	NoteID    string            `json:"note_id"`
	NoteURL   string            `json:"note_url,omitempty"`
	Title     string            `json:"title"`
	Content   string            `json:"content"`
	NoteType  string            `json:"note_type"`
	CreatedAt string            `json:"created_at"`
	UpdatedAt string            `json:"updated_at"`
	Tags      []json.RawMessage `json:"tags"`
	WebPage   *struct {
		URL     string `json:"url"`
		Excerpt string `json:"excerpt"`
		Content string `json:"content"` // 链接笔记原文全文
	} `json:"web_page,omitempty"`
	Audio *struct {
		Original   string          `json:"original"` // 录音转写原文
		PlayURL    string          `json:"play_url,omitempty"`
		Duration   int64           `json:"duration,omitempty"`
		Transcript string          `json:"transcript,omitempty"`
		Sentences  json.RawMessage `json:"sentences,omitempty"`
	} `json:"audio,omitempty"`
	QuickNote       string            `json:"quick_note,omitempty"`
	Timeline        *NoteTimeline     `json:"timeline,omitempty"`
	ChapterTimeline json.RawMessage   `json:"chapter_timeline,omitempty"`
	MeetingTodos    NoteMeetingTodos  `json:"meeting_todos"`
	RefContent      string            `json:"ref_content"`
	Source          string            `json:"source"`
	EntryType       string            `json:"entry_type"`
	ChildrenCount   int               `json:"children_count"`
	ChildrenIDs     []string          `json:"children_ids"`
	Topics          []json.RawMessage `json:"topics"`
	IsChildNote     bool              `json:"is_child_note"`
	ParentID        StringID          `json:"parent_id,omitempty"`
	ParentNoteID    string            `json:"parent_note_id,omitempty"`
	Attachments     []json.RawMessage `json:"attachments"`
	Version         int               `json:"version"`
}

type NoteMeetingTodos struct {
	Source string            `json:"source"`
	Items  []NoteMeetingTodo `json:"items"`
}

type NoteMeetingTodo struct {
	Text      string `json:"text"`
	Completed bool   `json:"completed"`
}

type NoteTimeline struct {
	SchemaVersion int                    `json:"schema_version"`
	Version       int64                  `json:"version"`
	Moments       []NoteTimelineMoment   `json:"moments"`
	Resources     []NoteOriginalResource `json:"resources"`
}

type NoteTimelineMoment struct {
	Content    string          `json:"content,omitempty"`
	ID         string          `json:"id,omitempty"`
	Type       string          `json:"type,omitempty"`
	ActionTime int64           `json:"action_time"`
	Summary    string          `json:"summary,omitempty"`
	Files      json.RawMessage `json:"files,omitempty"`
	StartMs    int64           `json:"start_ms"`
	EndMs      int64           `json:"end_ms"`
	Text       string          `json:"text"`
}

type NoteOriginalResource struct {
	Type       string `json:"type"`
	URL        string `json:"url"`
	ActionTime int64  `json:"action_time"`
}

// TagNames returns tag names regardless of whether tags are strings or objects.
func (n *Note) TagNames() []string {
	var names []string
	for _, raw := range n.Tags {
		// try string first
		var s string
		if json.Unmarshal(raw, &s) == nil {
			names = append(names, s)
			continue
		}
		// try object
		var t NoteTag
		if json.Unmarshal(raw, &t) == nil && t.Name != "" {
			names = append(names, t.Name)
		}
	}
	return names
}

// NoteListData is the data field of the note list response.
type NoteListData struct {
	DiscoveryListFields
	Notes      []Note   `json:"notes"`
	HasMore    bool     `json:"has_more"`
	NextCursor StringID `json:"next_cursor"`
	Total      *int     `json:"total,omitempty"`
	Cursor     string   `json:"cursor"` // 推荐的翻页方式
}

// NoteListParams holds parameters for listing notes.
type NoteListParams struct {
	Limit  int
	Cursor string
}

// NoteListResponse is the response from the note list endpoint.
type NoteListResponse struct {
	Meta      *ResponseMeta `json:"meta,omitempty"`
	RequestID string        `json:"request_id,omitempty"`
	Success   bool          `json:"success"`
	Data      NoteListData  `json:"data"`
}

// NoteList fetches a list of notes.
// GET /open/api/v1/resource/note/list
func (c *Client) NoteList(params NoteListParams) (*NoteListResponse, error) {
	q := url.Values{}
	// Paginate with the recommended cursor (string); an empty cursor fetches
	// the first page. The deprecated since_id path is no longer used.
	if params.Cursor != "" {
		q.Set("cursor", params.Cursor)
	}
	if params.Limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", params.Limit))
	}
	resp, err := doGet[NoteListResponse](c, "/open/api/v1/resource/note/list", q)
	if err == nil {
		for i := range resp.Data.Notes {
			if resp.Data.Notes[i].NoteURL == "" {
				resp.Data.Notes[i].NoteURL = c.NoteURL(noteIdentity(resp.Data.Notes[i]))
			}
		}
	}
	return resp, err
}

// NoteGetData is the data field of the note detail response.
type NoteGetData struct {
	Partial  bool              `json:"partial,omitempty"`
	Warnings []json.RawMessage `json:"warnings,omitempty"`
	Note     Note              `json:"note"`
}

// NoteGetResponse is the response from the note detail endpoint.
type NoteGetResponse struct {
	Meta      *ResponseMeta `json:"meta,omitempty"`
	RequestID string        `json:"request_id,omitempty"`
	Success   bool          `json:"success"`
	Data      NoteGetData   `json:"data"`
}

// NoteGet fetches a single note by ID.
// GET /open/api/v1/resource/note/detail?id=<note_id>
func (c *Client) NoteGet(noteID string) (*NoteGetResponse, error) {
	return c.NoteGetWithInclude(noteID, "")
}

func (c *Client) NoteGetWithInclude(noteID, include string) (*NoteGetResponse, error) {
	q := url.Values{"id": {noteID}}
	if err := addNoteInclude(q, include); err != nil {
		return nil, err
	}
	resp, err := doGet[NoteGetResponse](c, "/open/api/v1/resource/note/detail", q)
	if err == nil {
		if resp.Data.Note.NoteURL == "" {
			resp.Data.Note.NoteURL = c.NoteURL(noteIdentity(resp.Data.Note))
		}
	}
	return resp, err
}

func noteIdentity(note Note) string {
	if note.NoteID != "" {
		return note.NoteID
	}
	return note.ID.String()
}

// NoteSaveRequest is the request body for saving a note.
type NoteSaveRequest struct {
	NoteType        string   `json:"note_type"`            // plain_text | link | img_text
	Content         string   `json:"content,omitempty"`    // for plain_text
	LinkURL         string   `json:"link_url,omitempty"`   // for link
	ImageURLs       []string `json:"image_urls,omitempty"` // for img_text
	Title           string   `json:"title,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	TopicID         string   `json:"topic_id,omitempty"`
	ParentID        string   `json:"parent_id,omitempty"`
	ClientRequestID string   `json:"client_request_id,omitempty"`
}

// NoteSaveResponse is the response from the note save endpoint.
type NoteSaveResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// NoteSave saves a new note (URL or plain text).
// POST /open/api/v1/resource/note/save
func (c *Client) NoteSave(req NoteSaveRequest) (*NoteSaveResponse, error) {
	resp, err := doPost[NoteSaveResponse](c, "/open/api/v1/resource/note/save", req)
	if err == nil && resp != nil {
		if data, ok := resp.Data.(map[string]interface{}); ok {
			if noteID := responseID(data["note_id"]); noteID != "" {
				data["note_id"] = noteID
				data["note_url"] = c.NoteURL(noteID)
			}
		}
	}
	return resp, err
}

func responseID(value interface{}) string {
	switch id := value.(type) {
	case string:
		return id
	case json.Number:
		return id.String()
	case StringID:
		return id.String()
	default:
		return ""
	}
}

// NoteUpdateRequest is the request body for updating a note.
type NoteUpdateRequest struct {
	ID      string   `json:"id"`
	Title   string   `json:"title,omitempty"`
	Content string   `json:"content,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

// NoteUpdateResponse is the response from the note update endpoint.
type NoteUpdateResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// NoteUpdate updates an existing note.
// POST /open/api/v1/resource/note/update
func (c *Client) NoteUpdate(req NoteUpdateRequest) (*NoteUpdateResponse, error) {
	return doPost[NoteUpdateResponse](c, "/open/api/v1/resource/note/update", req)
}

// NoteDeleteRequest is the request body for deleting a note.
type NoteDeleteRequest struct {
	NoteID string `json:"note_id"`
}

// NoteDeleteResponse is the response from the note delete endpoint.
type NoteDeleteResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// NoteDelete deletes a note by ID.
// POST /open/api/v1/resource/note/delete
func (c *Client) NoteDelete(noteID string) (*NoteDeleteResponse, error) {
	return doPost[NoteDeleteResponse](c, "/open/api/v1/resource/note/delete", NoteDeleteRequest{NoteID: noteID})
}

// NoteTaskRequest is the request body for querying task progress.
type NoteTaskRequest struct {
	TaskID string `json:"task_id"`
}

// NoteTaskData is the data field of the task progress response.
type NoteTaskData struct {
	TaskID     string `json:"task_id"`
	Status     string `json:"status"` // pending | processing | done | success | failed
	NoteID     string `json:"note_id"`
	Msg        string `json:"msg"`
	ErrorMsg   string `json:"error_msg"`
	CreateTime string `json:"create_time"`
	UpdateTime string `json:"update_time"`
}

// NoteTaskResponse is the response from the task progress endpoint.
type NoteTaskResponse struct {
	Success bool         `json:"success"`
	Data    NoteTaskData `json:"data"`
}

// NoteTask queries the progress of a note-save task.
// POST /open/api/v1/resource/note/task/progress
func (c *Client) NoteTask(taskID string) (*NoteTaskResponse, error) {
	return doPost[NoteTaskResponse](c, "/open/api/v1/resource/note/task/progress", NoteTaskRequest{TaskID: taskID})
}

// NoteShareRequest is the request body for creating a public share link.
type NoteShareRequest struct {
	NoteID            string `json:"note_id"`
	ShareExcludeAudio bool   `json:"share_exclude_audio"`
}

// NoteShareData is returned by the note sharing endpoint.
type NoteShareData struct {
	NoteID   string `json:"note_id"`
	ShareID  string `json:"share_id"`
	ShareURL string `json:"share_url"`
}

type NoteShareResponse struct {
	Success bool          `json:"success"`
	Data    NoteShareData `json:"data"`
}

// NoteShare makes a note public and returns its stable share URL.
func (c *Client) NoteShare(noteID string, excludeAudio bool) (*NoteShareResponse, error) {
	return doPost[NoteShareResponse](c, "/open/api/v1/resource/note/sharing", NoteShareRequest{
		NoteID:            noteID,
		ShareExcludeAudio: excludeAudio,
	})
}

// ---------------------------------------------------------------------------
// Knowledge Base API
// ---------------------------------------------------------------------------

// KBTopic represents a single knowledge base.
type KBTopic struct {
	BookInfo    json.RawMessage `json:"book_info,omitempty"`
	ID          string          `json:"id"`
	TopicID     string          `json:"topic_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Cover       string          `json:"cover"`
	Scope       string          `json:"scope"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	Stats       KBTopicStats    `json:"stats"`
}

// KBTopicStats holds knowledge base statistics.
type KBTopicStats struct {
	NoteCount    int `json:"note_count"`
	FileCount    int `json:"file_count"`
	BloggerCount int `json:"blogger_count"`
	LiveCount    int `json:"live_count"`
}

// KBListData is the data field of the knowledge base list response.
type KBListData struct {
	DiscoveryListFields
	Topics  []KBTopic `json:"topics"`
	HasMore bool      `json:"has_more"`
	Total   *int      `json:"total,omitempty"`
}

// KBListResponse is the response from the knowledge base list endpoint.
type KBListResponse struct {
	Meta      *ResponseMeta `json:"meta,omitempty"`
	RequestID string        `json:"request_id,omitempty"`
	Success   bool          `json:"success"`
	Data      KBListData    `json:"data"`
}

// KBList fetches knowledge bases for the given page (1-based) and scope.
// GET /open/api/v1/resource/knowledge/list
func (c *Client) KBList(page int, scope string) (*KBListResponse, error) {
	if page < 1 {
		page = 1
	}
	return doGet[KBListResponse](c, "/open/api/v1/resource/knowledge/list", knowledgeListValues(page, scope))
}

// KBSubscribedList fetches knowledge bases the user has subscribed to for the given scope.
// GET /open/api/v1/resource/knowledge/subscribe/list
func (c *Client) KBSubscribedList(page int, scope string) (*KBListResponse, error) {
	if page < 1 {
		page = 1
	}
	return doGet[KBListResponse](c, "/open/api/v1/resource/knowledge/subscribe/list", knowledgeListValues(page, scope))
}

func knowledgeListValues(page int, scope string) url.Values {
	if page < 1 {
		page = 1
	}
	scope = strings.ToUpper(strings.TrimSpace(scope))
	if scope == "" {
		scope = "DEFAULT"
	}
	return url.Values{
		"page":  {fmt.Sprintf("%d", page)},
		"scope": {scope},
	}
}

// KBCreateRequest is the request body for creating a knowledge base.
type KBCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// KBCreateResponse is the response from the knowledge base create endpoint.
type KBCreateResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// KBCreate creates a new knowledge base.
// POST /open/api/v1/resource/knowledge/create
func (c *Client) KBCreate(req KBCreateRequest) (*KBCreateResponse, error) {
	return doPost[KBCreateResponse](c, "/open/api/v1/resource/knowledge/create", req)
}

// KBNotesParams holds parameters for listing notes in a knowledge base.
type KBNotesParams struct {
	TopicID string
	Limit   int
	Page    int
}

// KBNote represents a note item in the knowledge/notes response.
// This endpoint differs from the generic Note: it returns edit_time (not
// updated_at), includes is_ai_generated, and returns note_id as a string
// with no int64 id.
type KBNote struct {
	NoteURL    string            `json:"note_url,omitempty"`
	RefContent string            `json:"ref_content,omitempty"`
	Source     string            `json:"source,omitempty"`
	Topics     []json.RawMessage `json:"topics,omitempty"`
	DiscoveryNoteFields
	rawFields     map[string]json.RawMessage
	NoteID        string            `json:"note_id"`
	Title         string            `json:"title"`
	Content       string            `json:"content,omitempty"`
	NoteType      string            `json:"note_type"`
	Tags          []json.RawMessage `json:"tags"`
	IsAIGenerated bool              `json:"is_ai_generated"`
	CreatedAt     string            `json:"created_at"`
	EditTime      string            `json:"edit_time"`
}

// KBNoteListData is the data field of the KB notes response.
// Unlike NoteListData, this endpoint does not return next_cursor.
type KBNoteListData struct {
	Topic json.RawMessage `json:"topic,omitempty"`
	DiscoveryListFields
	Notes   []KBNote `json:"notes"`
	HasMore bool     `json:"has_more"`
	Total   *int     `json:"total,omitempty"`
}

// KBNotesResponse is the response from the knowledge base notes endpoint.
type KBNotesResponse struct {
	Meta      *ResponseMeta  `json:"meta,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
	Success   bool           `json:"success"`
	Data      KBNoteListData `json:"data"`
}

// KBNotes fetches notes in a knowledge base.
// GET /open/api/v1/resource/knowledge/notes
func (c *Client) KBNotes(params KBNotesParams) (*KBNotesResponse, error) {
	page := 1
	if params.Page > 0 {
		page = params.Page
	}
	q := url.Values{"topic_id": {params.TopicID}, "page": {fmt.Sprintf("%d", page)}}
	if params.Limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", params.Limit))
	}
	return doGet[KBNotesResponse](c, "/open/api/v1/resource/knowledge/notes", q)
}

// KBNotesBatchAddRequest is the request body for batch-adding notes to a KB.
type KBNotesBatchAddRequest struct {
	TopicID     string   `json:"topic_id"`
	DirectoryID string   `json:"directory_id,omitempty"`
	NoteIDs     []string `json:"note_ids"`
}

// KBNotesBatchAddResponse is the response from the batch-add endpoint.
type KBNotesBatchAddResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// KBNotesAdd adds notes to a knowledge base.
// POST /open/api/v1/resource/knowledge/note/batch-add
func (c *Client) KBNotesAdd(topicID, directoryID string, noteIDs []string) (*KBNotesBatchAddResponse, error) {
	req := KBNotesBatchAddRequest{TopicID: topicID, DirectoryID: directoryID, NoteIDs: noteIDs}
	return doPost[KBNotesBatchAddResponse](c, "/open/api/v1/resource/knowledge/note/batch-add", req)
}

type KBDirectory struct {
	ID           string `json:"id"`
	TopicID      string `json:"topic_id"`
	ParentID     string `json:"parent_id"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	ResourceDesc string `json:"resource_desc,omitempty"`
}

type KBResource struct {
	OriginalURL string `json:"original_url,omitempty"`
	PreviewURL  string `json:"preview_url,omitempty"`
	FailReason  string `json:"fail_reason,omitempty"`
	ID          string `json:"id"`
	DirectoryID string `json:"directory_id"`
	NoteID      string `json:"note_id,omitempty"`
	Name        string `json:"name"`
	URL         string `json:"url,omitempty"`
	Type        string `json:"type"`
	Status      string `json:"status"`
}

type KBDirectoryPagination struct {
	Page     int  `json:"page"`
	PageSize int  `json:"page_size"`
	HasMore  bool `json:"has_more"`
	NextPage *int `json:"next_page,omitempty"`
}

type KBDirectoryListData struct {
	CurrentDirectory *KBDirectory           `json:"current_directory,omitempty"`
	Directories      []KBDirectory          `json:"directories"`
	Resources        []KBResource           `json:"resources"`
	Total            int64                  `json:"total"`
	Pagination       *KBDirectoryPagination `json:"pagination,omitempty"`
}

type KBDirectoryListResponse struct {
	Success bool                `json:"success"`
	Data    KBDirectoryListData `json:"data"`
}

func (c *Client) KBDirectoryList(topicID, directoryID string, page, pageSize int) (*KBDirectoryListResponse, error) {
	if page < 1 || pageSize < 1 || pageSize > 100 {
		return nil, fmt.Errorf("page must be at least 1 and page size must be between 1 and 100")
	}
	q := url.Values{
		"topic_id":  {topicID},
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(pageSize)},
	}
	if directoryID != "" {
		q.Set("directory_id", directoryID)
	}
	return doGet[KBDirectoryListResponse](c, "/open/api/v1/resource/knowledge/directories", q)
}

type KBDirectoryRequest struct {
	TopicID     string `json:"topic_id"`
	DirectoryID string `json:"directory_id,omitempty"`
	ParentID    string `json:"parent_id,omitempty"`
	Name        string `json:"name,omitempty"`
}

type KBDirectoryMutationResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
}

func (c *Client) KBDirectoryCreate(topicID, parentID, name string) (*KBDirectoryMutationResponse, error) {
	return doPost[KBDirectoryMutationResponse](c, "/open/api/v1/resource/knowledge/directory/create", KBDirectoryRequest{TopicID: topicID, ParentID: parentID, Name: name})
}

func (c *Client) KBDirectoryUpdate(topicID, directoryID, parentID, name string) (*KBDirectoryMutationResponse, error) {
	return doPost[KBDirectoryMutationResponse](c, "/open/api/v1/resource/knowledge/directory/update", KBDirectoryRequest{TopicID: topicID, DirectoryID: directoryID, ParentID: parentID, Name: name})
}

func (c *Client) KBDirectoryDelete(topicID, directoryID string) (*KBDirectoryMutationResponse, error) {
	return doPost[KBDirectoryMutationResponse](c, "/open/api/v1/resource/knowledge/directory/delete", KBDirectoryRequest{TopicID: topicID, DirectoryID: directoryID})
}

// KBNotesRemoveRequest is the request body for removing notes from a KB.
type KBNotesRemoveRequest struct {
	TopicID string   `json:"topic_id"`
	NoteIDs []string `json:"note_ids"`
}

// KBNotesRemoveResponse is the response from the remove endpoint.
type KBNotesRemoveResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// KBNotesRemove removes notes from a knowledge base.
// POST /open/api/v1/resource/knowledge/note/remove
func (c *Client) KBNotesRemove(topicID string, noteIDs []string) (*KBNotesRemoveResponse, error) {
	req := KBNotesRemoveRequest{TopicID: topicID, NoteIDs: noteIDs}
	return doPost[KBNotesRemoveResponse](c, "/open/api/v1/resource/knowledge/note/remove", req)
}

// ---------------------------------------------------------------------------
// Search (Recall) API
// ---------------------------------------------------------------------------

// RecallResult is a single search result item.
type RecallResult struct {
	Truncated         *bool           `json:"truncated,omitempty"`
	ContentState      json.RawMessage `json:"content_state,omitempty"`
	rawFields         map[string]json.RawMessage
	preserveOmissions bool
	PageNo            *int     `json:"page_no,omitempty"`
	ResourceType      string   `json:"resource_type,omitempty"`
	ResourceID        string   `json:"resource_id,omitempty"`
	Note              *Note    `json:"note,omitempty"`
	Snippet           string   `json:"snippet,omitempty"`
	SnippetSource     string   `json:"snippet_source,omitempty"`
	NoteID            string   `json:"note_id"`
	NoteURL           string   `json:"note_url,omitempty"`
	NoteType          string   `json:"note_type"`
	Title             string   `json:"title"`
	Content           string   `json:"content"`
	CreatedAt         string   `json:"created_at"`
	Score             *float64 `json:"score"`
}

// NoteSearchRequest is the request body for global recall.
type NoteSearchRequest struct {
	Query string `json:"query"`
	TopK  int    `json:"top_k,omitempty"`
}

// NoteSearchResponse is the response from the global recall endpoint.
type NoteSearchResponse struct {
	Meta      *ResponseMeta `json:"meta,omitempty"`
	RequestID string        `json:"request_id,omitempty"`
	Success   bool          `json:"success"`
	Data      struct {
		CompactFields
		MaxSnippetChars   int               `json:"max_snippet_chars,omitempty"`
		MaxTotalBytes     int               `json:"max_total_bytes,omitempty"`
		Results           []RecallResult    `json:"results"`
		ResultMode        string            `json:"result_mode,omitempty"`
		IsExhaustive      *bool             `json:"is_exhaustive,omitempty"`
		ReturnedCount     *int              `json:"returned_count,omitempty"`
		DistinctNoteCount *int              `json:"distinct_note_count,omitempty"`
		Partial           *bool             `json:"partial,omitempty"`
		Warnings          []json.RawMessage `json:"warnings,omitempty"`
	} `json:"data"`
}

// NoteSearch performs global semantic search across all notes.
// POST /open/api/v1/resource/recall
func (c *Client) NoteSearch(query string, topK int) (*NoteSearchResponse, error) {
	resp, err := doPost[NoteSearchResponse](c, "/open/api/v1/resource/recall", NoteSearchRequest{Query: query, TopK: topK})
	c.decorateSearch(resp)
	return resp, err
}

// KBSearchRequest is the request body for knowledge base recall.
type KBSearchRequest struct {
	TopicID string `json:"topic_id"`
	Query   string `json:"query"`
	TopK    int    `json:"top_k,omitempty"`
}

// KBSearch performs semantic search within a specific knowledge base.
// POST /open/api/v1/resource/recall/knowledge
func (c *Client) KBSearch(topicID, query string, topK int) (*NoteSearchResponse, error) {
	resp, err := doPost[NoteSearchResponse](c, "/open/api/v1/resource/recall/knowledge", KBSearchRequest{TopicID: topicID, Query: query, TopK: topK})
	c.decorateSearch(resp)
	return resp, err
}

func (c *Client) decorateSearch(resp *NoteSearchResponse) {
	if resp == nil {
		return
	}
	for i := range resp.Data.Results {
		if resp.Data.Results[i].NoteURL == "" && resp.Data.Results[i].Note != nil {
			resp.Data.Results[i].NoteURL = resp.Data.Results[i].Note.NoteURL
		}
		if resp.Data.Results[i].NoteURL == "" && (resp.Data.Results[i].ResourceType == "note" || (resp.Data.Results[i].ResourceType == "" && strings.EqualFold(resp.Data.Results[i].NoteType, "NOTE"))) {
			resp.Data.Results[i].NoteURL = c.NoteURL(resp.Data.Results[i].NoteID)
		}
	}
}

// ---------------------------------------------------------------------------
// KB Blogger & Live API
// ---------------------------------------------------------------------------

// KBBlogger represents a subscribed blogger in a knowledge base.
// The API returns the avatar as account_avatar (not account_icon) and the
// blogger link as follow_link (not account_url); it also includes
// notes_count and hook_state.
type KBBlogger struct {
	FollowID      StringID `json:"follow_id"`
	FollowIDStr   string   `json:"follow_id_str"`
	AccountName   string   `json:"account_name"`
	AccountAvatar string   `json:"account_avatar"`
	NotesCount    int      `json:"notes_count"`
	Platform      string   `json:"platform"`
	HookState     string   `json:"hook_state"`
	FollowLink    string   `json:"follow_link"`
	FollowTime    string   `json:"follow_time"`
}

// KBBloggerListData is the data field of the blogger list response.
type KBBloggerListData struct {
	Bloggers []KBBlogger `json:"bloggers"`
	HasMore  bool        `json:"has_more"`
	Total    int         `json:"total"`
}

// KBBloggerListResponse is the response from the blogger list endpoint.
type KBBloggerListResponse struct {
	Success bool              `json:"success"`
	Data    KBBloggerListData `json:"data"`
}

// KBBloggerList fetches bloggers subscribed in a knowledge base.
// GET /open/api/v1/resource/knowledge/bloggers
func (c *Client) KBBloggerList(topicID string, page int) (*KBBloggerListResponse, error) {
	return doGet[KBBloggerListResponse](c, "/open/api/v1/resource/knowledge/bloggers", url.Values{
		"topic_id": {topicID},
		"page":     {fmt.Sprintf("%d", page)},
	})
}

func (c *Client) KBBloggerFollow(topicID, link, platform string) (*KBLiveFollowResponse, error) {
	return doPost[KBLiveFollowResponse](c, "/open/api/v1/resource/knowledge/blogger/follow", KBLiveFollowRequest{
		TopicID: topicID, Link: link, Platform: platform,
	})
}

// KBBloggerContent represents a content item from a blogger.
// The API returns the publish time as post_publish_time (not publish_time);
// content items do not carry an account_name field.
type KBBloggerContent struct {
	PostIDAlias string `json:"post_id_alias"`
	PostTitle   string `json:"post_title"`
	PostSummary string `json:"post_summary"`
	PostType    string `json:"post_type"`
	PublishTime string `json:"post_publish_time"`
}

// KBBloggerContentListData is the data field of the blogger content list response.
type KBBloggerContentListData struct {
	Contents []KBBloggerContent `json:"contents"`
	HasMore  bool               `json:"has_more"`
	Total    int                `json:"total"`
}

// KBBloggerContentListResponse is the response from the blogger content list endpoint.
type KBBloggerContentListResponse struct {
	Success bool                     `json:"success"`
	Data    KBBloggerContentListData `json:"data"`
}

// KBBloggerContentList fetches content from a specific blogger in a knowledge base.
// GET /open/api/v1/resource/knowledge/blogger/contents
func (c *Client) KBBloggerContentList(topicID, followID string, page int) (*KBBloggerContentListResponse, error) {
	return doGet[KBBloggerContentListResponse](c, "/open/api/v1/resource/knowledge/blogger/contents", url.Values{
		"topic_id":  {topicID},
		"follow_id": {followID},
		"page":      {fmt.Sprintf("%d", page)},
	})
}

// KBBloggerContentDetail represents the full detail of a blogger content item.
// API returns fields directly in data (flat, not nested under "content").
type KBBloggerContentDetail struct {
	PostIDAlias   string      `json:"post_id_alias"`
	PostName      string      `json:"post_name"`
	PostTitle     string      `json:"post_title"`
	PostType      interface{} `json:"post_type"`
	PostSummary   string      `json:"post_summary"`
	PostMediaText string      `json:"post_media_text"`
	PostSubtitle  string      `json:"post_subtitle"`
	PostURL       string      `json:"post_url"`
	PublishTime   string      `json:"post_publish_time"`
	CreateTime    string      `json:"post_create_time"`
}

// KBBloggerContentDetailResponse is the response from the blogger content detail endpoint.
type KBBloggerContentDetailResponse struct {
	Success bool                   `json:"success"`
	Data    KBBloggerContentDetail `json:"data"`
}

// KBBloggerContentGet fetches full detail of a blogger content item.
// GET /open/api/v1/resource/knowledge/blogger/content/detail
func (c *Client) KBBloggerContentGet(topicID, postID string) (*KBBloggerContentDetailResponse, error) {
	return doGet[KBBloggerContentDetailResponse](c, "/open/api/v1/resource/knowledge/blogger/content/detail", url.Values{
		"topic_id": {topicID},
		"post_id":  {postID},
	})
}

// KBLive represents a live session in a knowledge base.
type KBLive struct {
	LiveID string `json:"live_id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// KBLiveListData is the data field of the live list response.
type KBLiveListData struct {
	Lives   []KBLive `json:"lives"`
	HasMore bool     `json:"has_more"`
	Total   int      `json:"total"`
}

// KBLiveListResponse is the response from the live list endpoint.
type KBLiveListResponse struct {
	Success bool           `json:"success"`
	Data    KBLiveListData `json:"data"`
}

// KBLiveList fetches completed live sessions in a knowledge base.
// GET /open/api/v1/resource/knowledge/lives
func (c *Client) KBLiveList(topicID string, page int) (*KBLiveListResponse, error) {
	return doGet[KBLiveListResponse](c, "/open/api/v1/resource/knowledge/lives", url.Values{
		"topic_id": {topicID},
		"page":     {fmt.Sprintf("%d", page)},
	})
}

// KBLiveDetail represents the full detail of a live session.
// The API returns fields directly in data (same shape as blogger content detail).
type KBLiveDetail struct {
	PostName      string `json:"post_name"`
	PostTitle     string `json:"post_title"`
	PostSubtitle  string `json:"post_subtitle"`
	PostSummary   string `json:"post_summary"`
	PostMediaText string `json:"post_media_text"`
	PublishTime   string `json:"post_publish_time"`
}

// KBLiveDetailResponse is the response from the live detail endpoint.
type KBLiveDetailResponse struct {
	Success bool         `json:"success"`
	Data    KBLiveDetail `json:"data"`
}

// KBLiveGet fetches full detail of a live session including summary and transcript.
// GET /open/api/v1/resource/knowledge/live/detail
func (c *Client) KBLiveGet(topicID, liveID string) (*KBLiveDetailResponse, error) {
	return doGet[KBLiveDetailResponse](c, "/open/api/v1/resource/knowledge/live/detail", url.Values{
		"topic_id": {topicID},
		"live_id":  {liveID},
	})
}

type KBLiveFollowRequest struct {
	TopicID  string `json:"topic_id"`
	Link     string `json:"link"`
	Platform string `json:"platform,omitempty"`
}

type KBLiveFollowData struct {
	FollowID    StringID `json:"follow_id"`
	FollowIDStr string   `json:"follow_id_str"`
	URL         string   `json:"url"`
	Platform    string   `json:"platform"`
	Type        string   `json:"type"`
	CreatedAt   string   `json:"created_at"`
}

type KBLiveFollowResponse struct {
	Success bool             `json:"success"`
	Data    KBLiveFollowData `json:"data"`
}

// KBLiveFollow subscribes a live link into a knowledge base.
func (c *Client) KBLiveFollow(topicID, link, platform string) (*KBLiveFollowResponse, error) {
	return doPost[KBLiveFollowResponse](c, "/open/api/v1/resource/knowledge/live/follow", KBLiveFollowRequest{
		TopicID:  topicID,
		Link:     link,
		Platform: platform,
	})
}

// ---------------------------------------------------------------------------
// Quota API
// ---------------------------------------------------------------------------

// QuotaBucket holds used/limit/remaining/reset for one time window.
type QuotaBucket struct {
	Limit     int   `json:"limit"`
	Used      int   `json:"used"`
	Remaining int   `json:"remaining"`
	ResetAt   int64 `json:"reset_at"`
}

// QuotaWindow has daily and monthly buckets.
type QuotaWindow struct {
	Daily   QuotaBucket `json:"daily"`
	Monthly QuotaBucket `json:"monthly"`
}

// QuotaData is the data field of the quota response.
type QuotaData struct {
	AIChat          QuotaWindow     `json:"ai_chat"`
	RateLimitPolicy json.RawMessage `json:"rate_limit_policy,omitempty"`
	Read            QuotaWindow     `json:"read"`
	Write           QuotaWindow     `json:"write"`
	WriteNote       QuotaWindow     `json:"write_note"`
}

// QuotaResponse is the response from the quota endpoint.
type QuotaResponse struct {
	RequestID string    `json:"request_id,omitempty"`
	Success   bool      `json:"success"`
	Data      QuotaData `json:"data"`
}

// QuotaGet fetches the user's API quota usage.
// GET /open/api/v1/resource/rate-limit/quota
func (c *Client) QuotaGet() (*QuotaResponse, error) {
	return doGet[QuotaResponse](c, "/open/api/v1/resource/rate-limit/quota", nil)
}

// ---------------------------------------------------------------------------
// Image Upload API
// ---------------------------------------------------------------------------

// ImageUploadToken holds the credentials for a single OSS upload.
type ImageUploadToken struct {
	UploadID       string `json:"upload_id,omitempty"`
	Expire         int64  `json:"expire,omitempty"`
	OperationID    string `json:"operation_id,omitempty"`
	ResumeUntil    string `json:"resume_until,omitempty"`
	Host           string `json:"host"`
	ObjectKey      string `json:"object_key"`
	AccessID       string `json:"accessid"`
	Policy         string `json:"policy"`
	Signature      string `json:"signature"`
	Callback       string `json:"callback"`
	AccessURL      string `json:"access_url"`
	OSSContentType string `json:"oss_content_type"`
}

// ImageUploadTokenResponse is the response from the upload token endpoint.
// The API returns the token object directly under `data` (it is not wrapped
// in a `tokens` array), so Data is a single ImageUploadToken.
type ImageUploadTokenResponse struct {
	RequestID string           `json:"request_id,omitempty"`
	Success   bool             `json:"success"`
	Data      ImageUploadToken `json:"data"`
}

// ImageGetUploadToken retrieves OSS upload credentials for the given mime type.
// GET /open/api/v1/resource/image/upload_token
func (c *Client) ImageGetUploadToken(mimeType string) (*ImageUploadTokenResponse, error) {
	result, err := c.ImageToken(mimeType, "")
	if err != nil {
		return nil, err
	}
	return decodeImageToken(result)
}

// ImageUploadToOSS uploads the file at imagePath to OSS using the given token.
// Field order is strictly enforced per OSS signature requirements:
// key → OSSAccessKeyId → policy → signature → callback → Content-Type → file
func (c *Client) ImageUploadToOSS(token ImageUploadToken, imagePath string) error {
	f, err := os.Open(imagePath)
	if err != nil {
		return fmt.Errorf("opening image: %w", err)
	}
	defer f.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	writeField := func(name, value string) error {
		fw, err := w.CreateFormField(name)
		if err != nil {
			return err
		}
		_, err = fw.Write([]byte(value))
		return err
	}

	if err := writeField("key", token.ObjectKey); err != nil {
		return err
	}
	if err := writeField("OSSAccessKeyId", token.AccessID); err != nil {
		return err
	}
	if err := writeField("policy", token.Policy); err != nil {
		return err
	}
	if err := writeField("signature", token.Signature); err != nil {
		return err
	}
	if err := writeField("callback", token.Callback); err != nil {
		return err
	}
	if err := writeField("Content-Type", token.OSSContentType); err != nil {
		return err
	}

	// The OSS upload policy enforces a Content-Type condition (e.g. image/png),
	// so the file part must carry that exact MIME type. multipart.CreateFormFile
	// hardcodes "application/octet-stream", which fails the policy check, so set
	// the part header explicitly.
	quoteEscaper := strings.NewReplacer("\\", "\\\\", `"`, "\\\"")
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition",
		fmt.Sprintf(`form-data; name="file"; filename="%s"`, quoteEscaper.Replace(filepath.Base(imagePath))))
	partHeader.Set("Content-Type", token.OSSContentType)
	fw, err := w.CreatePart(partHeader)
	if err != nil {
		return err
	}
	if _, err := io.Copy(fw, f); err != nil {
		return err
	}
	w.Close()

	req, err := http.NewRequest(http.MethodPost, token.Host, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("OSS upload failed: %w", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("OSS upload error %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tag API
// ---------------------------------------------------------------------------

// NoteTagsAddRequest is the request body for adding tags to a note.
type NoteTagsAddRequest struct {
	NoteID string   `json:"note_id"`
	Tags   []string `json:"tags"`
}

// NoteTagsResponseData is the data field of the tags add/list response.
type NoteTagsResponseData struct {
	NoteID string    `json:"note_id"`
	Tags   []NoteTag `json:"tags"`
}

// NoteTagsAddResponse is the response from the tags add endpoint.
type NoteTagsAddResponse struct {
	Success bool                 `json:"success"`
	Data    NoteTagsResponseData `json:"data"`
	Error   *APIError            `json:"error"`
}

// NoteTagsAdd adds tags to a note and returns the updated tag list.
// POST /open/api/v1/resource/note/tags/add
func (c *Client) NoteTagsAdd(noteID string, tags []string) (*NoteTagsAddResponse, error) {
	return doPost[NoteTagsAddResponse](c, "/open/api/v1/resource/note/tags/add", NoteTagsAddRequest{NoteID: noteID, Tags: tags})
}

// NoteTagsDeleteRequest is the request body for deleting a tag from a note.
type NoteTagsDeleteRequest struct {
	NoteID string `json:"note_id"`
	TagID  string `json:"tag_id"`
}

// NoteTagsDeleteResponse is the response from the tags delete endpoint.
type NoteTagsDeleteResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *APIError   `json:"error"`
}

// NoteTagsDelete removes a tag from a note by tag ID.
// POST /open/api/v1/resource/note/tags/delete
func (c *Client) NoteTagsDelete(noteID string, tagID string) (*NoteTagsDeleteResponse, error) {
	return doPost[NoteTagsDeleteResponse](c, "/open/api/v1/resource/note/tags/delete", NoteTagsDeleteRequest{NoteID: noteID, TagID: tagID})
}

func (c *Client) newRequest(method, path string, body io.Reader) (*http.Request, error) {
	u := c.baseURL + path
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("X-Client-ID", c.clientID)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func doGet[T any](c *Client, path string, query url.Values) (*T, error) {
	fullPath := path
	if len(query) > 0 {
		fullPath += "?" + query.Encode()
	}
	req, err := c.newRequest(http.MethodGet, fullPath, nil)
	if err != nil {
		return nil, err
	}
	return doRequest[T](c, req)
}

func doPost[T any](c *Client, path string, payload interface{}) (*T, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(http.MethodPost, path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return doRequest[T](c, req)
}

func doRequest[T any](c *Client, req *http.Request) (*T, error) {
	queue, release, err := acquireAdmissionQueue(req.Context(), c.baseURL, c.apiKey, c.clientID)
	if err != nil {
		return nil, err
	}
	defer release()
	var waited time.Duration
	var lastError *RequestError
	for attempt := 0; ; attempt++ {
		if lastError != nil && req.Context().Err() != nil {
			return nil, errors.Join(lastError, req.Context().Err())
		}
		if err := queue.wait(req.Context(), requestBucket(req)); err != nil {
			if lastError != nil {
				return nil, errors.Join(lastError, err)
			}
			return nil, err
		}
		current := req.Clone(req.Context())
		if requestBucket(req) == "upload_credential" {
			current.Body = io.NopCloser(strings.NewReader(""))
			current.GetBody = nil
			current.ContentLength = 0
		}
		if attempt > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, fmt.Errorf("replay read request: %w", err)
			}
			current.Body = body
		}
		transportClient := c.httpClient
		if requestBucket(req) == "upload_credential" {
			copyClient := *c.httpClient
			copyClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
			transportClient = &copyClient
		}
		resp, err := transportClient.Do(current)
		if err != nil {
			if lastError != nil && req.Context().Err() != nil {
				return nil, errors.Join(lastError, req.Context().Err(), err)
			}
			return nil, fmt.Errorf("request failed: %w", err)
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			if lastError != nil && req.Context().Err() != nil {
				return nil, errors.Join(lastError, req.Context().Err(), err)
			}
			return nil, fmt.Errorf("reading response: %w", err)
		}

		if requestErr := requestErrorFromBody(body, resp.StatusCode); requestErr != nil {
			mergeRetryAfter(&requestErr.APIError, resp.Header.Get("Retry-After"))
			queue.observeDecision(requestErr.RateLimitDetail)
			queue.observeCooldown(requestBucket(req), requestErr.APIError)
			if delay, ok := readRetryDelay(req, requestErr, attempt, 5*time.Second-waited); ok && queue.remainingWait(requestBucket(req)) <= 5*time.Second-waited {
				lastError = requestErr
				if pacing := queue.remainingWait(requestBucket(req)); pacing > delay {
					delay = pacing
				}
				start := time.Now()
				if err := waitForRetry(req.Context(), delay); err != nil {
					return nil, errors.Join(requestErr, err)
				}
				waited += time.Since(start)
				continue
			}
			return nil, requestErr
		}

		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
		}

		if err := verifyCompactRequest(req, body); err != nil {
			return nil, err
		}
		var result T
		if err := decodeJSON(body, &result); err != nil {
			return nil, fmt.Errorf("parsing response: %w", err)
		}
		queue.observePolicy(body)
		return &result, nil
	}
}

func requestErrorFromBody(body []byte, statusCode int) *RequestError {
	var envelope struct {
		Success   bool      `json:"success"`
		Error     *APIError `json:"error"`
		RequestID string    `json:"request_id"`
	}
	if err := decodeJSON(body, &envelope); err != nil || (envelope.Success && envelope.Error == nil) {
		return nil
	}
	apiErr := APIError{Code: -1, Message: "API request failed"}
	if envelope.Error != nil {
		apiErr = *envelope.Error
	}
	return &RequestError{
		APIError:   apiErr,
		RequestID:  envelope.RequestID,
		StatusCode: statusCode,
	}
}

func decodeJSON(data []byte, target interface{}) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
}
