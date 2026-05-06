package caddy_hitkeep_plugin

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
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
	TrackerSource  = "caddy-hitkeep-plugin"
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

	logger *zap.Logger
	client *http.Client
}

type EventPayload struct {
	Path           string `json:"path"`
	SessionID      string `json:"session_id"`
	PageID         string `json:"page_id"`
	Referrer       string `json:"referrer,omitempty"`
	UserAgent      string `json:"ua,omitempty"`
	Language       string `json:"lang,omitempty"`
	UTMSource      string `json:"u_src,omitempty"`
	UTMMedium      string `json:"u_med,omitempty"`
	UTMCampaign    string `json:"u_cmp,omitempty"`
	UTMTerm        string `json:"u_trm,omitempty"`
	UTMContent     string `json:"u_cnt,omitempty"`
	TrackerSource  string `json:"tsrc,omitempty"`
	TrackerVersion string `json:"tv,omitempty"`
	IsUnique       bool   `json:"unique"`
}

func (m HitKeepPlugin) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.hitkeep",
		New: func() caddy.Module { return new(HitKeepPlugin) },
	}
}

func (m *HitKeepPlugin) Provision(ctx caddy.Context) error {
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
	query := r.URL.Query()

	domain := m.DomainName
	if domain == "" {
		domain = extractHost(r)
	}

	event := EventPayload{
		Path:           r.URL.Path,
		SessionID:      deriveSessionID(domain, clientIp, userAgent),
		PageID:         uuid.NewString(),
		Referrer:       r.Referer(),
		UserAgent:      userAgent,
		Language:       parsePrimaryLanguage(r.Header.Get("Accept-Language")),
		UTMSource:      query.Get("utm_source"),
		UTMMedium:      query.Get("utm_medium"),
		UTMCampaign:    query.Get("utm_campaign"),
		UTMTerm:        query.Get("utm_term"),
		UTMContent:     query.Get("utm_content"),
		TrackerSource:  TrackerSource,
		TrackerVersion: TrackerVersion,
		IsUnique:       false,
	}
	eventPayload, err := json.Marshal(event)
	if err != nil {
		m.logger.Error("failed to marshal event json", zap.Error(err))
		return
	}

	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/ingest", m.BaseURL), bytes.NewBuffer(eventPayload))
	if err != nil {
		m.logger.Error("failed to construct request", zap.Error(err))
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Origin", fmt.Sprintf("%s://%s", extractScheme(r), domain))
	req.Header.Set("X-Forwarded-For", clientIp)

	m.logger.Debug("sending hitkeep event", zap.String("domain", domain), zap.String("path", event.Path))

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
