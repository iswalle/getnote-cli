package capabilities

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/iswalle/getnote-cli/internal/platform"
	"github.com/iswalle/getnote-cli/internal/version"
	"github.com/spf13/cobra"
)

type response struct {
	Discovery       map[string]any           `json:"discovery"`
	Success         bool                     `json:"success"`
	CLIVersion      string                   `json:"cli_version"`
	ContractVersion string                   `json:"contract_version"`
	Architecture    string                   `json:"architecture"`
	Commands        map[string][]string      `json:"commands"`
	CommandAliases  map[string]string        `json:"command_aliases"`
	NoteTypes       []string                 `json:"note_types"`
	Platforms       []platform.Info          `json:"platforms"`
	Install         map[string]string        `json:"install"`
	Upgrade         map[string]string        `json:"upgrade"`
	ResultContracts map[string][]string      `json:"result_contracts"`
	CommandResults  map[string]commandResult `json:"command_results"`
	Guarantees      guarantees               `json:"guarantees"`
}

// commandResult is the stable, machine-readable result contract for one CLI
// command.  Skills use this rather than inferring success from prose or an
// HTTP status. Fields use dotted paths relative to the JSON response root.
// A command with no stable data payload explicitly declares that fact.
type commandResult struct {
	Arguments     []string `json:"arguments,omitempty"`
	SuccessFields []string `json:"success_fields"`
	PendingFields []string `json:"pending_fields,omitempty"`
	Notes         string   `json:"notes,omitempty"`
}

type guarantees struct {
	SameIdentityRequestQueue bool              `json:"same_identity_request_queue"`
	SafeNotStartedRetries    bool              `json:"safe_not_started_retries"`
	UploadOperationRecovery  bool              `json:"upload_operation_recovery"`
	IDsAsStrings             bool              `json:"ids_as_strings"`
	StructuredBusinessErrors bool              `json:"structured_business_errors"`
	FinalAsyncSaveResult     bool              `json:"final_async_save_result"`
	EnvironmentNoteURL       bool              `json:"environment_note_url"`
	ImageFormatValidation    bool              `json:"image_format_validation"`
	SafeLongInput            []string          `json:"safe_long_input"`
	KnowledgeScopes          []string          `json:"knowledge_scopes"`
	KnowledgeFeatures        []string          `json:"knowledge_features"`
	NoteDetailViews          []string          `json:"note_detail_views"`
	Limits                   map[string]int    `json:"limits"`
	ConfirmationFlags        map[string]string `json:"confirmation_flags"`
}

