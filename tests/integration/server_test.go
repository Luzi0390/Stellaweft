package integration

import (
	"encoding/json"
	"fmt"
	goversion "go/version"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
)

func TestActivation(t *testing.T) {
	f := Setup(t)
	h := server.Handler(f.DB, []string{"127.0.0.1"}, "", server.DefaultUpdatesPageSize)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/v1/capabilities", nil))
	if w.Code != 200 || w.Body.String() != `{"protocol":1,"features":["device_activation","invitation_activation"]}` {
		t.Fatal("unexpected capabilities")
	}
	if status, _ := f.Post("", "/v1/capabilities", data{}); status != 405 {
		t.Fatal("capabilities must be GET only")
	}

	const invite = "/v1/invitations/activate"
	sid := f.Space()
	guest := shared.Secret("sw")
	args := data{"invite_code": f.Invite(sid), "nickname": "Bob", "project_name": "Beta", "token_digest": fmt.Sprintf("%x", shared.Digest(f.Owner))}
	if status, _ := f.Post(f.Owner, invite, args); status != 401 {
		t.Fatal("activation accepted bearer")
	}
	if status, body := f.Post("", invite, args); status != 400 || strings.TrimSpace(body) != "already_exists" {
		t.Fatal("digest conflict")
	}
	var count int
	if err := f.DB.QueryRow("SELECT count(*) FROM projects WHERE name='Beta'").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed activation left a project")
	}
	args["token_digest"] = fmt.Sprintf("%x", shared.Digest(guest))
	out := f.Exchange("", invite, args)
	info := f.OK(guest, "get_workspace_info", data{})
	if len(out) != 3 || shared.Number(out, "space_id") != sid || out["credential_id"] != info["credential_id"] || out["project_id"] != info["project_id"] || info["role"] != "guest" {
		t.Fatal("invalid guest activation")
	}
	f.denied(guest, "create_invite", data{"space_id": sid})
	if status, body := f.Post("", invite, args); status != 400 || strings.TrimSpace(body) != "invalid_code" {
		t.Fatal("invitation replay")
	}

	const device = "/v1/devices/activate"
	token := shared.Secret("sw")
	code := f.OK(guest, "create_device_code", data{})["device_code"]
	hash := fmt.Sprintf("%x", shared.Digest(token))
	duplicate := fmt.Sprintf(`{"device_code":%q,"token_digest":%q,"token_digest":%q}`, code, hash, hash)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+device, strings.NewReader(duplicate)))
	if w.Code != 400 || w.Header().Get("Stellaweft-Error") != "invalid_request" {
		t.Fatal("duplicate digest field")
	}
	for _, invalid := range []data{
		{"device_code": code},
		{"device_code": code, "token_digest": hash[:62]},
		{"device_code": code, "token_digest": strings.Repeat("z", 64)},
		{"device_code": code, "token_digest": hash, "token": token},
		{"invite_code": code, "token_digest": hash},
	} {
		if status, body := f.Post("", device, invalid); status != 400 || strings.TrimSpace(body) != "invalid_request" {
			t.Fatal("invalid device activation request")
		}
	}
	args = data{"device_code": code, "token_digest": hash}
	if status, _ := f.Post(guest, device, args); status != 401 {
		t.Fatal("device activation accepted bearer")
	}
	out = f.Exchange("", device, args)
	second := f.OK(token, "get_workspace_info", data{})
	if len(out) != 2 || out["credential_id"] != second["credential_id"] || out["project_id"] != info["project_id"] || second["role"] != "guest" {
		t.Fatal("invalid device activation")
	}
	if err := f.DB.QueryRow("SELECT count(*) FROM positions WHERE space=? AND credential IN (?,?)", sid, info["credential_id"], second["credential_id"]).Scan(&count); err != nil || count != 2 {
		t.Fatal("missing initial positions")
	}
	f.OK(f.Admin, "revoke_device", data{"credential_id": out["credential_id"]})
	args["device_code"] = f.OK(guest, "create_device_code", data{})["device_code"]
	if status, body := f.Post("", device, args); status != 400 || strings.TrimSpace(body) != "already_exists" {
		t.Fatal("revoked digest reuse")
	}
}

