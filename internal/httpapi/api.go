package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"paperfind/internal/papers"
)

type API struct {
	catalog     papers.Catalog
	downloads   *downloads
	searchSlots chan struct{}
	origins     map[string]bool
}

func New(catalog papers.Catalog, origins []string, key []byte) (http.Handler, error) {
	pdf, err := newDownloads(key)
	if err != nil {
		return nil, err
	}
	api := &API{catalog: catalog, downloads: pdf, searchSlots: make(chan struct{}, 8), origins: make(map[string]bool)}
	for _, origin := range origins {
		api.origins[origin] = true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/search", api.search)
	mux.HandleFunc("GET /api/downloads/{token}", pdf.serve)
	mux.HandleFunc("GET /api/health", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})
	return api.cors(mux), nil
}

func (api *API) search(writer http.ResponseWriter, request *http.Request) {
	values, err := urlQuery(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	select {
	case api.searchSlots <- struct{}{}:
		defer func() { <-api.searchSlots }()
	default:
		writer.Header().Set("Retry-After", "2")
		writeError(writer, http.StatusServiceUnavailable, "busy", "Search is busy. Try again shortly.")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 10*time.Second)
	defer cancel()
	result, ok := api.catalog.Search(ctx, values)
	if !ok {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{
			"error":   map[string]string{"code": "sources_unavailable", "message": "No search source responded."},
			"sources": result.Sources,
		})
		return
	}
	for index := range result.Articles {
		article := &result.Articles[index]
		if token := api.downloads.issue(article.PDF); token != "" {
			article.CanDownload = true
			article.DownloadURL = "/api/downloads/" + token
		}
	}
	writeJSON(writer, http.StatusOK, result)
}

func urlQuery(request *http.Request) (papers.Query, error) {
	var query papers.Query
	values, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		return query, queryError("Malformed URL query.")
	}
	query.Text = strings.Join(strings.Fields(values.Get("q")), " ")
	if !utf8.ValidString(query.Text) || utf8.RuneCountInString(query.Text) > 240 ||
		strings.ContainsFunc(query.Text, unicode.IsControl) ||
		!strings.ContainsFunc(query.Text, func(char rune) bool { return unicode.IsLetter(char) || unicode.IsNumber(char) }) {
		return query, queryError("q must contain searchable text and be at most 240 characters.")
	}
	for name, destination := range map[string]*int{"from": &query.From, "to": &query.To} {
		if value := values.Get(name); value != "" {
			year, err := strconv.Atoi(value)
			if err != nil || len(value) != 4 || year < 1900 || year > 2099 {
				return query, queryError("Years must be between 1900 and 2099.")
			}
			*destination = year
		}
	}
	if query.From != 0 && query.To != 0 && query.From > query.To {
		return query, queryError("from must not be later than to.")
	}
	query.Sort = values.Get("sortBy")
	if query.Sort == "" {
		query.Sort = "relevance"
	}
	switch query.Sort {
	case "relevance", "oldest", "newest":
	default:
		return query, queryError("Unknown sortBy value.")
	}
	return query, nil
}

type queryError string

func (err queryError) Error() string { return string(err) }

func (api *API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Add("Vary", "Origin")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Cache-Control", "no-store")
		origin := request.Header.Get("Origin")
		if api.origins[origin] {
			writer.Header().Set("Access-Control-Allow-Origin", origin)
			writer.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		}
		if request.Method == http.MethodOptions && request.Header.Get("Access-Control-Request-Method") != "" {
			if !api.origins[origin] {
				writeError(writer, http.StatusForbidden, "origin_not_allowed", "Origin is not allowed.")
				return
			}
			writer.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			writer.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type")
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
