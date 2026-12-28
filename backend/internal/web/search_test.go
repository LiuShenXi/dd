//go:build embed

package web

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPublicSearchCatalog(t *testing.T) {
	settings := &mockSettingsProvider{settings: map[string]any{"site_name": "海上列车"}}
	server, err := NewFrontendServer(settings)
	require.NoError(t, err)
	require.NotNil(t, server.search, "build frontend before testing -tags embed")
	prices := PublicProducts{}
	for _, p := range server.search.pages {
		if p.Kind == "plan" {
			prices[p.Path] = PublicProduct{Status: "pilot", Rules: "规则 <script>unsafe()</script>", Tiers: []PublicTier{{Name: "一等座", Price: "75", Days: 28, Cycle: 7, Quota: "320", Concurrency: 2}}}
		}
	}
	reads := 0
	server.SetProductReader(func(context.Context) (PublicProducts, error) { reads++; return prices, nil })
	app := gin.New()
	app.Use(server.Middleware())
	get := func(path string, status int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "https://teamsub2.monasapi.com"+path, nil)
		app.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, path)
		return w
	}
	robots := get("/robots.txt", 200)
	require.Contains(t, robots.Header().Get("Content-Type"), "text/plain")
	require.Contains(t, robots.Body.String(), "Sitemap: https://seatrainapi.com/sitemap.xml")
	var m sitemap
	site := get("/sitemap.xml", 200)
	require.Contains(t, site.Header().Get("Content-Type"), "xml")
	require.NoError(t, xml.Unmarshal(site.Body.Bytes(), &m))
	require.Len(t, m.URLs, 20)
	require.Len(t, prices, 4)
	schema := regexp.MustCompile(`<script[^>]*type="application/ld\+json"[^>]*>(.*?)</script>`)
	for _, url := range m.URLs {
		path := strings.TrimPrefix(url.Loc, "https://seatrainapi.com")
		require.True(t, strings.HasPrefix(path, "/"))
		require.NotEqual(t, "/home", path)
		page := server.search.byPath[path]
		require.NotEmpty(t, page.Title)
		resp := get(path+"?utm_source=test", 200)
		require.Empty(t, resp.Header().Get("X-Robots-Tag"))
		b := resp.Body.String()
		require.Contains(t, b, "<title>"+page.Head.Title+"</title>")
		require.Contains(t, b, `rel="canonical" href="`+url.Loc+`"`)
		require.NotContains(t, b, "utm_source")
		require.Contains(t, b, `name="description"`)
		require.Contains(t, b, "<h1")
		match := schema.FindStringSubmatch(b)
		require.Len(t, match, 2)
		require.True(t, json.Valid([]byte(match[1])))
		if page.Kind == "article" {
			require.Contains(t, b, page.Sections[0].Heading)
		}
		if page.Kind == "plan" {
			require.Contains(t, b, "¥75")
			require.Contains(t, b, "试点中")
			require.NotContains(t, b, "<script>unsafe()")
		}
		require.NotContains(t, b, NonceHTMLPlaceholder)
	}
	require.Equal(t, 1, reads)
	for _, path := range []string{"/", "/home", "/index.html"} {
		body := get(path, 200).Body.String()
		require.Contains(t, body, "<title>海上列车｜AI大模型拼车中转站｜GPT、Gemini、Claude 拼车</title>")
		require.Contains(t, body, `rel="canonical" href="https://seatrainapi.com/"`)
		require.Contains(t, body, "¥75")
	}
	for _, path := range []string{"/login", "/register", "/admin/settings", "/usage", "/payment/result"} {
		resp := get(path, 200)
		require.Equal(t, "noindex", resp.Header().Get("X-Robots-Tag"))
		require.NotContains(t, resp.Body.String(), `rel="canonical"`)
	}
	get("/guides/unknown", 404)
	get("/plans/nonexistent", 404)
	get("/search-catalog.json", 404)
	server.InvalidateCache()
	delete(prices, "/plans/gemini-carpool")
	get("/plans/gemini-carpool", 404)
	require.NotContains(t, get("/sitemap.xml", 200).Body.String(), "/plans/gemini-carpool")
	server.SetProductReader(func(context.Context) (PublicProducts, error) { return nil, context.DeadlineExceeded })
	server.InvalidateCache()
	get("/sitemap.xml", 503)
	require.NotContains(t, get("/pricing", 200).Body.String(), "¥75")
	for key, value := range map[string]any{"site_name": "Private", "backend_mode_enabled": true, "home_content": "https://example.org", "compact_home_enabled": true} {
		settings.settings = map[string]any{"site_name": "海上列车", key: value}
		server.InvalidateCache()
		require.NotContains(t, get("/", 200).Body.String(), `rel="canonical"`)
	}
}

func TestPublicSourceUsesOnlyKnownCategories(t *testing.T) {
	for _, tc := range []struct{ query, ref, agent, want string }{
		{"utm_source=zhihu&user=123", "", "", "campaign:zhihu"},
		{"utm_source=private", "https://unknown.example/secret", "", "unknown"},
		{"", "https://www.google.com/search?q=private", "", "ref:google.com"},
		{"", "https://notgoogle.com/", "", "unknown"},
		{"utm_source=github", "", "Mozilla OAI-SearchBot/1.0", "bot:oai-searchbot"},
	} {
		req := httptest.NewRequest("GET", "/guides?"+tc.query, nil)
		req.Header.Set("Referer", tc.ref)
		req.Header.Set("User-Agent", tc.agent)
		require.Equal(t, tc.want, publicSource(req))
	}
}
