package papers

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const perProvider = 15

type ProviderConfig struct {
	Contact, SemanticScholarKey, OpenAlexKey, BraveKey, UnpaywallEmail string
}

type adapters struct {
	client    *http.Client
	config    ProviderConfig
	arxivGate chan struct{}
	arxivLast time.Time
}

func NewCatalog(config ProviderConfig) Catalog {
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	api := &adapters{client: client, config: config, arxivGate: make(chan struct{}, 1)}
	catalog := Catalog{Providers: []Provider{{"Crossref", api.crossref}, {"arXiv", api.arxiv}, {"Semantic Scholar", api.semantic}, {"OpenAlex", nil}}}
	if config.OpenAlexKey != "" {
		catalog.Providers[3].Search = api.openAlex
	}
	for _, repository := range irRepositories {
		provider := Provider{Name: repository.name}
		if config.BraveKey != "" {
			provider.Search = func(ctx context.Context, query Query) ([]Article, error) {
				return api.iranian(ctx, query, repository)
			}
		}
		catalog.Providers = append(catalog.Providers, provider)
	}
	if config.UnpaywallEmail != "" {
		catalog.LookupPDF = api.unpaywall
	}
	return catalog
}

func (api *adapters) get(ctx context.Context, endpoint string, params url.Values, headers map[string]string) (io.ReadCloser, error) {
	if len(params) != 0 {
		endpoint += "?" + params.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	agent := "PaperFind/1.0"
	if api.config.Contact != "" {
		agent += " (mailto:" + api.config.Contact + ")"
	}
	request.Header.Set("User-Agent", agent)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := api.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("upstream status %d", response.StatusCode)
	}
	return response.Body, nil
}

func (api *adapters) json(ctx context.Context, endpoint string, params url.Values, headers map[string]string, output any) error {
	body, err := api.get(ctx, endpoint, params, headers)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(output)
}

func (api *adapters) crossref(ctx context.Context, query Query) ([]Article, error) {
	params := url.Values{"query.bibliographic": {query.Text}, "rows": {strconv.Itoa(perProvider)},
		"select": {"DOI,URL,title,container-title,type,abstract,author,published"}}
	if api.config.Contact != "" {
		params.Set("mailto", api.config.Contact)
	}
	var filters []string
	if query.From != 0 {
		filters = append(filters, fmt.Sprintf("from-pub-date:%d-01-01", query.From))
	}
	if query.To != 0 {
		filters = append(filters, fmt.Sprintf("until-pub-date:%d-12-31", query.To))
	}
	if len(filters) > 0 {
		params.Set("filter", strings.Join(filters, ","))
	}
	if query.Sort != "relevance" {
		params.Set("sort", "published")
		params.Set("order", sortOrder(query))
	}
	type item struct {
		Title                    []string
		ContainerTitle           []string `json:"container-title"`
		DOI, URL, Type, Abstract string
		Author                   []struct {
			Given, Family string
			Name          string
		}
		Published struct {
			DateParts [][]int `json:"date-parts"`
		}
	}
	var payload struct{ Message struct{ Items []item } }
	if err := api.json(ctx, "https://api.crossref.org/works", params, nil, &payload); err != nil {
		return nil, err
	}
	var results []Article
	for _, entry := range payload.Message.Items {
		article := Article{Title: plainText(first(entry.Title)), Type: entry.Type, DOI: entry.DOI,
			Source: first(entry.ContainerTitle), SourceURL: doiURL(normalizeDOI(entry.DOI)), Abstract: plainText(entry.Abstract)}
		if article.SourceURL == "" {
			article.SourceURL = entry.URL
		}
		if article.Source == "" {
			article.Source = "Crossref"
		}
		if parts := entry.Published.DateParts; len(parts) > 0 && len(parts[0]) > 0 {
			article.Year = yearValue(parts[0][0])
		}
		var authors []string
		for _, author := range entry.Author {
			name := strings.TrimSpace(author.Given + " " + author.Family)
			if name == "" {
				name = author.Name
			}
			if name != "" {
				authors = append(authors, name)
			}
		}
		article.Authors = strings.Join(authors, "، ")
		results = append(results, article)
	}
	return results, nil
}

