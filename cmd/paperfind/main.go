package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"paperfind/internal/httpapi"
	"paperfind/internal/papers"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	key := make([]byte, 32)
	if value := os.Getenv("DOWNLOAD_KEY"); value != "" {
		decoded, err := hex.DecodeString(value)
		if err != nil || len(decoded) != len(key) {
			return errors.New("DOWNLOAD_KEY must be 64 hexadecimal characters")
		}
		key = decoded
	} else if _, err := rand.Read(key); err != nil {
		return err
	}

	catalog := papers.NewCatalog(papers.ProviderConfig{
		Contact:            os.Getenv("PAPERFIND_CONTACT"),
		SemanticScholarKey: os.Getenv("SEMANTIC_SCHOLAR_API_KEY"),
		OpenAlexKey:        os.Getenv("OPENALEX_API_KEY"),
		BraveKey:           os.Getenv("BRAVE_SEARCH_API_KEY"),
		UnpaywallEmail:     os.Getenv("UNPAYWALL_EMAIL"),
	})
	origins := strings.FieldsFunc(os.Getenv("CORS_ORIGINS"), func(char rune) bool {
		return char == ',' || char == ' ' || char == '\t'
	})
	api, err := httpapi.New(catalog, origins, key)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.HandleFunc("GET /{$}", func(writer http.ResponseWriter, request *http.Request) {
		http.ServeFile(writer, request, "index.html")
	})
	assets := http.StripPrefix("/src/", http.FileServer(http.Dir("src")))
	mux.HandleFunc("GET /src/{dir}/{file}", func(writer http.ResponseWriter, request *http.Request) {
		dir, file := request.PathValue("dir"), request.PathValue("file")
		if (dir == "js" && strings.HasSuffix(file, ".js")) || (dir == "css" && strings.HasSuffix(file, ".css")) {
			assets.ServeHTTP(writer, request)
			return
		}
		http.NotFound(writer, request)
	})
	address := os.Getenv("PAPERFIND_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	server := &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 32 << 10}
	stopped, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	finished := make(chan error, 1)
	go func() { finished <- server.ListenAndServe() }()
	log.Printf("PaperFind listening on %s", address)
	select {
	case err := <-finished:
		return err
	case <-stopped.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}