func TestConcurrentActivation(t *testing.T) {
	f := Setup(t)
	code := f.OK(f.Owner, "create_device_code", data{})["device_code"]
	results := make(chan int, 2)
	for range 2 {
		go func() {
			status, _ := f.Post("", "/v1/devices/activate", data{"device_code": code, "token_digest": fmt.Sprintf("%x", shared.Digest(shared.Secret("sw")))})
			results <- status
		}()
	}
	if a, b := <-results, <-results; !((a == 200 && b == 400) || (a == 400 && b == 200)) {
		t.Fatal(a, b)
	}
}

func TestInvitation(t *testing.T) {
	f := Setup(t)
	sid := shared.Number(f.OK(f.Owner, "create_space", data{"name": "联合研究", "nickname": "Alice", "description": "仅限成员阅读"}), "space_id")
	invite := f.OK(f.Owner, "create_invite", data{"space_id": sid})
	msg := shared.Str(invite, "invite_message")
	expiry := time.Unix(shared.Number(invite, "expires_unix"), 0).UTC().Format(time.RFC3339)
	if strings.Count(msg, "\n") > 6 || strings.Count(msg, "github.com/") != 1 {
		t.Fatal("expected a short invitation with one guide link")
	}
	base := "https://github.com/Luzi0390/Stellaweft/blob/main/docs/"
	for _, field := range []string{"https://example.org", shared.Str(invite, "invite_code"), base + "usage.md#invite", expiry, "邀请人：Alice"} {
		if !strings.Contains(msg, field) {
			t.Error("missing invite field")
		}
	}
	for _, hidden := range []string{f.Owner, f.Admin, "空间", "space_id", "联合研究", "仅限成员阅读"} {
		if strings.Contains(msg, hidden) {
			t.Fatal("private information in invitation")
		}
	}
	english := f.OK(f.Owner, "create_invite", data{"space_id": sid, "lang": "en"})
	en := shared.Str(english, "invite_message")
	if !strings.Contains(en, "Invited by: Alice") || !strings.Contains(en, shared.Str(english, "invite_code")) ||
		!strings.HasSuffix(en, base+"usage.en.md#invite") || strings.Contains(en, "联合研究") || strings.Count(en, "\n") > 6 {
		t.Fatal("unexpected English invitation")
	}
	f.denied(f.Owner, "create_invite", data{"space_id": sid, "lang": "invalid"})
	adminInvite := f.OK(f.Admin, "create_invite", data{"space_id": sid, "lang": "zh"})
	local := httptest.NewServer(server.Handler(f.DB, []string{"127.0.0.1"}, "", server.DefaultUpdatesPageSize))
	defer local.Close()
	original := f.URL
	f.URL = local.URL
	offline := f.OK(f.Owner, "create_invite", data{"space_id": sid})
	f.URL = original
	if !strings.Contains(shared.Str(adminInvite, "invite_message"), "邀请人：服务管理员") || !strings.Contains(shared.Str(offline, "invite_message"), "替换") {
		t.Fatal("unsafe invitation")
	}
	join := data{"nickname": "Bob", "project_name": "B", "invite_code": invite["invite_code"]}
	results := make(chan int, 2)
	for range 2 {
		go func() { status, _ := f.Post("", InvitePath, join); results <- status }()
	}
	if a, b := <-results, <-results; !((a == 200 && b == 400) || (a == 400 && b == 200)) {
		t.Fatal(a, b)
	}
	join["invite_code"] = f.Invite(sid)
	if status, _ := f.Post("", InvitePath, join); status != 400 {
		t.Fatal("duplicate nickname")
	}
	join["nickname"] = "Other"
	if status, _ := f.Post("invalid", InvitePath, join); status == 200 {
		t.Fatal("invalid token fallback")
	}
	f.Exchange("", InvitePath, join)
	join["invite_code"] = f.Invite(sid)
	if _, err := f.DB.Exec("UPDATE codes SET expires=1"); err != nil {
		t.Fatal(err)
	}
	if _, body := f.Post("", InvitePath, join); !strings.Contains(body, "code_expired") {
		t.Fatal("expired invitation")
	}
}