func (api *adapters) semantic(ctx context.Context, query Query) ([]Article, error) {
	var response struct {
		Data []struct {
			Title, Abstract, URL, Venue string
			Year                        int
			Authors                     []struct{ Name string }
			ExternalIDs                 struct{ DOI, ArXiv string }
			OpenAccessPDF               struct{ URL string }
			PublicationTypes            []string
		}
	}
	params := url.Values{"query": {query.Text}, "limit": {strconv.Itoa(perProvider)},
		"fields": {"title,abstract,url,venue,year,authors,externalIds,openAccessPdf,publicationTypes"}}
	if query.From != 0 || query.To != 0 {
		bound := func(year int) string {
			if year == 0 {
				return ""
			}
			return strconv.Itoa(year)
		}
		params.Set("year", bound(query.From)+"-"+bound(query.To))
	}
	headers := map[string]string{}
	if api.config.SemanticScholarKey != "" {
		headers["x-api-key"] = api.config.SemanticScholarKey
	}
	if err := api.json(ctx, "https://api.semanticscholar.org/graph/v1/paper/search", params, headers, &response); err != nil {
		return nil, err
	}
	var results []Article
	for _, entry := range response.Data {
		article := Article{Title: entry.Title, Abstract: entry.Abstract, SourceURL: entry.URL,
			Source: entry.Venue, Year: yearValue(entry.Year), DOI: entry.ExternalIDs.DOI,
			Type: first(entry.PublicationTypes), PDF: entry.OpenAccessPDF.URL}
		if entry.ExternalIDs.ArXiv != "" {
			article.SourceURL = arxivURL("abs", entry.ExternalIDs.ArXiv)
		}
		if article.Source == "" {
			article.Source = "Semantic Scholar"
		}
		var names []string
		for _, author := range entry.Authors {
			if author.Name != "" {
				names = append(names, author.Name)
			}
		}
		article.Authors = strings.Join(names, "، ")
		results = append(results, article)
	}
	return results, nil
}

type location struct {
	IsOA    bool   `json:"is_oa"`
	PDF     string `json:"pdf_url"`
	Landing string `json:"landing_page_url"`
	Source  struct {
		Name string `json:"display_name"`
	}
}

func (api *adapters) openAlex(ctx context.Context, query Query) ([]Article, error) {
	var response struct {
		Results []struct {
			ID, DOI, Title, Type string
			Year                 int              `json:"publication_year"`
			Primary              location         `json:"primary_location"`
			Best                 location         `json:"best_oa_location"`
			Abstract             map[string][]int `json:"abstract_inverted_index"`
			Authorships          []struct {
				Author struct {
					Name string `json:"display_name"`
				}
			}
		}
	}
	params := url.Values{"search": {query.Text}, "api_key": {api.config.OpenAlexKey}, "per-page": {strconv.Itoa(perProvider)},
		"select": {"id,doi,title,type,publication_year,primary_location,best_oa_location,abstract_inverted_index,authorships"}}
	var filters []string
	if query.From != 0 {
		filters = append(filters, fmt.Sprintf("from_publication_date:%d-01-01", query.From))
	}
	if query.To != 0 {
		filters = append(filters, fmt.Sprintf("to_publication_date:%d-12-31", query.To))
	}
	if len(filters) != 0 {
		params.Set("filter", strings.Join(filters, ","))
	}
	if query.Sort != "relevance" {
		params.Set("sort", "publication_year:"+sortOrder(query))
	}
	if err := api.json(ctx, "https://api.openalex.org/works", params, nil, &response); err != nil {
		return nil, err
	}
	var results []Article
	for _, entry := range response.Results {
		article := Article{Title: entry.Title, Abstract: reconstruct(entry.Abstract), DOI: entry.DOI,
			Type: entry.Type, Year: yearValue(entry.Year), Source: entry.Primary.Source.Name, SourceURL: entry.Primary.Landing}
		if !isHTTPS(article.SourceURL) {
			article.SourceURL = doiURL(normalizeDOI(entry.DOI))
		}
		if article.SourceURL == "" {
			article.SourceURL = entry.ID
		}
		if article.Source == "" {
			article.Source = "OpenAlex"
		}
		if entry.Best.IsOA {
			article.PDF = entry.Best.PDF
		}
		if article.PDF == "" && entry.Primary.IsOA {
			article.PDF = entry.Primary.PDF
		}
		var names []string
		for _, author := range entry.Authorships {
			if author.Author.Name != "" {
				names = append(names, author.Author.Name)
			}
		}
		article.Authors = strings.Join(names, "، ")
		results = append(results, article)
	}
	return results, nil
}

