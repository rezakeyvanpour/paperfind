package papers

import (
	"context"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

type repository struct{ name, domain, path string }

var irRepositories = []repository{
	{"SID", "sid.ir", "/paper/"},
	{"Civilica", "civilica.com", "/doc/"},
	{"Magiran", "magiran.com", "/paper/"},
}

var articleNumber = regexp.MustCompile(`^[0-9]+$`)
var publicationYear = regexp.MustCompile(`^(19[0-9]{2}|20[0-9]{2})([-/. T]|$)`)

func (repo repository) articleURL(raw string) string {
	if !isHTTPS(raw) {
		return ""
	}
	parsed, _ := url.Parse(raw)
	if host := strings.ToLower(parsed.Hostname()); host != repo.domain && host != "www."+repo.domain {
		return ""
	}
	if strings.HasSuffix(parsed.Path, "/") {
		parsed.Path = strings.TrimSuffix(parsed.Path, "/")
		parsed.RawPath = ""
	}
	if path.Clean(parsed.Path) != parsed.Path || !strings.HasPrefix(parsed.Path, repo.path) {
		return ""
	}
	identifier, _, _ := strings.Cut(strings.TrimPrefix(parsed.Path, repo.path), "/")
	if !articleNumber.MatchString(identifier) {
		return ""
	}
	parsed.RawQuery, parsed.Fragment = "", ""
	parsed.ForceQuery = false
	return parsed.String()
}

func (api *adapters) iranian(ctx context.Context, query Query, repo repository) ([]Article, error) {
	var response struct {
		Web struct {
			Results []struct{ Title, URL, Description string }
		}
	}
	params := url.Values{"q": {query.Text + " site:" + repo.domain}, "count": {"20"}, "text_decorations": {"false"}, "extra_snippets": {"false"}}
	if err := api.json(ctx, "https://api.search.brave.com/res/v1/web/search", params,
		map[string]string{"X-Subscription-Token": api.config.BraveKey}, &response); err != nil {
		return nil, err
	}
	results := make([]Article, 0, perProvider)
	seen := make(map[string]bool)
	for _, entry := range response.Web.Results {
		source := repo.articleURL(entry.URL)
		if source == "" || seen[source] {
			continue
		}
		seen[source] = true
		results = append(results, Article{Title: plainText(entry.Title), Snippet: plainText(entry.Description),
			Type: "article", Source: repo.name, SourceURL: source})
		if len(results) == perProvider {
			break
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	var pending sync.WaitGroup
	for index := range results {
		pending.Go(func() { api.readCitation(ctx, &results[index]) })
	}
	pending.Wait()
	return results, nil
}

func (api *adapters) readCitation(ctx context.Context, article *Article) {
	body, err := api.get(ctx, article.SourceURL, nil, nil)
	if err != nil {
		return
	}
	defer body.Close()
	meta := make(map[string][]string)
	tokenizer := html.NewTokenizer(io.LimitReader(body, 768<<10))
	for next := tokenizer.Next(); next != html.ErrorToken; next = tokenizer.Next() {
		if next == html.EndTagToken {
			tag, _ := tokenizer.TagName()
			if string(tag) == "head" {
				break
			}
		}
		if next != html.StartTagToken && next != html.SelfClosingTagToken {
			continue
		}
		tag, attributes := tokenizer.TagName()
		if string(tag) == "body" {
			break
		}
		if string(tag) != "meta" {
			continue
		}
		var key, content string
		for attributes {
			var name, value []byte
			name, value, attributes = tokenizer.TagAttr()
			switch string(name) {
			case "name", "property":
				key = strings.ToLower(string(value))
			case "content":
				content = cleanSpace(string(value))
			}
		}
		if key != "" && content != "" {
			meta[key] = append(meta[key], content)
		}
	}
	pick := func(keys ...string) string {
		for _, key := range keys {
			if values := meta[key]; len(values) > 0 {
				return values[0]
			}
		}
		return ""
	}
	if title := pick("citation_title", "dc.title", "dcterms.title"); title != "" {
		article.Title = title
	}
	names := meta["citation_author"]
	if len(names) == 0 {
		names = meta["dc.creator"]
	}
	article.Authors = strings.Join(names, "، ")
	article.Abstract = plainText(pick("citation_abstract", "dc.description.abstract", "dcterms.abstract"))
	article.DOI = normalizeDOI(pick("citation_doi", "dc.identifier.doi"))
	date := pick("citation_publication_date", "citation_date", "dc.date.issued", "dc.date", "article:published_time")
	if match := publicationYear.FindStringSubmatch(date); len(match) > 1 {
		year, _ := strconv.Atoi(match[1])
		article.Year = yearValue(year)
	}
}
