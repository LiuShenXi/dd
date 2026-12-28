//go:build embed

package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Use only bounded categories in the existing access log. Do not store referrer
// URLs, arbitrary query values, identifiers, or raw user agents. Labels are
// self-reported traffic hints, never proof of an AI citation or a unique visit.
func labelPublicRequest(c *gin.Context) {
	if c.Request.Method != http.MethodGet {
		return
	}
	ctx := c.Request.Context()
	l := logger.FromContext(ctx).With(zap.String("public_source", publicSource(c.Request)))
	c.Request = c.Request.WithContext(logger.IntoContext(ctx, l))
}

func publicSource(r *http.Request) string {
	agent := strings.ToLower(r.UserAgent())
	for _, name := range []string{"googlebot", "bingbot", "baiduspider", "sogou web spider", "360spider", "oai-searchbot", "claude-searchbot", "perplexitybot", "chatgpt-user", "claude-user", "perplexity-user", "gptbot", "claudebot"} {
		if strings.Contains(agent, name) {
			return "bot:" + name
		}
	}
	if strings.Contains(agent, "bot") || strings.Contains(agent, "spider") {
		return "bot:other"
	}
	source := strings.ToLower(r.URL.Query().Get("utm_source"))
	switch source {
	case "bilibili", "csdn", "douyin", "github", "juejin", "member", "reddit", "support", "v2ex", "wechat", "weixin_channels", "x", "xiaohongshu", "youtube", "zhihu", "chatgpt.com", "segmentfault", "linuxdo":
		return "campaign:" + source
	}
	if ref, err := url.Parse(r.Referer()); err == nil && ref.Host != "" {
		host := strings.ToLower(ref.Hostname())
		for _, domain := range []string{"google.com", "google.com.hk", "bing.com", "baidu.com", "sogou.com", "so.com", "chatgpt.com", "claude.ai", "perplexity.ai", "doubao.com", "kimi.com", "deepseek.com", "yuanbao.tencent.com", "zhihu.com", "bilibili.com", "github.com", "juejin.cn", "csdn.net", "weixin.qq.com", "xiaohongshu.com", "v2ex.com", "linux.do"} {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return "ref:" + domain
			}
		}
	}
	return "unknown"
}