func (api *adapters) arxiv(ctx context.Context, query Query) ([]Article, error) {
	select {
	case api.arxivGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-api.arxivGate }()
	if delay := time.Until(api.arxivLast.Add(3 * time.Second)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	api.arxivLast = time.Now()
	escaped := strings.NewReplacer("\\", " ", "\"", " ").Replace(query.Text)
	expression := `all:"` + escaped + `"`
	if query.From != 0 || query.To != 0 {
		start, end := max(query.From, 1900), query.To
		if end == 0 {
			end = 2099
		}
		expression += fmt.Sprintf(" AND submittedDate:[%d01010000 TO %d12312359]", start, end)
	}
	params := url.Values{"search_query": {expression}, "max_results": {strconv.Itoa(perProvider)}, "sortBy": {"relevance"}}
	if query.Sort != "relevance" {
		params.Set("sortBy", "submittedDate")
		order := "descending"
		if query.Sort == "oldest" {
			order = "ascending"
		}
		params.Set("sortOrder", order)
	}
	body, err := api.get(ctx, "https://export.arxiv.org/api/query", params, nil)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var feed struct {
		XMLName xml.Name `xml:"feed"`
		Entries []struct {
			ID        string   `xml:"id"`
			Title     string   `xml:"title"`
			Summary   string   `xml:"summary"`
			Published string   `xml:"published"`
			DOI       string   `xml:"http://arxiv.org/schemas/atom doi"`
			Authors   []string `xml:"author>name"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&feed); err != nil {
		return nil, err
	}
	var results []Article
	for _, entry := range feed.Entries {
		parsed, err := url.Parse(strings.TrimSpace(entry.ID))
		if err != nil || (parsed.Hostname() != "arxiv.org" && parsed.Hostname() != "export.arxiv.org") || !strings.HasPrefix(parsed.Path, "/abs/") {
			return nil, fmt.Errorf("unexpected arXiv entry")
		}
		identifier := strings.TrimPrefix(parsed.Path, "/abs/")
		published, _ := time.Parse(time.RFC3339, entry.Published)
		var year *int
		if !published.IsZero() {
			year = yearValue(published.Year())
		}
		results = append(results, Article{Title: cleanSpace(entry.Title), Authors: strings.Join(entry.Authors, "، "),
			Abstract: cleanSpace(entry.Summary), DOI: entry.DOI, Year: year, Source: "arXiv", Type: "preprint",
			SourceURL: arxivURL("abs", identifier), PDF: arxivURL("pdf", identifier)})
	}
	return results, nil
}

func (api *adapters) unpaywall(ctx context.Context, doi string) string {
	var response struct {
		IsOA bool `json:"is_oa"`
		Best struct {
			PDF string `json:"url_for_pdf"`
		} `json:"best_oa_location"`
		Locations []struct {
			PDF string `json:"url_for_pdf"`
		} `json:"oa_locations"`
	}
	endpoint := (&url.URL{Scheme: "https", Host: "api.unpaywall.org", Path: "/v2/" + doi}).String()
	if err := api.json(ctx, endpoint, url.Values{"email": {api.config.UnpaywallEmail}}, nil, &response); err != nil || !response.IsOA {
		return ""
	}
	if isHTTPS(response.Best.PDF) {
		return response.Best.PDF
	}
	for _, candidate := range response.Locations {
		if isHTTPS(candidate.PDF) {
			return candidate.PDF
		}
	}
	return ""
}

func arxivURL(kind, identifier string) string {
	return (&url.URL{Scheme: "https", Host: "arxiv.org", Path: "/" + kind + "/" + identifier}).String()
}

func sortOrder(query Query) string {
	if query.Sort == "oldest" {
		return "asc"
	}
	return "desc"
}

func first(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func cleanSpace(text string) string { return strings.Join(strings.Fields(text), " ") }

func plainText(value string) string {
	tokens := html.NewTokenizer(strings.NewReader(value))
	var result strings.Builder
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return cleanSpace(result.String())
		case html.TextToken:
			result.Write(tokens.Text())
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			switch string(name) {
			case "p", "br", "jats:p", "div", "li", "jats:title", "jats:sec":
				result.WriteByte(' ')
			}
		}
	}
}

func reconstruct(index map[string][]int) string {
	words := make([]string, 0)
	for word, positions := range index {
		for _, position := range positions {
			if position < 0 || position >= 10000 {
				continue
			}
			if position >= len(words) {
				words = append(words, make([]string, position-len(words)+1)...)
			}
			words[position] = word
		}
	}
	return cleanSpace(strings.Join(words, " "))
}