func commandResults() map[string]commandResult {
	return map[string]commandResult{
		"note append":        {SuccessFields: []string{"success=true", "data.note_id", "data.version", "data.result"}, Notes: "Conditional append. Preserve content, expected_version and client_request_id for retries; never auto-resolve a conflict."},
		"tag directory":      {SuccessFields: []string{"success=true", "data.items[]", "data.has_more"}, Notes: "Account tag directory; page-based. Existing tag list remains per-note."},
		"user profile":       {SuccessFields: []string{"success=true", "data.is_member", "data.profile_available"}, Notes: "Optional profile_text, profile_updated_at (Unix seconds), profile_unavailable_reason. AI summary only; user.profile.read."},
		"user memory-assets": {SuccessFields: []string{"success=true", "data.memory_assets"}, Notes: "user.memory.stats.read, separate from profile. total is not note count or sum; note is note count; knowledge is content count. Current counts only, no memory text, timeline, date filter or historical delta."},
		"image-config":       {SuccessFields: []string{"success=true", "data.runtime"}},
		"image-token":        {SuccessFields: []string{"success=true", "data.access_url"}, Notes: "Sensitive temporary credential; capability-gated stable operation."},
		"image-operation":    {SuccessFields: []string{"success=true", "data.operation_id", "data.state"}, Notes: "Only issued and unexpired credentials can resume; never change operation ID."},
		"file-operation":     {SuccessFields: []string{"success=true", "data.operation_id", "data.state"}},
		"marks":              {SuccessFields: []string{"success=true", "data.note_id", "data.marks[]"}, Notes: "Independent from timeline moments."},
		"sprouts":            {SuccessFields: []string{"success=true", "data.tasks[]"}},
		"sprout":             {SuccessFields: []string{"success=true", "data.has_sprout", "data.sprout"}},
		"file-capabilities":  {SuccessFields: []string{"success=true", "data.formats[]", "data.daily_upload_limit"}},
		"file-token":         {SuccessFields: []string{"success=true", "data.put_sign_url", "data.get_url"}, Notes: "Sensitive temporary credentials; send only to the local upload process."},
		"file-add":           {SuccessFields: []string{"success=true", "data.id_str", "data.topic_id_str", "data.directory_id_str", "data.status"}, PendingFields: []string{"data.status=UPLOADING|CONVERT|ANALYZING"}, Notes: "Use id_str/topic_id_str/directory_id_str for exact IDs. Legacy numeric id/topic_id/directory_id remain for compatibility. Query kb directories until SUCCESS or FAIL; submission is not ingestion completion."},
		"user generate-profile": {
			SuccessFields: []string{"success=true"},
			PendingFields: []string{"data.persona_status=generating"},
			Notes:         "Requires --yes and user.profile.read. persona_status=hit means an existing profile; profile_unavailable_reason signals unavailable. Do not retry automatically.",
		},
		"upload": {
			SuccessFields: []string{"stage=oss_uploaded", "file_name", "file_type", "size_bytes", "md5", "url"},
			Notes:         "No CLI authentication. Receives a short-lived OSS token via stdin or --token-file. Only transfers bytes to OSS; the authorized MCP must submit Knowledge ingestion and check its final status. Never print the token or signed URL in chat.",
		},
		"auth login": {
			SuccessFields: []string{"browser authorization completed", "local credential saved"},
			Notes:         "Interactive command. It succeeds only after the browser authorization is confirmed; never expose the credential.",
		},
		"auth status": {
			SuccessFields: []string{"authenticated=true|false", "credential_source?", "masked_credential?"},
			Notes:         "Human-readable status only. Any credential is masked; do not parse or display a full key.",
		},
		"auth logout": {
			SuccessFields: []string{"local credential removed"},
			Notes:         "Local-only action. It does not revoke server-side grants.",
		},
		"doctor": {
			SuccessFields: []string{"success", "diagnostics_completed=true", "local_ready", "ready", "status", "summary", "schema_version", "mode", "cli_version", "checks[].name", "checks[].ok", "checks[].code", "checks[].required", "checks[].severity", "issues[]", "next_actions[]", "update", "integrations[]", "platforms[]"},
			Notes:         "Use ready=true,status=ready for complete readiness; degraded means core access works with warnings. In offline mode ready is null and local_ready reports only local health. diagnostics_completed only means the run finished. Follow blocking issues first, then next_actions with required confirmation. platforms[] is legacy detection-only data; integrations[] reports Skill state.",
		},
		"capabilities": {
			SuccessFields: []string{"success=true", "contract_version", "commands", "command_aliases", "command_results", "guarantees"},
			Notes:         "This is the authoritative command and result contract for agents.",
		},
		"setup": {
			SuccessFields: []string{"success=true", "targets[]", "installed_cli", "installed_skills", "authenticated", "platforms[].id", "platforms[].status", "platforms[].skills_installed", "platforms[].restart_required", "next_actions[]", "next"},
			Notes:         "Platform status installed means local Skills were installed. verify_in_platform means OpenClaw (the 小龙虾 ecosystem) or QClaw manages the Skill, and the user must complete the single next_action in that platform. No detected target does not block CLI installation or account authentication.",
		},
		"version": {
			SuccessFields: []string{"version text"},
			Notes:         "Human-readable version command; use capabilities for machine-readable contract discovery.",
		},
		"update": {
			SuccessFields: []string{"CLI update result", "setup result", "doctor result"},
			Notes:         "By default upgrades the CLI, relaunches the updated binary to sync Skills for all detected AI hosts, then runs doctor. Use --cli-only to skip Skill sync and diagnosis.",
		},
		"quota": {
			SuccessFields: []string{"success=true", "data.read.daily", "data.read.monthly", "data.write.daily", "data.write.monthly", "data.write_note.daily", "data.write_note.monthly"},
		},
		"save": {
			SuccessFields: []string{"success=true", "data.note.note_id", "data.note.title", "data.note.note_url"},
			PendingFields: []string{"data.task_id", "data.status"},
			Notes:         "A link or image is not complete until the final note fields are present. On pending or timeout, query task with the same task_id; do not submit a second save.",
		},
		"task": {
			SuccessFields: []string{"success=true", "data.task_id", "data.status", "data.note_id?", "data.msg?", "data.error_msg?"},
			PendingFields: []string{"data.status=pending|processing"},
			Notes:         "Only done|success with a non-empty note_id is a completed save. failed is terminal.",
		},
		"notes": {
			SuccessFields: []string{"success=true", "data.notes[].note_id", "data.notes[].title", "data.notes[].note_url", "data.has_more", "data.cursor", "data.total", "data.notes[].generation_status?"},
			Notes:         "generation_status is completed|generating|attachment_processing|initializing|failed|unknown; absent on older servers means not reported, not completed. Anything but completed means content may be empty or partial: do not treat it as final, re-read the note detail later.",
		},
		"notes batch":     {SuccessFields: []string{"success=true", "data.items[].note_id", "data.items[].status", "data.pending_ids", "data.partial"}, Notes: "Personal notes only, one backend batch, at most20 distinct IDs. Deferred bodies are not truncated success; explicitly read individual notes if needed."},
		"references list": {SuccessFields: []string{"success=true", "data.resources[].course_type", "data.resources[].course_id", "data.pagination|data.traversal"}, Notes: "Match course name exact/prefix and teacher exact. Empty pages with advancing cursor may still continue. IDs are strings, not article IDs."},
		"note": {
			SuccessFields: []string{"success=true", "data.note.note_id", "data.note.title", "data.note.note_url", "data.note.note_type", "data.note.content?", "data.note.generation_status?"},
			Notes:         "generation_status is completed|generating|attachment_processing|initializing|failed|unknown; absent on older servers means not reported, not completed. Anything but completed means content may be empty or partial: do not treat it as final, re-read the note detail later.",
		},
		"note outline": {SuccessFields: []string{"success=true", "data.id", "data.text", "data.version", "data.total", "data.offset_unit=utf16"}, Notes: "Directory for progressive reads. Require note.progressive_read.v1. Offsets are UTF-16, not bytes or code points."},
		"note section": {SuccessFields: []string{"success=true", "data.text", "data.version", "data.offset_unit=utf16"}, Notes: "Bounded read or literal keyword lookup. Preserve offset/version; changed version means refresh outline. Never automatically fall back to full content."},
		"note original": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.original", "data.original_source"},
		},
		"note transcript": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.transcript"},
		},
		"note attachments": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.attachments[]"},
		},
		"note timeline": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.timeline"},
		},
		"note chapters": {
			Arguments:     []string{"id: required note ID (string)"},
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.chapter_timeline.source", "data.chapter_timeline.items[]"},
			Notes:         "Reads chapters from an explicit meeting-summary section; preserve source. Empty items means no recognized chapters, independently of timeline moments and marks.",
		},
		"note quick-note": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.quick_note"},
		},
		"note todos": {
			SuccessFields: []string{"success=true", "data.note_id", "data.title", "data.meeting_todos[]"},
			Notes:         "Todos are rule-parsed from an explicit meeting-summary section; preserve each item's source and do not claim they are upstream-native tasks.",
		},
		"note update": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "A content or tag replacement requires --yes. Re-read note afterwards when the caller needs the final title, content or tags.",
		},
		"note delete": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Requires --yes. Success means the note moved to the recycle bin, not irreversible deletion.",
		},
		"note share": {
			SuccessFields: []string{"success=true", "data.note_id", "data.share_id", "data.share_url"},
			Notes:         "Requires --yes. share_url is public; do not create it without explicit user confirmation.",
		},
		"search": {
			SuccessFields: []string{"success=true", "data.results[].note_id?", "data.results[].title", "data.results[].note_url?", "data.results[].content?", "data.results[].score"},
			Notes:         "No results is a successful empty results array, not a search failure. On timeout, retry later or narrow the query / knowledge base; do not report an empty result.",
		},
		"kbs": {
			SuccessFields: []string{"success=true", "data.topics[].topic_id", "data.topics[].name", "data.topics[].scope", "data.topics[].stats", "data.has_more", "data.total"},
			Notes:         "Defaults to --scope DEFAULT. Use CUSTOMER, BOOKSPACE or TEAMSPACE explicitly for other knowledge-base types.",
		},
		"kbs-sub": {
			SuccessFields: []string{"success=true", "data.topics[].topic_id", "data.topics[].name", "data.topics[].scope", "data.has_more", "data.total"},
			Notes:         "Defaults to --scope DEFAULT and contains only knowledge bases created by others that the user actually subscribed to.",
		},
		"kb": {
			SuccessFields: []string{"success=true", "data.notes[].note_id", "data.notes[].title", "data.notes[].note_type", "data.has_more", "data.total", "data.notes[].generation_status?"},
			Notes:         "generation_status is completed|generating|attachment_processing|initializing|failed|unknown; absent on older servers means not reported, not completed. Anything but completed means content may be empty or partial: do not treat it as final, re-read the note detail later.",
		},
		"kb create": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Only personal knowledge-base creation is supported. Use the returned object as-is; do not invent a topic_id if the upstream response omits it.",
		},
		"kb add": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "At most 20 note IDs. Re-read the directory or knowledge base when an itemized final state is needed.",
		},
		"kb remove": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Requires --yes. At most 20 note IDs.",
		},
		"kb directories": {
			SuccessFields: []string{"success=true", "data.current_directory?", "data.directories[].id", "data.directories[].name", "data.resources[]", "data.total"},
		},
		"kb directory-create": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "The name may be positional or passed with --name. Use returned IDs only. If an exact directory object is needed, re-read kb directories.",
		},
		"kb directory-update": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Use --name and/or --parent-id. Re-read kb directories when confirmation needs the final parent or name.",
		},
		"kb directory-delete": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Requires --yes and the service only deletes an empty directory. reason=knowledge_directory_not_empty means move its contents or delete child folders first; it is not retryable.",
		},
		"kb bloggers": {
			SuccessFields: []string{"success=true", "data.bloggers[].follow_id_str", "data.bloggers[].account_name", "data.bloggers[].platform", "data.has_more", "data.total"},
		},
		"kb blogger-follow": {
			SuccessFields: []string{"success=true", "data.follow_id_str", "data.url", "data.platform", "data.type", "data.created_at"},
		},
		"kb blogger-contents": {
			SuccessFields: []string{"success=true", "data.contents[].post_id_alias", "data.contents[].post_title", "data.contents[].post_summary?", "data.contents[].post_publish_time", "data.has_more", "data.total"},
		},
		"kb blogger-content": {
			SuccessFields: []string{"success=true", "data.post_id_alias", "data.post_title", "data.post_summary?", "data.post_media_text?", "data.post_url?", "data.post_publish_time"},
		},
		"kb lives": {
			SuccessFields: []string{"success=true", "data.lives[].live_id", "data.lives[].name", "data.lives[].status", "data.has_more", "data.total"},
		},
		"kb live": {
			SuccessFields: []string{"success=true", "data.post_title", "data.post_summary?", "data.post_media_text?", "data.post_publish_time"},
		},
		"kb live-follow": {
			SuccessFields: []string{"success=true", "data.follow_id_str", "data.url", "data.platform", "data.type", "data.created_at"},
		},
		"tag list": {
			SuccessFields: []string{"success=true", "data.note_id", "data.tags[].id", "data.tags[].name", "data.tags[].type"},
		},
		"tag add": {
			SuccessFields: []string{"success=true", "data.note_id", "data.tags[].id", "data.tags[].name", "data.tags[].type"},
		},
		"tag remove": {
			SuccessFields: []string{"success=true", "data?"},
			Notes:         "Re-read tag list when the remaining tag set must be shown.",
		},
	}
}

