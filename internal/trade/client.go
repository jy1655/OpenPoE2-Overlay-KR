package trade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/useragent"
)

// Client is a rate-limited PoE2 trade API client.
type Client struct {
	Observe func(host, lang string, project func() []Observation)
	// KakaoBaseClass translates a Korean listing base into its English filter class for the scanner.
	KakaoBaseClass func(string) string
	// KakaoSearchName maps canonical item types and unique names to the Korean trade catalog.
	KakaoSearchName func(string) string
	http            *http.Client
	leagueMu        sync.RWMutex
	league          string
	Search          *Limiter
	Fetch           *Limiter
	// History paces the sales history, whose quota is per account.
	History *Limiter

	// CurrentName gives a name a patch took away its new one. Saved searches
	// keep the name they were saved with (an older version of the app may
	// read them again), so it is searched under the current one.
	CurrentName func(string) string

	// Only interactive clients load sessions. Each cookie belongs to one edition.
	sessionMu        sync.RWMutex
	sessions         map[string]string
	editions         edition.Provider
	retryPublicReads bool
}

// League is the league searches go to when a request names none.
func (c *Client) League() string {
	c.leagueMu.RLock()
	defer c.leagueMu.RUnlock()
	return c.league
}

// SetLeague changes that league, e.g. when the automatic league moves on.
func (c *Client) SetLeague(league string) {
	c.leagueMu.Lock()
	c.league = league
	c.leagueMu.Unlock()
}

// SetSession sets, or with "" clears, the pathofexile.com session.
func (c *Client) SetSession(value string) bool {
	return c.setSession(edition.International(), value)
}
func (c *Client) SetKakaoSession(value string) bool { return c.setSession(edition.Kakao(), value) }
func (c *Client) setSession(ed edition.Edition, value string) bool {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()
	if c.sessions[ed.SessionKey()] == value {
		return false
	}
	if c.sessions == nil {
		c.sessions = make(map[string]string)
	}
	c.sessions[ed.SessionKey()] = value
	return true
}
func (c *Client) Edition() edition.Edition {
	if c.editions == nil {
		return edition.International()
	}
	return c.editions.Current()
}
func (c *Client) Host() string    { return c.Edition().Host() }
func (c *Client) apiBase() string { return c.Edition().APIBase() }
func (c *Client) cookieFor(host string) string {
	ed := c.Edition()
	if ed.CookieDomain() != host {
		return ""
	}
	c.sessionMu.RLock()
	defer c.sessionMu.RUnlock()
	return c.sessions[ed.SessionKey()]
}
func (c *Client) sessionValue() string { return c.cookieFor(c.Host()) }

// SignedIn reports whether searches go out with a session.
func (c *Client) SignedIn() bool {
	return c.sessionValue() != ""
}

// NewClient creates a client that uses at most budget (0..1) of the IP quota.
func NewClient(ed edition.Provider, league string, budget float64) *Client {
	return &Client{
		http:     &http.Client{Timeout: 30 * time.Second, CheckRedirect: ed.Current().CheckRedirect},
		editions: ed,
		league:   league,
		Search:   NewLimiter(budget, SearchSeedRules),
		Fetch:    NewLimiter(budget, FetchSeedRules),
		History:  NewLimiter(budget, HistorySeedRules),
	}
}

// NewInteractiveClient keeps the same rate-limit budgets as NewClient but
// allows the small bursts intended for user-initiated searches. It does not
// weaken the per-window or server-reported quota checks.
func NewInteractiveClient(ed edition.Provider, league string, budget float64) *Client {
	client := NewClient(ed, league, budget)
	client.Search.SetEvenPacing(false)
	client.Fetch.SetEvenPacing(false)
	client.History.SetEvenPacing(false)
	return client
}

// Query is the JSON body of a trade search.
type Query struct {
	Query struct {
		Status struct {
			Option string `json:"option"`
		} `json:"status"`
		Type    string                 `json:"type,omitempty"`
		Stats   []statGroup            `json:"stats"`
		Filters map[string]filterGroup `json:"filters,omitempty"`
	} `json:"query"`
	Sort map[string]string `json:"sort"`
}

