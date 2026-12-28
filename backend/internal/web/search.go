//go:build embed

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Vite exports the exact same editorial content and head data that Vue uses.
// Only the base shell is cached globally. URLs, prices and nonces are per response.
type searchPage struct {
	Path, Kind, Title, Description, Updated string
	Related                                 []string
	Sections                                []struct {
		Heading           string
		Paragraphs, Steps []string
	}
	Head struct {
		Title, Canonical string
		Properties       map[string]string
		Schema           any
	}
}

type searchCatalog struct {
	pages  []searchPage
	byPath map[string]searchPage
	read   ProductReader
	mu     sync.Mutex
	prices PublicProducts
	until  time.Time
}

func readSearchCatalog(files fs.FS) (*searchCatalog, error) {
	data, err := fs.ReadFile(files, "search-catalog.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} // older frontend bundles
	if err != nil {
		return nil, err
	}
	sc := &searchCatalog{byPath: make(map[string]searchPage)}
	if err = json.Unmarshal(data, &sc.pages); err != nil {
		return nil, err
	}
	for _, p := range sc.pages {
		sc.byPath[p.Path] = p
	}
	return sc, nil
}

func (s *FrontendServer) SetProductReader(read ProductReader) {
	if s.search != nil {
		s.search.read = read
	}
}

func (sc *searchCatalog) invalidate() {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	sc.until = time.Time{}
}

// Coalesce crawler bursts and bound the cost of an unavailable price source.
// On failure never publish stale prices or infer that a product was withdrawn.
func (sc *searchCatalog) products(ctx context.Context) PublicProducts {
	if sc.read == nil {
		return nil
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if time.Now().Before(sc.until) {
		return sc.prices
	}
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	prices, err := sc.read(ctx)
	if err != nil {
		sc.prices = nil
		sc.until = time.Now().Add(3 * time.Second)
	} else {
		sc.prices = prices
		sc.until = time.Now().Add(30 * time.Second)
	}
	return sc.prices
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemap struct {
	XMLName   xml.Name     `xml:"urlset"`
	Namespace string       `xml:"xmlns,attr"`
	URLs      []sitemapURL `xml:"url"`
}

func (sc *searchCatalog) serve(c *gin.Context, shell []byte, nonce string) bool {
	path := c.Request.URL.Path
	if path != "/" {
		path = strings.TrimSuffix(path, "/")
	}
	if path == "/home" || path == "/index.html" {
		path = "/"
	}
	switch path {
	case "/robots.txt":
		// The wildcard includes search agents. No separate training preference
		// or user-agent-specific content is introduced here.
		c.Data(200, "text/plain; charset=utf-8", []byte("User-agent: *\nAllow: /\nAllow: /api/v1/home/products\nAllow: /api/v1/home/model-estimates\nAllow: /api/v1/settings/public\nDisallow: /api/\nDisallow: /internal/\nDisallow: /v1/\nDisallow: /v1beta/\n\nSitemap: "+sc.byPath["/"].Head.Canonical+"sitemap.xml\n"))
		c.Abort()
		return true
	case "/sitemap.xml":
		products := sc.products(c.Request.Context())
		if products == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return true
		}
		m := sitemap{Namespace: "http://www.sitemaps.org/schemas/sitemap/0.9"}
		for _, p := range sc.pages {
			if _, visible := products[p.Path]; p.Kind == "plan" && !visible {
				continue
			}
			last := p.Updated
			if p.Kind == "pricing" {
				last = ""
			} // prices can change separately
			m.URLs = append(m.URLs, sitemapURL{p.Head.Canonical, last})
		}
		c.XML(200, m)
		c.Abort()
		return true
	}
	page, ok := sc.byPath[path]
	if !ok {
		if strings.HasPrefix(path, "/plans/") || strings.HasPrefix(path, "/guides/") || path == "/plans" {
			notFound(c, shell, nonce)
			return true
		}
		return false
	}
	view := searchView{Page: page}
	var products PublicProducts
	switch page.Kind {
	case "home", "plan", "pricing":
		products = sc.products(c.Request.Context())
		if _, visible := products[path]; page.Kind == "plan" && products != nil && !visible {
			notFound(c, shell, nonce)
			return true
		}
		for _, p := range sc.pages {
			product, ok := products[p.Path]
			if !ok || (page.Kind == "plan" && p.Path != path) {
				continue
			}
			view.Products = append(view.Products, searchProduct{p, product, productStatus[product.Status]})
		}
	case "index":
		for _, p := range sc.pages {
			if p.Kind == "article" {
				view.Guides = append(view.Guides, p)
			}
		}
	}
	for _, link := range page.Related {
		if p, ok := sc.byPath[link]; ok {
			if _, visible := products[link]; products != nil && p.Kind == "plan" && !visible {
				continue
			}
			view.Links = append(view.Links, p)
		}
	}

	var head, body bytes.Buffer
	if err := searchHead.Execute(&head, page); err != nil {
		return false
	}
	if err := searchBody.Execute(&body, view); err != nil {
		return false
	}
	start, end := bytes.Index(shell, []byte("<title>")), bytes.Index(shell, []byte("</title>"))
	if start < 0 || end <= start {
		return false
	}
	result := make([]byte, 0, len(shell)+head.Len()+body.Len())
	result = append(result, shell[:start]...)
	result = append(result, head.Bytes()...)
	result = append(result, shell[end+len("</title>"):]...)
	result = bytes.Replace(result, []byte(`<div id="app"></div>`), body.Bytes(), 1)
	labelPublicRequest(c)
	c.Data(200, "text/html; charset=utf-8", replaceNoncePlaceholder(result, nonce))
	c.Abort()
	return true
}

func notFound(c *gin.Context, shell []byte, nonce string) {
	c.Header("X-Robots-Tag", "noindex")
	shell = bytes.Replace(shell, []byte(`<div id="app"></div>`), []byte(`<div id="app"><h1>404 · 页面不存在</h1><a href="/">返回海上列车</a></div>`), 1)
	c.Data(404, "text/html; charset=utf-8", replaceNoncePlaceholder(shell, nonce))
	c.Abort()
}

type searchProduct struct {
	Page searchPage
	PublicProduct
	Label string
}
type searchView struct {
	Page          searchPage
	Products      []searchProduct
	Guides, Links []searchPage
}

var productStatus = map[string]string{"available": "在售", "pilot": "试点中", "soon": "即将推出", "sold_out": "已售罄"}

var searchHead = template.Must(template.New("head").Parse(`<title>{{.Head.Title}}</title>
<link data-search rel="canonical" href="{{.Head.Canonical}}">
<meta data-search name="description" content="{{.Description}}">
{{range $prop,$value:=.Head.Properties}}<meta data-search property="{{$prop}}" content="{{$value}}">
{{end}}<script data-search type="application/ld+json" nonce="__CSP_NONCE_VALUE__">{{.Head.Schema}}</script>`))

var searchBody = template.Must(template.New("public").Parse(`<div id="app"><main class="mx-auto max-w-4xl px-5 py-12 leading-8 dark:text-white">
<nav><a href="/">海上列车</a> · <a href="/pricing">套餐对比</a> · <a href="/guides">使用教程</a> · <a href="/faq">常见问题</a> · <a href="/login">登录</a></nav>
<article><h1 class="my-6 text-3xl font-bold">{{if eq .Page.Kind "home"}}海上列车{{else}}{{.Page.Title}}{{end}}</h1>
{{if .Page.Updated}}<time datetime="{{.Page.Updated}}">{{.Page.Updated}}</time>{{end}}
<p>{{.Page.Description}}</p>
{{range .Products}}<section><h2 class="mt-6 text-xl font-semibold"><a href="{{.Page.Path}}">{{.Page.Title}}</a> · {{.Label}}</h2>
{{range .Tiers}}<p>{{.Name}} · ¥{{.Price}} / {{.Days}} 天 · {{if .Cycle}}每 {{.Cycle}} 天{{else}}本期{{end}}额度 {{.Quota}}{{if .Concurrency}} · 并发 {{.Concurrency}}{{end}}</p>{{end}}
{{if and (eq $.Page.Kind "plan") .Rules}}<div class="whitespace-pre-wrap break-words">{{.Rules}}</div>{{end}}</section>{{end}}
{{range .Page.Sections}}<section><h2 class="mt-6 text-xl font-semibold">{{.Heading}}</h2>
{{range .Paragraphs}}<p class="my-3 whitespace-pre-wrap">{{.}}</p>{{end}}
{{if .Steps}}<ol class="list-decimal pl-6">{{range .Steps}}<li class="whitespace-pre-wrap">{{.}}</li>{{end}}</ol>{{end}}</section>{{end}}
{{range .Guides}}<h2 class="mt-6 text-xl font-semibold"><a href="{{.Path}}">{{.Title}}</a></h2><p>{{.Description}}</p>{{end}}
</article><nav class="mt-8">{{range .Links}}<p><a href="{{.Path}}">{{.Title}}</a></p>{{end}}</nav></main></div>`))
