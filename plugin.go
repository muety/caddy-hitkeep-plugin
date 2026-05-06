package caddy_hitkeep_plugin

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	DefaultBaseUrl = "https://cloud.hitkeep.eu"
	IngestPath     = "/api/ingest/server/pageview"
	ModulePath     = "github.com/muety/caddy-hitkeep-plugin"
)

var (
	regexStaticAssets *regexp.Regexp
	sessionNamespace  = uuid.MustParse("0fcd9ae4-4f9d-4b07-9a30-9f3c9a3b3f01")
	TrackerVersion    = resolveTrackerVersion()
)

func init() {
	regexStaticAssets = regexp.MustCompile(`\.(css|js|png|jpg|jpeg|gif|svg|webp|ico|bmp|tiff|mp3|mp4|avi|mov|webm|ogg|wav|flac|woff|woff2|ttf|map)$`)
	caddy.RegisterModule(HitKeepPlugin{})
}

type HitKeepPlugin struct {
	BaseURL    string `json:"base_url,omitempty"`
	DomainName string `json:"domain_name,omitempty"`
	APIKey     string `json:"api_key,omitempty"`

	logger *zap.Logger
	client *http.Client
}

type EventPayload struct {
	URL       string `json:"url"`
	Timestamp string `json:"timestamp"`
	UserAgent string `json:"user_agent"`
	VisitorIP string `json:"visitor_ip"`
	SessionID string `json:"session_id,omitempty"`
	PageID    string `json:"page_id,omitempty"`
	Referrer  string `json:"referrer,omitempty"`
	Language  string `json:"language,omitempty"`
}

func (m HitKeepPlugin) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.hitkeep",
		New: func() caddy.Module { return new(HitKeepPlugin) },
	}
}

func (m *HitKeepPlugin) Provision(ctx caddy.Context) error {
	if m.APIKey == "" {
		return errors.New("api_key is required")
	}
	if m.BaseURL == "" {
		m.BaseURL = DefaultBaseUrl
	}
	m.BaseURL = strings.TrimSuffix(m.BaseURL, "/")

	m.client = &http.Client{Timeout: 5 * time.Second}
	m.logger = ctx.Logger(m)

	return nil
}

func (m *HitKeepPlugin) ServeHTTP(w http.ResponseWriter, r *http.Request, h caddyhttp.Handler) error {
	rw := &responseWriter{ResponseWriter: w}
	req := r.Clone(context.TODO()) // request might be modified by subsequent middleware (e.g. php_fastcgi)
	if err := h.ServeHTTP(rw, r); err != nil {
		return err
	}
	go m.recordEvent(req, rw.statusCode)
	return nil
}

func (m *HitKeepPlugin) recordEvent(r *http.Request, status int) {
	if status >= 400 {
		return // don't record events for error statuses
	}

	if regexStaticAssets.MatchString(r.URL.Path) {
		return // don't record typical static web assets like css, js, fonts, images and other media
	}

	clientIp := extractIp(r)
	userAgent := r.Header.Get("User-Agent")

	domain := m.DomainName
	if domain == "" {
		domain = extractHost(r)
	}
	scheme := extractScheme(r)
	absoluteUrl := fmt.Sprintf("%s://%s%s", scheme, domain, r.URL.RequestURI())

	event := EventPayload{
		URL:       absoluteUrl,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		UserAgent: userAgent,
		VisitorIP: clientIp,
		SessionID: deriveSessionID(domain, clientIp, userAgent),
		PageID:    uuid.NewString(),
		Referrer:  r.Referer(),
		Language:  parsePrimaryLanguage(r.Header.Get("Accept-Language")),
	}
	eventPayload, err := json.Marshal(event)
	if err != nil {
		m.logger.Error("failed to marshal event json", zap.Error(err))
		return
	}

	req, err := http.NewRequest(http.MethodPost, m.BaseURL+IngestPath, bytes.NewBuffer(eventPayload))
	if err != nil {
		m.logger.Error("failed to construct request", zap.Error(err))
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.APIKey)
	req.Header.Set("User-Agent", fmt.Sprintf("caddy-hitkeep-plugin/%s", TrackerVersion))

	m.logger.Debug("sending hitkeep server-side pageview", zap.String("url", absoluteUrl))

	res, err := m.client.Do(req)
	if err != nil {
		m.logger.Error("failed to post hitkeep event", zap.Error(err))
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		m.logger.Error("failed to post hitkeep event, got unsuccessful response", zap.Int("status_code", res.StatusCode))
		return
	}
}

// deriveSessionID produces a stable per-day session UUID for a given visitor (IP + UA) on a given site, so the same visitor maps to the same session
// within a day without us having to keep any server-side session state.
func deriveSessionID(domain, ip, ua string) string {
	day := time.Now().UTC().Format("2006-01-02")
	seed := strings.Join([]string{domain, ip, ua, day}, "|")
	h := sha1.Sum([]byte(seed))
	return uuid.NewSHA1(sessionNamespace, h[:]).String()
}