func currentResponse() response {
	return response{
		Success:         true,
		CLIVersion:      version.String(),
		ContractVersion: "2.2",
		Architecture:    "Skill navigates intent; CLI performs deterministic operations",
		Commands: map[string][]string{
			"file_transfer":  {"upload", "image-config", "image-token", "image-operation", "file-capabilities", "file-token", "file-operation", "file-add"},
			"reports":        {"marks", "sprouts", "sprout"},
			"connection":     {"doctor", "capabilities", "auth", "auth login", "auth status", "auth logout", "setup"},
			"notes":          {"save", "task", "notes", "notes batch", "references list", "note", "note outline", "note section", "note original", "note transcript", "note attachments", "note timeline", "note chapters", "note quick-note", "note todos", "note update", "note append", "note delete", "note share"},
			"search":         {"search"},
			"knowledge_base": {"kbs", "kbs-sub", "kb", "kb create", "kb add", "kb remove", "kb directories", "kb directory-create", "kb directory-update", "kb directory-delete", "kb bloggers", "kb blogger-follow", "kb blogger-contents", "kb blogger-content", "kb lives", "kb live", "kb live-follow"},
			"tags":           {"tag", "tag list", "tag directory", "tag add", "tag remove"},
			"account":        {"quota", "version", "update", "user profile", "user generate-profile", "user memory-assets"},
		},
		CommandAliases: map[string]string{
			"gnote":      "getnote",
			"kb dir":     "kb directories",
			"kb dirs":    "kb directories",
			"kb mkdir":   "kb directory-create",
			"kb mvdir":   "kb directory-update",
			"kb rmdir":   "kb directory-delete",
			"note quick": "note quick-note",
		},
		NoteTypes: []string{"plain_text", "link", "img_text"},
		Platforms: platform.Detect(),
		Install: map[string]string{
			"intent":                 "When the user asks to install or connect GetNote, complete this workflow without asking them to choose components",
			"detect_cli":             "command -v getnote",
			"terminal":               "npm install -g @getnote/cli@latest && getnote setup",
			"platform_managed_cli":   "Use the host platform's approved install declaration for @getnote/cli, then run getnote setup",
			"verify":                 "getnote doctor -o json",
			"success_condition":      "doctor exits 0 with diagnostics_completed=true and ready=true",
			"managed_skill_boundary": "ClawHub/OpenClaw updates the independent aggregate Skill; never look for or run scripts/install.sh",
			"mcp_fallback":           "npx -y @getnote/mcp",
		},
		Upgrade: map[string]string{
			"intent":                 "When the user asks to update GetNote, run the full update workflow without asking them to choose internal components",
			"check":                  "getnote update --check",
			"full":                   "getnote update",
			"cli":                    "getnote update",
			"cli_only":               "getnote update --cli-only",
			"verify":                 "getnote doctor -o json",
			"managed_skill_boundary": "The host platform updates the independent ClawHub/OpenClaw Skill; getnote update updates the CLI and CLI-bundled domain Skills",
		},
		Discovery: map[string]any{
			"course_lookup":                "references list --source dedao --resource-type course --query <course-name> [--author <teacher>] --all; choose returned course_type/course_id; notes --source dedao --course-type <course_type> --course-id <course_id> --note-type ref --all",
			"course_boundary":              "Personal notes only; course+topic unsupported. Directory matching is not semantic course search; require reference.resources.v1/note.course_filter.v1 and applied filters.",
			"batch_detail":                 "notes batch <string-ID> [string-ID...] --fields original; require note.batch_detail.v1, preserve pending_ids/status/partial, never fan out automatically.",
			"compact":                      "notes/search/notes batch --response-mode compact; list --page-size 10, search --max-snippet-chars 400, batch --max-total-chars 8000. Requires response.compact.v1; no --all. Deferred notes use outline/section. Legacy defaults unchanged.",
			"snippet":                      "search <query> --response-mode snippet [--max-snippet-chars 100..1000]; require search.snippet.v1. Full snippet state describes a recalled chunk, not a whole note; legacy defaults unchanged.",
			"read_retry":                   "At most2 additional attempts/5seconds cumulative wait with positive jitter. Legacy: known reads only. V2: retryable QPS + detail.retryable=true + not_started + retry_same_operation allow identical known writes and stable-key credentials. Never retry quota, admitted or uncertain writes; no outer Agent retry loop.",
			"requires_server_capabilities": []string{"note.reference.v1", "note.filters.v1", "knowledge.lookup.v1", "pagination.v1"},
			"capability_scope":             "Client supports these contracts; verify the current endpoint's meta.capabilities and applied_filters. A client declaration is not server support.",
			"book_lookup":                  "kbs --scope BOOKSPACE --query <title> [--author <author>] [--book-id <book_id>] --all; disambiguate before selecting topic_id",
			"source_lookup":                "notes --source <reference.source> --note-type ref --reference-type <reference.resource_type> --reference-id <reference.resource_id> --all",
			"all_pages":                    "Only completed=true and pagination_verified=true traversal proves the authorized filtered walk finished; deduplicate string IDs; total_count=null is unknown.",
			"list_detail":                  "列表只返回定位信息；需要正文和完整元数据时调用 note 详情命令。display_title 和 preview 不替代原始标题或正文。",
			"original":                     "ref=ref_content; plain_text=content; link=web_page.content; audio/local_audio=audio.original; return original_source and never substitute comments/summaries.",
			"search":                       "Top-K is not exhaustive. Preserve actual snippet, distinguish resource_type from note.note_type, count distinct IDs and keep unknown score null.",
		},
		ResultContracts: map[string][]string{
			"common_success": {"success=true", "data"},
			"common_error":   {"success=false", "data=null|upload_recovery|uploaded_image", "error.rate_limit_detail?", "error.code", "error.message", "error.reason", "error.retryable", "request_id?"},
			"save":           {"data.note.note_id", "data.note.title", "data.note.note_url"},
			"task":           {"data.task_id", "data.status", "data.note_id?", "data.msg?", "data.error_msg?"},
			"notes":          {"data.notes[]", "data.total", "data.has_more", "data.cursor"},
			"note":           {"data.note.note_id", "data.note.title", "data.note.note_url", "data.note.note_type"},
			"search":         {"data.results[]"},
			"knowledge":      {"data.topics[]|data.notes[]|data.directories[]|data.resources[]"},
			"tags":           {"data.note_id", "data.tags[]"},
		},
		CommandResults: commandResults(),
		Guarantees: guarantees{
			SameIdentityRequestQueue: true, SafeNotStartedRetries: true, UploadOperationRecovery: true,
			IDsAsStrings:             false, // Numeric legacy aliases are retained; use command-specific canonical string fields.
			StructuredBusinessErrors: true,
			FinalAsyncSaveResult:     true,
			EnvironmentNoteURL:       true,
			ImageFormatValidation:    true,
			SafeLongInput:            []string{"--content-file", "--stdin"},
			KnowledgeScopes:          []string{"DEFAULT", "BOOKSPACE", "CUSTOMER", "TEAMSPACE"},
			KnowledgeFeatures:        []string{"directories", "add_to_directory", "douyin_blogger_subscription"},
			NoteDetailViews:          []string{"original", "transcript", "attachments", "timeline", "chapter_timeline", "quick_note", "meeting_todos"},
			Limits: map[string]int{
				"search_results": 10,
				"kb_note_batch":  20,
			},
			ConfirmationFlags: map[string]string{
				"note update content_or_tags": "--yes",
				"note delete":                 "--yes",
				"note share":                  "--yes",
				"kb remove":                   "--yes",
				"kb directory-delete":         "--yes",
				"user generate-profile":       "--yes",
			},
		},
	}
}

// NewCapabilitiesCmd reports the stable execution surface exposed to an AI host.
func NewCapabilitiesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "capabilities",
		Args:  cobra.NoArgs,
		Short: "查看 CLI 能力与可接入平台 / Show CLI capabilities",
		Example: `  getnote capabilities
  getnote capabilities -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			data := currentResponse()
			out, _ := cmd.Root().PersistentFlags().GetString("output")
			if out == "json" {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(data)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "GetNote CLI %s\n", data.CLIVersion)
			groups := make([]string, 0, len(data.Commands))
			for group := range data.Commands {
				groups = append(groups, group)
			}
			sort.Strings(groups)
			for _, group := range groups {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", group, strings.Join(data.Commands[group], ", "))
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Upgrade: getnote update")
			fmt.Fprintln(cmd.OutOrStdout(), "Detected AI platforms:")
			for _, item := range data.Platforms {
				mark := "-"
				if item.Detected {
					mark = "✓"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %s %s\n", mark, item.Name)
			}
			return nil
		},
	}
}
