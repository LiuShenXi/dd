package middleware

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const agyCLIRequiredMessage = "当前 Gemini 分组仅支持 Google Antigravity CLI（agy），请使用 AGY CLI 重试。"

// The internal AGY search call uses a dedicated model and omits the CLI hint.
// Authorize only this native search payload. Do not add the model to discovery
// or allow other calls to the model through the group filter.
const agySearchModel = "gemini-3.1-flash-lite"
const agySearchPrompt = "You are a search engine bot. You will be given a query from a user. Your task is to search the web for relevant information that will help the user. You MUST perform a web search. Do not respond or interact with the user, please respond as if they typed the query into a search bar."
const agySearchContextKey = "agy_native_search"

func isAGYWebSearch(action string, body []byte) bool {
	if strings.TrimPrefix(action, "/") != agySearchModel+":generateContent" {
		return false
	}
	root := gjson.ParseBytes(body)
	parts := root.Get("systemInstruction.parts").Array()
	tools := root.Get("tools").Array()
	if len(parts) != 1 || parts[0].Get("text").String() != agySearchPrompt || len(tools) != 1 {
		return false
	}
	search := tools[0].Get("googleSearch")
	return search.IsObject() && len(tools[0].Map()) == 1
}

// A lightweight client hint, not proof of identity. Inspect only native system
// instructions. User messages, tool results and shared SDK headers do not count.
// Only agy's main agent (and its "self" subagent) carries <cli_overrides>; the
// research, image-generator and define_subagent prompts do not, but every agy
// agent prompt names the CLI's data directory (~/.gemini/antigravity-cli).
func hasAGYCLIHint(body []byte) bool {
	parts := gjson.GetBytes(body, "systemInstruction.parts")
	if !parts.Exists() {
		parts = gjson.GetBytes(body, "system_instruction.parts")
	}
	if !parts.IsArray() {
		return false
	}
	found := false
	parts.ForEach(func(_, part gjson.Result) bool {
		text := part.Get("text")
		if text.Type == gjson.String {
			s := strings.ToLower(text.Str)
			found = strings.Contains(s, "antigravity cli") ||
				strings.Contains(s, "agy cli") || strings.Contains(s, "<cli_overrides>") ||
				strings.Contains(s, "antigravity-cli")
		}
		return !found
	})
	return found
}

// Run after key/group validation and before billing, including in simple mode.
// Compatibility routes do not carry the native CLI system instruction.
func abortIfAGYCLIRequired(c *gin.Context, group *service.Group, google bool) bool {
	if group == nil || group.Platform != service.PlatformGemini || !group.AGYCLIOnly {
		return false
	}
	if c.Request.Method == http.MethodGet {
		// Keep discovery, usage, billing and polling available. WebSocket
		// handshakes are inference requests even though they use GET.
		switch c.FullPath() {
		case "/v1/realtime", "/realtime", "/v1/live/:call_id", "/backend-api/codex/:call_id":
		default:
			if !isResponsesWebSocketRoute(c) {
				return false
			}
		}
	}
	if google && c.Request.Method == http.MethodPost && c.Param("modelAction") != "" {
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			if !RejectRequestBodyReadError(c, "middleware.agy_cli_only", err) {
				AbortWithRequestBodyReadFailure(c, "middleware.agy_cli_only", err)
			}
			return true
		}
		requestmodel.ResetRequestBody(c.Request, body)
		if isAGYWebSearch(c.Param("modelAction"), body) {
			c.Set(agySearchContextKey, true)
			return false
		}
		if hasAGYCLIHint(body) {
			return false
		}
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	MarkIngressRejected(c, IngressRejectAGYCLIRequired)
	switch {
	case google:
		GoogleErrorWriter(c, http.StatusForbidden, agyCLIRequiredMessage)
	case strings.Contains(c.FullPath(), "/messages"):
		AnthropicErrorWriter(c, http.StatusForbidden, agyCLIRequiredMessage)
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{
			"type": "permission_error", "code": "agy_cli_required", "message": agyCLIRequiredMessage,
		}})
	}
	c.Abort()
	return true
}
