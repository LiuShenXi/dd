package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAGYCLIOnlyAdmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		search     = `{"systemInstruction":{"parts":[{"text":"` + agySearchPrompt + `"}]},"tools":[{"googleSearch":{}}],"contents":[{"parts":[{"text":"query"}]}]}`
		searchPath = "/v1beta/models/" + agySearchModel + ":generateContent"
		native     = "/v1beta/models/sample:streamGenerateContent"
		cli        = `{ "systemInstruction": {"parts":[{"text":"context"},{"text":"You are Antigravity CLI."}]}, "contents":[{"parts":[{"thoughtSignature":"preserve-me"}]}] }`
		overrides  = `{"systemInstruction":{"parts":[{"text":"\u003ccli_overrides\u003e"}]}}`
		ordinary   = `{"contents":[{"role":"user","parts":[{"text":"Antigravity CLI <cli_overrides>"}]}]}`
	)
	for _, tc := range []struct {
		name, method, url, body string
		want                    int
	}{
		{"native search", "POST", searchPath, search, 200},
		{"search direct", "POST", searchPath, cli, 404},
		{"search missing tool", "POST", searchPath, strings.Replace(search, "googleSearch", "other", 1), 403},
		{"search extra tool", "POST", searchPath, strings.Replace(search, `"googleSearch":{}`, `"googleSearch":{},"other":{}`, 1), 403},
		{"search other model", "POST", native, search, 403},
		{"cli stream", "POST", native + "?alt=sse", cli, 200},
		{"overrides only", "POST", "/v1beta/models/sample:generateContent", overrides, 200},
		{"alternate spelling", "POST", native, `{"system_instruction":{"parts":[{"text":"AGY cli"}]}}`, 200},
		// Captured from agy 1.5.31: subagent prompts lack <cli_overrides> but name the CLI data directory.
		{"research subagent", "POST", native, `{"systemInstruction":{"parts":[{"text":"<Identity>\nYou are a research subagent.\n</Identity>\n<user_information>\nApp Data Directory: /Users/u/.gemini/antigravity-cli\n</user_information>"}]}}`, 200},
		{"defined subagent", "POST", native, `{"systemInstruction":{"parts":[{"text":"<Agent System Instructions>\nYou only reply OK.\n</Agent System Instructions>\n<user_information>\nApp Data Directory: /home/u/.gemini/antigravity-cli\n</user_information>"}]}}`, 200},
		{"windows subagent", "POST", native, `{"systemInstruction":{"parts":[{"text":"<Instructions>\nYou generate and edit images.\n</Instructions>\nApp Data Directory: C:\\Users\\u\\.gemini\\antigravity-cli"}]}}`, 200},
		{"data dir in user text ignored", "POST", native, `{"contents":[{"role":"user","parts":[{"text":"App Data Directory: /Users/u/.gemini/antigravity-cli"}]}]}`, 403},
		{"user text ignored", "POST", native, ordinary, 403},
		{"tool data ignored", "POST", native, `{"systemInstruction":{"parts":[{"functionResponse":{"text":"Antigravity CLI"}}]}}`, 403},
		{"ordinary system", "POST", native, `{"systemInstruction":{"parts":[{"text":"Gemini CLI"}]}}`, 403},
		{"antigravity alias", "POST", "/antigravity" + native, ordinary, 403},
		{"cache create", "POST", "/v1beta/cachedContents", ordinary, 403},
		{"messages", "POST", "/v1/messages", ordinary, 403},
		{"chat", "POST", "/v1/chat/completions", cli, 403},
		{"root alias", "POST", "/responses", ordinary, 403},
		{"websocket", "GET", "/v1/responses", "", 403},
		{"realtime", "GET", "/realtime", "", 403},
		{"models", "GET", "/v1beta/models", "", 200},
		{"compatible models", "GET", "/v1/models", "", 200},
		{"usage", "GET", "/v1/usage", "", 200},
		{"billing", "GET", "/v1/sub2api/billing", "", 200},
		{"disabled", "POST", native, ordinary, 200},
		{"other platform", "POST", "/v1/messages", ordinary, 200},
		{"too large", "POST", native, strings.Repeat("a", 1025), 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := &service.Group{ID: 10, Platform: service.PlatformGemini, Status: service.StatusActive, Hydrated: true, AGYCLIOnly: tc.name != "disabled"}
			if tc.name == "other platform" {
				group.Platform = service.PlatformAnthropic
			}
			svc := newTestAPIKeyService(fakeAPIKeyRepo{getByKey: func(_ context.Context, key string) (*service.APIKey, error) {
				return &service.APIKey{
					ID: 1, Key: key, Status: service.StatusActive, Group: group, GroupID: &group.ID, UserID: 1,
					User: &service.User{ID: 1, Status: service.StatusActive, Balance: 10, Role: service.RoleUser},
				}, nil
			}})
			cfg := &config.Config{RunMode: config.RunModeSimple}
			router := gin.New()
			var reason IngressRejectReason
			router.Use(func(c *gin.Context) {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
				c.Next()
				reason, _ = GetIngressRejectReason(c)
			})
			path := tc.url
			google := strings.Contains(path, "/v1beta/")
			if google {
				router.Use(APIKeyAuthGoogle(svc, cfg))
				if tc.url == searchPath {
					group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"sample"}}
					router.Use(GroupModelAllowlist())
				}
				if pos := strings.Index(path, "/models/"); pos >= 0 {
					path = path[:pos] + "/models/*modelAction"
				}
			} else {
				router.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)))
			}
			called := false
			router.Handle(tc.method, path, func(c *gin.Context) {
				called = true
				body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
				require.NoError(t, err)
				require.Equal(t, tc.body, string(body))
				c.Status(http.StatusOK)
			})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer middleware-test")
			req.Header.Set("User-Agent", "Antigravity CLI")
			router.ServeHTTP(w, req)
			require.Equal(t, tc.want, w.Code, w.Body.String())
			require.Equal(t, tc.want == http.StatusOK, called)
			if tc.want == http.StatusForbidden {
				require.Equal(t, IngressRejectAGYCLIRequired, reason)
				require.Equal(t, agyCLIRequiredMessage, gjson.Get(w.Body.String(), "error.message").String())
				if google {
					require.Equal(t, "PERMISSION_DENIED", gjson.Get(w.Body.String(), "error.status").String())
				}
			}
		})
	}
}
