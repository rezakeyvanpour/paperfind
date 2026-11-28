package papers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

type Query struct {
	Text     string
	From, To int
	Sort     string
}

type Article struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Authors     string   `json:"authors"`
	Abstract    string   `json:"abstract"`
	Snippet     string   `json:"snippet,omitempty"`
	Year        *int     `json:"year"`
	Type        string   `json:"type"`
	Source      string   `json:"source"`
	Providers   []string `json:"providers"`
	DOI         string   `json:"doi,omitempty"`
	SourceURL   string   `json:"sourceUrl"`
	DownloadURL string   `json:"downloadUrl,omitempty"`
	CanDownload bool     `json:"canDownload"`
	PDF         string   `json:"-"`
}

type Provider struct {
	Name   string
	Search func(context.Context, Query) ([]Article, error)
}

type SourceStatus struct {
	Source string `json:"source"`
	Status string `json:"status"`
}

type Result struct {
	Articles []Article      `json:"articles"`
	Count    int            `json:"count"`
	Sources  []SourceStatus `json:"sources"`
}

type Catalog struct {
	Providers []Provider
	LookupPDF func(context.Context, string) string
}

const ResultLimit = 40

func (catalog Catalog) Search(ctx context.Context, query Query) (Result, bool) {
	result := Result{Articles: []Article{}, Sources: make([]SourceStatus, len(catalog.Providers))}
	type outcome struct {
		index    int
		articles []Article
		err      error
	}
	outcomes := make(chan outcome, len(catalog.Providers))
	for index, provider := range catalog.Providers {
		result.Sources[index] = SourceStatus{Source: provider.Name, Status: "disabled"}
		if provider.Search == nil {
			continue
		}
		result.Sources[index].Status = "unavailable"
		go func() {
			providerCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
			defer cancel()
			articles, err := provider.Search(providerCtx, query)
			outcomes <- outcome{index, articles, err}
		}()
	}
	batches := make([][]Article, len(catalog.Providers))
	available := false
	for _, status := range result.Sources {
		if status.Status == "disabled" {
			continue
		}
		select {
		case reply := <-outcomes:
			if reply.err == nil {
				result.Sources[reply.index].Status = "ok"
				batches[reply.index] = reply.articles
				available = true
			}
		case <-ctx.Done():
			return result, false
		}
	}

	keys := make(map[string]int)
	for rank := 0; rank < perProvider; rank++ {
		for index, batch := range batches {
			if rank >= len(batch) {
				continue
			}
			article := batch[rank]
			if article.Title == "" || !isHTTPS(article.SourceURL) {
				continue
			}
			article.DOI = normalizeDOI(article.DOI)
			if !isHTTPS(article.PDF) {
				article.PDF = ""
			}
			key := article.SourceURL
			if article.DOI != "" {
				key = article.DOI
			}
			article.Providers = []string{result.Sources[index].Source}
			if duplicate, exists := keys[key]; exists {
				merge(&result.Articles[duplicate], article)
				continue
			}
			keys[key] = len(result.Articles)
			article.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:24]
			result.Articles = append(result.Articles, article)
		}
	}

	result.Articles = slices.DeleteFunc(result.Articles, func(article Article) bool {
		if query.From == 0 && query.To == 0 {
			return false
		}
		return article.Year == nil || (query.From != 0 && *article.Year < query.From) ||
			(query.To != 0 && *article.Year > query.To)
	})
	year := func(article Article) int {
		if article.Year == nil {
			return 0
		}
		return *article.Year
	}
	switch query.Sort {
	case "newest", "oldest":
		slices.SortStableFunc(result.Articles, func(left, right Article) int {
			first, second := year(left), year(right)
			if first == second {
				return 0
			}
			if first == 0 {
				return 1
			}
			if second == 0 {
				return -1
			}
			if query.Sort == "oldest" {
				return first - second
			}
			return second - first
		})
	}
	if len(result.Articles) > ResultLimit {
		result.Articles = result.Articles[:ResultLimit]
	}
	if catalog.LookupPDF != nil {
		catalog.enrich(ctx, result.Articles)
	}
	result.Count = len(result.Articles)
	return result, available
}

func (catalog Catalog) enrich(ctx context.Context, articles []Article) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	type lookup struct {
		index int
		pdf   string
	}
	replies := make(chan lookup, 6)
	pending := 0
	for index, article := range articles {
		if article.DOI == "" || article.PDF != "" {
			continue
		}
		go func() { replies <- lookup{index, catalog.LookupPDF(ctx, article.DOI)} }()
		pending++
		if pending == cap(replies) {
			break
		}
	}
	for range pending {
		select {
		case response := <-replies:
			if isHTTPS(response.pdf) {
				articles[response.index].PDF = response.pdf
			}
		case <-ctx.Done():
			return
		}
	}
}

func merge(target *Article, other Article) {
	if !slices.Contains(target.Providers, other.Providers[0]) {
		target.Providers = append(target.Providers, other.Providers[0])
	}
	if target.Authors == "" {
		target.Authors = other.Authors
	}
	if target.Abstract == "" {
		target.Abstract = other.Abstract
	}
	if target.Snippet == "" {
		target.Snippet = other.Snippet
	}
	if target.Year == nil {
		target.Year = other.Year
	}
	if target.Type == "" {
		target.Type = other.Type
	}
	if target.PDF == "" {
		target.PDF = other.PDF
	}
}

func normalizeDOI(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi:"} {
		value = strings.TrimPrefix(value, prefix)
	}
	prefix, suffix, found := strings.Cut(value, "/")
	if !found || !strings.HasPrefix(prefix, "10.") || len(prefix) <= 3 || suffix == "" ||
		strings.ContainsFunc(value, func(char rune) bool { return unicode.IsSpace(char) || unicode.IsControl(char) }) {
		return ""
	}
	return value
}

func doiURL(doi string) string {
	if doi == "" {
		return ""
	}
	return (&url.URL{Scheme: "https", Host: "doi.org", Path: "/" + doi}).String()
}

func isHTTPS(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" &&
		(parsed.Port() == "" || parsed.Port() == "443") && parsed.User == nil
}

func yearValue(year int) *int {
	if year < 1 || year > 9999 {
		return nil
	}
	return &year
}
