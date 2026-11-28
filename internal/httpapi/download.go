package httpapi

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"
)

const maxPDF = 25 << 20

type downloads struct {
	seal   cipher.AEAD
	client *http.Client
	slots  chan struct{}
}

func newDownloads(key []byte) (*downloads, error) {
	if len(key) != 32 {
		return nil, errors.New("download key must contain 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	seal, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		DialContext:            dialPublic,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           16,
		IdleConnTimeout:        30 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		MaxResponseHeaderBytes: 128 << 10,
	}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 || !pdfURL(request.URL) {
				return errors.New("PDF redirect is not allowed")
			}
			request.Header.Del("Referer")
			return nil
		}}
	return &downloads{seal: seal, client: client, slots: make(chan struct{}, 4)}, nil
}

func (service *downloads) issue(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || !pdfURL(parsed) || len(raw) > 2048 {
		return ""
	}
	if literal, err := netip.ParseAddr(parsed.Hostname()); err == nil && !publicIP(literal) {
		return ""
	}
	data := binary.BigEndian.AppendUint64(nil, uint64(time.Now().Add(30*time.Minute).Unix()))
	data = append(data, raw...)
	return base64.RawURLEncoding.EncodeToString(service.seal.Seal(nil, nil, data, nil))
}

func (service *downloads) open(token string) string {
	if len(token) > 3000 {
		return ""
	}
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return ""
	}
	data, err := service.seal.Open(nil, nil, sealed, nil)
	if err != nil || len(data) < 9 || int64(binary.BigEndian.Uint64(data[:8])) <= time.Now().Unix() {
		return ""
	}
	return string(data[8:])
}

func (service *downloads) serve(writer http.ResponseWriter, request *http.Request) {
	raw := service.open(request.PathValue("token"))
	if raw == "" {
		writeError(writer, http.StatusNotFound, "download_not_found", "Download link is invalid or expired. Search again.")
		return
	}
	select {
	case service.slots <- struct{}{}:
		defer func() { <-service.slots }()
	default:
		writer.Header().Set("Retry-After", "2")
		writeError(writer, http.StatusServiceUnavailable, "busy", "Downloads are busy. Try again shortly.")
		return
	}
	body, err := service.fetch(request.Context(), raw)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "pdf_unavailable", "The source did not provide a downloadable PDF. Open the source page for access.")
		return
	}
	writer.Header().Set("Content-Type", "application/pdf")
	writer.Header().Set("Content-Disposition", `attachment; filename="paper.pdf"`)
	writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = writer.Write(body)
}

func (service *downloads) fetch(ctx context.Context, raw string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if !pdfURL(request.URL) {
		return nil, errors.New("invalid PDF URL")
	}
	request.Header.Set("Accept", "application/pdf, application/octet-stream")
	request.Header.Set("User-Agent", "PaperFind/1.0")
	response, err := service.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > maxPDF {
		return nil, errors.New("PDF source returned an unusable response")
	}
	header := make([]byte, 5)
	if _, err := io.ReadFull(response.Body, header); err != nil || !bytes.Equal(header, []byte("%PDF-")) {
		return nil, errors.New("response does not start with a PDF signature")
	}
	body, err := io.ReadAll(io.LimitReader(io.MultiReader(bytes.NewReader(header), response.Body), maxPDF+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPDF {
		return nil, errors.New("PDF exceeds download limit")
	}
	return body, nil
}

func pdfURL(parsed *url.URL) bool {
	return parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil &&
		(parsed.Port() == "" || parsed.Port() == "443")
}

var specialIPRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicIP(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.Zone() != "" ||
		(address.Is6() && !globalIPv6.Contains(address)) {
		return false
	}
	for _, prefix := range specialIPRanges {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("invalid upstream port")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range addresses {
		if !publicIP(ip) {
			return nil, errors.New("nonpublic upstream address")
		}
	}
	dialer := new(net.Dialer)
	for _, ip := range addresses {
		connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return connection, nil
		}
	}
	return nil, fmt.Errorf("could not connect to PDF host")
}
