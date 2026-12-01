# PaperFind

<<<<<<< HEAD
A Persian-language academic article discovery interface built for a focused search experience.

## Current Status

The frontend prototype is complete. Search and filtering currently run against a small in-memory sample dataset. Results are illustrative and must not be used as academic references.

## Stack

- HTML5
- CSS3
- Vanilla JavaScript (ES modules)

## Features

- Persian and English text normalization
- Search across article titles, abstracts, authors, and metadata
- Relevance-based result ranking
- Sorting by relevance and publication year
- Publication-year range filtering with validation
- Responsive layout
- Keyboard-accessible interactions

## Run Locally

Serve the project root with a local development server and open its URL in a browser.

JavaScript ES modules require an HTTP server. Opening `index.html` directly through a `file://` URL is not supported.

## Project Structure

```text
paperfind/
├── index.html
├── README.md
└── src/
    ├── css/
    │   ├── base.css
    │   ├── components.css
    │   └── main.css
    └── js/
        ├── app.js
        ├── articles.js
        ├── data.js
        ├── filters.js
        ├── search.js
        └── utils.js
=======
PaperFind pairs a Persian academic search interface with a Go service. It aggregates live scholarly metadata and offers PDF downloads when a source reports an open copy.

## Run locally

Install Go 1.26 or later. From this directory, run:

```sh
go run ./cmd/paperfind
```

Open `http://127.0.0.1:8080/`. The same process serves the frontend and API, so no JavaScript build or CORS setup is needed.

| Environment variable | Purpose |
| --- | --- |
| `PAPERFIND_ADDR` | Listen address; defaults to `127.0.0.1:8080`. |
| `PAPERFIND_CONTACT` | Contact email sent in the service's user agent and to Crossref. |
| `SEMANTIC_SCHOLAR_API_KEY` | Optional Semantic Scholar key. Anonymous requests can be rate limited. |
| `OPENALEX_API_KEY` | Enables the OpenAlex adapter. |
| `BRAVE_SEARCH_API_KEY` | Enables public article discovery for SID, Civilica, and Magiran. |
| `UNPAYWALL_EMAIL` | Enables DOI lookups for up to six results per search that lack a known PDF. |
| `CORS_ORIGINS` | Comma-separated exact frontend origins, e.g. `http://localhost:5500`. |
| `DOWNLOAD_KEY` | Optional secret of 64 hex characters. Use the same secret across replicas if download links need to work on any replica. Otherwise links expire on restart. |

With no credentials, the service attempts Crossref, arXiv, and Semantic Scholar. SID, Civilica, and Magiran use site-scoped Brave Search results. The service keeps only article URLs on those repositories and reads citation metadata from the public landing pages when available. Indexed results may omit authors, abstract, DOI, or year; search snippets are labeled separately. Coverage depends on the search index and site access. The service does not log in to repositories or attempt to bypass access restrictions.

For a separately hosted frontend, set the `paperfind-api-base` meta tag in `index.html` to the API origin, and add the frontend origin to `CORS_ORIGINS`. Store provider credentials on the server only.

## Frontend audit

The original frontend used no network requests. `src/js/search.js` scored records from `src/js/data.js`; `src/js/app.js` passed `query`, `from`, `to`, and `sortBy`, then rendered the synchronous array. The original cards used `title`, `authors` (a string), `abstract`, `year`, `type`, and `source`, and offered only a title-copy action. The UI keeps its text normalization and year validation; the API now owns search, ranking, filtering, and result/PDF availability.

## API contract

**`GET /api/search?q=machine+learning&from=2020&to=2025&sortBy=newest`**

- `q`: required; at most 240 Unicode characters. Persian and English text are accepted.
- `from` and `to`: optional inclusive Gregorian publication years, 1900–2099. Results with an unknown year are excluded if either bound is set.
- `sortBy`: `relevance` (default), `newest`, or `oldest`. Relevance interleaves the ranked provider responses. Year sorting applies to the candidate set, with unknown years last. This is a bounded search, not an exhaustive catalog listing.

```json
{
  "articles": [
    {
      "id": "b51a02d85d85990a9048e26e",
      "title": "Example article",
      "authors": "A. Author، B. Author",
      "abstract": "",
      "year": 2024,
      "type": "journal-article",
      "source": "Example journal",
      "providers": ["Crossref"],
      "doi": "10.1234/example",
      "sourceUrl": "https://doi.org/10.1234/example",
      "canDownload": false
    }
  ],
  "count": 1,
  "sources": [
    {"source": "Crossref", "status": "ok"},
    {"source": "arXiv", "status": "unavailable"},
    {"source": "OpenAlex", "status": "disabled"}
  ]
}
```

The service searches providers concurrently, merges duplicate DOIs (or identical source URLs when no DOI is known), and returns at most 40 articles. `count` counts returned articles. `year` may be `null`; empty strings indicate unavailable authors or abstract. `doi`, `snippet`, and `downloadUrl` are optional. Follow `sourceUrl` for the source or DOI landing page even when there is no PDF. `sources` includes every configured adapter; `ok` includes successful searches with zero matches.

Malformed inputs return `400`. If no enabled provider succeeds, the response is `503` and includes provider statuses. Any successful provider allows a `200` even if other providers fail. API errors use `{"error":{"code":"…","message":"…"}}`.

**`GET /api/downloads/{token}`**

When `canDownload` is true, `downloadUrl` gives a relative path valid for 30 minutes. The service uses open PDF URLs from arXiv, Semantic Scholar, OpenAlex, and optionally Unpaywall. It fetches the PDF over HTTPS, checks the PDF signature, and returns a PDF attachment up to 25 MiB. Expired links return `404`; a source that declines the request or fails to deliver a PDF returns `502`. The frontend keeps the article and its source link available.

**`GET /api/health`** returns `{"status":"ok"}` for process liveness.
>>>>>>> master