func TestDiagnosticErrors(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	info := f.OK(g, "get_workspace_info", data{})["server"].(data)
	if info["version"] != shared.Version || !strings.Contains(fmt.Sprint(info["capabilities"]), "error_details") {
		t.Fatal(info)
	}
	client := info["client"].(data)
	minimum, recommended := shared.Str(client, "minimum_version"), shared.Str(client, "recommended_version")
	if !goversion.IsValid("go"+minimum) || !goversion.IsValid("go"+recommended) ||
		goversion.Compare("go"+minimum, "go"+recommended) > 0 || goversion.Compare("go"+recommended, "go"+shared.Version) > 0 ||
		client["check"] != "stellaweft-client update --check" {
		t.Fatal("invalid client version policy", client)
	}
	_, body := f.Post(g, "/mcp", data{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": data{"name": "read", "arguments": data{"space_id": sid, "record_id": "R999"}}})
	var r struct {
		Result struct {
			IsError           bool
			StructuredContent data
			Content           []struct{ Text string }
		}
	}
	if json.Unmarshal([]byte(body), &r) != nil || !r.Result.IsError || len(r.Result.Content) != 1 || r.Result.Content[0].Text != "record_unavailable" ||
		r.Result.StructuredContent["code"] != "record_unavailable" || r.Result.StructuredContent["retryable"] != false || r.Result.StructuredContent["suggestion"] != "check_scope" {
		t.Fatal("missing compatible MCP error")
	}
	w := httptest.NewRecorder()
	shared.HTTPError(w, "code_expired", 400)
	if shared.ResponseCode(w.Result()) != "code_expired" || w.Header().Get("Stellaweft-Suggestion") != "request_new_code" || w.Header().Get("Stellaweft-Retryable") != "false" {
		t.Fatal("redemption error")
	}
	for _, v := range []string{"code_expired", "untrusted-proxy-body"} {
		resp := &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(v))}
		if got := shared.ResponseCode(resp); got != "code_expired" && got != "invalid_request" {
			t.Fatal("unsafe HTTP fallback")
		}
	}
}

func TestBoundaries(t *testing.T) {
	f := Setup(t)
	for _, bad := range []string{"host", "origin"} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
		if bad == "host" {
			r.Host = "other.example"
		} else {
			r.Header.Set("Origin", "https://other.example")
		}
		w := httptest.NewRecorder()
		server.Handler(f.DB, []string{"127.0.0.1"}, "", server.DefaultUpdatesPageSize).ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(bad, w.Code)
		}
	}
	created := f.OK(f.Admin, "create_project", data{"name": "new"})
	token := shared.Str(f.Exchange("", DevicePath, data{"device_code": created["device_code"]}), "token")
	if status, _ := f.Post("", DevicePath, data{"device_code": created["device_code"]}); status != 400 {
		t.Fatal("device code reused")
	}
	f.OK(f.Owner, "create_topic", data{"scope": "private", "name": "private subject"})
	if len(f.OK(token, "list_topics", data{"scope": "private"})["items"].([]any)) != 0 {
		t.Fatal("other private topics")
	}
	sid := f.Space()
	g := f.Guest(sid)
	f.OK(f.Owner, "remove_member", data{"space_id": sid, "nickname": "Bob"})
	f.denied(g, "get_workspace_info", data{"space_id": sid})
	if status, _ := f.Post("", InvitePath, data{"invite_code": f.Invite(sid), "project_name": "other", "nickname": "bob"}); status != 400 {
		t.Fatal("historical nickname reused")
	}
}

type authTransport string

func (t authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+string(t))
	return http.DefaultTransport.RoundTrip(r)
}

func TestGoMCPClient(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "跨客户端"})["topic_id"]
	token := f.Guest(sid)
	ctx := t.Context()
	client := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: f.URL + "/mcp", HTTPClient: &http.Client{Transport: authTransport(token)}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "create_invite" || tool.Name == "create_project" {
			t.Fatal("guest discovered admin tool")
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "publish_research", Arguments: data{"space_id": sid, "topic_id": topic, "confirmed": true, "title": "测试", "content": "跨端发现", "type": "finding"}})
	if err != nil || result.IsError {
		t.Fatal(err, result)
	}
	owner := f.OK(f.Owner, "search", data{"space_id": sid, "query": "跨端发现"})
	if len(owner["items"].([]any)) != 1 {
		t.Fatal("owner lookup failed")
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "read", Arguments: data{"space_id": sid, "record_id": "R1"}})
	if err != nil || result.IsError {
		t.Fatal(err, result)
	}
}