type statGroup struct {
	Type    string `json:"type"`
	Filters []any  `json:"filters"`
}

type filterGroup struct {
	Filters map[string]any `json:"filters"`
}

// Range is a min/max trade filter value.
type Range struct {
	Min *int `json:"min,omitempty"`
	Max *int `json:"max,omitempty"`
}

// Option is a select-style trade filter value.
type Option struct {
	Option string `json:"option"`
}

// NewBaseQuery builds an instant-buyout search for one base type, cheapest first.
func NewBaseQuery(base, rarity string) *Query {
	q := &Query{Sort: map[string]string{"price": "asc"}}
	q.Query.Status.Option = "securable" // Instant Buyout only
	q.Query.Type = base
	q.Query.Stats = []statGroup{{Type: "and", Filters: []any{}}}
	q.Query.Filters = map[string]filterGroup{
		"type_filters": {Filters: map[string]any{"rarity": Option{Option: rarity}}},
	}
	return q
}

// SetRange sets a numeric range inside a filter group; 0 leaves a bound open.
func (q *Query) SetRange(group, filter string, min, max int) {
	g, ok := q.Query.Filters[group]
	if !ok {
		g = filterGroup{Filters: map[string]any{}}
	}
	var r Range
	if min > 0 {
		r.Min = &min
	}
	if max > 0 {
		r.Max = &max
	}
	g.Filters[filter] = r
	q.Query.Filters[group] = g
}

// SetMin sets a numeric minimum inside a filter group.
func (q *Query) SetMin(group, filter string, min int) {
	g, ok := q.Query.Filters[group]
	if !ok {
		g = filterGroup{Filters: map[string]any{}}
	}
	g.Filters[filter] = Range{Min: &min}
	q.Query.Filters[group] = g
}

// SetOption sets a select-style filter inside a filter group.
func (q *Query) SetOption(group, filter, option string) {
	g, ok := q.Query.Filters[group]
	if !ok {
		g = filterGroup{Filters: map[string]any{}}
	}
	g.Filters[filter] = Option{Option: option}
	q.Query.Filters[group] = g
}

// SearchResult is the response of a trade search.
type SearchResult struct {
	ID     string   `json:"id"`
	Result []string `json:"result"`
	Total  int      `json:"total"`
}

// Listing is the subset of a fetched listing we need.
type Listing struct {
	BaseType string
	TypeLine string
	Class    string
	Rarity   string
	ItemLvl  int
	Sockets  int
	Quality  int
	Amount   float64
	Currency string
}

// APIError is a non-2xx trade API response.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("trade API HTTP %d: %s", e.Status, e.Body) }

// Blocked reports a web page instead of an API answer: an HTML body on a
// refusal, as pathofexile.com sends while down for maintenance or when its
// Cloudflare front turns requests away. Both pass by themselves; the raw
// page means nothing to a player.
func (e *APIError) Blocked() bool {
	switch e.Status {
	case 403, 405, 503:
		return strings.Contains(strings.ToLower(e.Body), "<html")
	}
	return false
}

func (c *Client) do(ctx context.Context, lim *Limiter, req *http.Request, out any) error {
	err := c.doOnce(ctx, lim, req, out)
	// The limiter has already observed Retry-After. Only anonymous stash
	// reads opt in to a retry, including their read-only search POSTs.
	if c.retryPublicReads && ctx.Err() == nil {
		if api, ok := err.(*APIError); ok && api.Status == http.StatusTooManyRequests {
			retry := req.Clone(ctx)
			if req.Body != nil {
				if req.GetBody == nil {
					return err
				}
				body, bodyErr := req.GetBody()
				if bodyErr != nil {
					return bodyErr
				}
				retry.Body = body
			}
			return c.doOnce(ctx, lim, retry, out)
		}
	}
	return err
}

