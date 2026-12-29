package service

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

// The bundled pages are private editorial starting points, never a public fallback.
//
//go:embed publicPages.json
var publicPageTemplates []byte

type PublicPageSection struct {
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
	Steps      []string `json:"steps,omitempty"`
}

type PublicPage struct {
	Path        string              `json:"path"`
	Kind        string              `json:"kind"`
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Updated     string              `json:"updated"`
	Sections    []PublicPageSection `json:"sections"`
	Related     []string            `json:"related"`
}

type ManagedPage struct {
	PublicPage
	Visible bool `json:"visible"`
}

// Store the reviewed text with its approval in a single row per path. A later
// template edit cannot silently change approved copy, and editing different
// pages concurrently never rewrites the rest of the catalog.
func pageSettingKey(path string) string {
	return "public_page:" + path
}

func (s *SettingService) GetManagedPages(ctx context.Context) ([]ManagedPage, error) {
	var pages []ManagedPage
	if err := json.Unmarshal(publicPageTemplates, &pages); err != nil {
		return nil, err
	}
	keys := make([]string, len(pages))
	for i, page := range pages {
		keys[i] = pageSettingKey(page.Path)
	}
	values, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, err
	}
	for i, key := range keys {
		page := &pages[i]
		page.Visible = false
		raw, ok := values[key]
		if !ok {
			continue
		}
		var saved ManagedPage
		if json.Unmarshal([]byte(raw), &saved) != nil || saved.Path != page.Path || saved.Kind != page.Kind || saved.validate() != nil {
			return nil, errors.New("invalid stored public page")
		}
		// Routes and links always come from the server's allowlist.
		saved.Related = page.Related
		*page = saved
	}
	return pages, nil
}

// GetPublishedPages is the shared, role-independent projection for both the
// anonymous API and the HTML renderer. An index never grants access to children.
func (s *SettingService) GetPublishedPages(ctx context.Context) ([]PublicPage, error) {
	pages, err := s.GetManagedPages(ctx)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]bool, len(pages))
	for _, page := range pages {
		visible[page.Path] = page.Visible
	}
	published := make([]PublicPage, 0, len(pages))
	for _, page := range pages {
		if !page.Visible {
			continue
		}
		page.Related = slices.DeleteFunc(page.Related, func(path string) bool {
			return !strings.HasPrefix(path, "/plans/") && !visible[path]
		})
		published = append(published, page.PublicPage)
	}
	return published, nil
}

func (s *SettingService) UpdateManagedPage(ctx context.Context, edit ManagedPage) ([]ManagedPage, error) {
	pages, err := s.GetManagedPages(ctx)
	if err != nil {
		return nil, err
	}
	for i, current := range pages {
		if current.Path != edit.Path {
			continue
		}
		edit.Kind, edit.Related, edit.Updated = current.Kind, current.Related, current.Updated
		if err := edit.validate(); err != nil {
			return nil, err
		}
		if current.Title != edit.Title || current.Description != edit.Description ||
			!slices.EqualFunc(current.Sections, edit.Sections, func(a, b PublicPageSection) bool {
				return a.Heading == b.Heading && slices.Equal(a.Paragraphs, b.Paragraphs) && slices.Equal(a.Steps, b.Steps)
			}) {
			edit.Updated = timezone.Now().Format(time.DateOnly)
		}
		raw, err := json.Marshal(edit)
		if err != nil {
			return nil, err
		}
		if err := s.settingRepo.Set(ctx, pageSettingKey(current.Path), string(raw)); err != nil {
			return nil, err
		}
		pages[i] = edit
		return pages, nil
	}
	return nil, infraerrors.BadRequest("INVALID_PUBLIC_PAGE", "Unknown page path")
}

func (p PublicPage) validate() error {
	total := 0
	validText := func(text string, limit int, multiline bool) bool {
		n := utf8.RuneCountInString(text)
		total += n
		return n <= limit && total <= 50000 && strings.TrimSpace(text) != "" &&
			strings.IndexFunc(text, func(r rune) bool {
				return unicode.IsControl(r) && !(multiline && (r == '\n' || r == '\r' || r == '\t'))
			}) < 0
	}
	if !validText(p.Title, 200, false) || !validText(p.Description, 1000, true) {
		return infraerrors.BadRequest("INVALID_PUBLIC_PAGE", "Invalid page title or description")
	}
	if p.Sections == nil || len(p.Sections) > 40 || (len(p.Sections) == 0 && p.Kind != "index" && p.Kind != "pricing") {
		return infraerrors.BadRequest("INVALID_PUBLIC_PAGE", "Invalid page sections")
	}
	for _, section := range p.Sections {
		if !validText(section.Heading, 200, false) || section.Paragraphs == nil ||
			len(section.Paragraphs)+len(section.Steps) == 0 || len(section.Paragraphs) > 100 || len(section.Steps) > 100 {
			return infraerrors.BadRequest("INVALID_PUBLIC_PAGE", "Invalid section heading or item count")
		}
		for _, lines := range [][]string{section.Paragraphs, section.Steps} {
			for _, text := range lines {
				if !validText(text, 5000, true) {
					return infraerrors.BadRequest("INVALID_PUBLIC_PAGE", "Invalid paragraph, step or page length")
				}
			}
		}
	}
	return nil
}