func (c *Client) doOnce(ctx context.Context, lim *Limiter, req *http.Request, out any) error {
	if err := lim.Wait(ctx); err != nil {
		return err
	}
	req.Header.Set("User-Agent", useragent.Value())
	req.Header.Set("Accept", "application/json")
	if session := c.cookieFor(req.URL.Host); session != "" && req.URL.Scheme == "https" {
		req.Header.Set("Cookie", "POESESSID="+session)
	}

	resp, err := c.http.Do(req.WithContext(ctx))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	lim.Observe(resp)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := string(body)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &APIError{Status: resp.StatusCode, Body: msg}
	}
	return json.Unmarshal(body, out)
}

// RunSearch executes a search and returns listing ids (cheapest first).
func (c *Client) RunSearch(ctx context.Context, q *Query) (*SearchResult, error) {
	ed := c.Edition()
	wire := *q
	wire.Query.Type = c.searchName(ed, q.Query.Type)
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/search/poe2/%s", ed.APIBase(), url.PathEscape(c.League()))
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var res SearchResult
	if err := c.do(ctx, c.Search, req, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *Client) searchName(ed edition.Edition, name string) string {
	if name != "" && c.CurrentName != nil {
		name = c.CurrentName(name)
	}
	if name != "" && ed.TradeLanguage("") == "ko" && c.KakaoSearchName != nil {
		return c.KakaoSearchName(name)
	}
	return name
}

type fetchResponse struct {
	Result []*struct {
		Listing struct {
			Price *struct {
				Amount   float64 `json:"amount"`
				Currency string  `json:"currency"`
			} `json:"price"`
		} `json:"listing"`
		Item struct {
			BaseType   string `json:"baseType"`
			TypeLine   string `json:"typeLine"`
			Rarity     string `json:"rarity"`
			Ilvl       int    `json:"ilvl"`
			Sockets    []any  `json:"sockets"`
			Properties []struct {
				Name   string  `json:"name"`
				Values [][]any `json:"values"`
			} `json:"properties"`
		} `json:"item"`
	} `json:"result"`
}

var digits = regexp.MustCompile(`\d+`)

// FetchListings fetches up to 10 listings from a search.
func (c *Client) FetchListings(ctx context.Context, searchID string, ids []string) ([]Listing, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 10 {
		ids = ids[:10]
	}
	ed := c.Edition()
	u := fmt.Sprintf("%s/fetch/%s?query=%s&realm=poe2", ed.APIBase(), strings.Join(ids, ","), url.QueryEscape(searchID))
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	var res fetchResponse
	if err := c.do(ctx, c.Fetch, req, &res); err != nil {
		return nil, err
	}

	var out []Listing
	for _, r := range res.Result {
		if r == nil || r.Listing.Price == nil {
			continue
		}
		l := Listing{
			BaseType: r.Item.BaseType,
			TypeLine: r.Item.TypeLine,
			Rarity:   r.Item.Rarity,
			ItemLvl:  r.Item.Ilvl,
			Sockets:  len(r.Item.Sockets),
			Amount:   r.Listing.Price.Amount,
			Currency: r.Listing.Price.Currency,
		}
		for i, p := range r.Item.Properties {
			// The first property is the item class, e.g. "Boots".
			if i == 0 && len(p.Values) == 0 {
				l.Class = NormalizeClass(p.Name)
			}
			quality := strings.Contains(p.Name, "Quality") || (ed.TradeLanguage("") == "ko" && strings.Contains(p.Name, "퀄리티"))
			if quality && len(p.Values) > 0 && len(p.Values[0]) > 0 {
				if s, ok := p.Values[0][0].(string); ok {
					l.Quality, _ = strconv.Atoi(digits.FindString(s))
				}
			}
		}
		if ed.TradeLanguage("") == "ko" && c.KakaoBaseClass != nil {
			if class := c.KakaoBaseClass(l.BaseType); class != "" {
				l.Class = class
			}
		}
		out = append(out, l)
	}
	return out, nil
}
