package chainabuse

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrAddress  = errors.New("invalid or unsupported blockchain address")
	ErrApproval = errors.New("preview the exact address and approve a new request")
	ErrQuota    = errors.New("Chainabuse request budget is exhausted or temporarily blocked")
	ErrBusy     = errors.New("a Chainabuse request is already running")
	ErrProvider = errors.New("Chainabuse did not return a valid public report response")
	ErrKey      = errors.New("Chainabuse rejected the configured API key")
)

type Address struct {
	Chain   string `json:"chain"`
	Address string `json:"address"`
}
type Quota struct {
	Configured   bool      `json:"configured"`
	Budget       int       `json:"monthly_budget"`
	Used         int       `json:"used"`
	Month        string    `json:"month"`
	BlockedUntil time.Time `json:"blocked_until,omitempty"`
}
type Preview struct {
	Address
	Quota            Quota  `json:"quota"`
	ExpectedRequests int    `json:"expected_requests"`
	Approval         string `json:"approval,omitempty"`
}
type Report struct {
	ID          string `json:"id"`
	Category    string `json:"scamCategory"`
	Created     string `json:"createdAt"`
	Description string `json:"description"`
	Checked     bool   `json:"checked"`
	Trusted     bool   `json:"trusted"`
	Private     bool   `json:"isPrivate,omitempty"`
}
type Result struct {
	Address
	Count   int       `json:"count"`
	Reports []Report  `json:"reports"`
	Checked time.Time `json:"screened_at"`
}
type approval struct {
	address Address
	expires time.Time
}
type Client struct {
	key      string
	path     string
	endpoint string
	http     *http.Client
	mu       sync.Mutex
	quota    Quota
	waiting  map[string]approval
	inFlight bool
}

func Open(key, root string, limit int) (*Client, error) {
	if key == "" {
		return nil, nil
	}
	if len(key) > 512 || strings.ContainsAny(key, ":\r\n") || limit < 1 || limit > 1000 {
		return nil, errors.New("invalid Chainabuse configuration")
	}
	c := &Client{key: key, path: filepath.Join(root, "_chainabuse-quota.json"), endpoint: "https://api.chainabuse.com/v0/reports",
		http:    &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		waiting: make(map[string]approval)}
	raw, err := os.ReadFile(c.path)
	if err == nil {
		if err := json.Unmarshal(raw, &c.quota); err != nil {
			return nil, err
		}
		if c.quota.Used < 0 {
			return nil, errors.New("invalid Chainabuse quota ledger")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	c.quota.Configured, c.quota.Budget = true, limit
	return c, nil
}

func (c *Client) Quota() Quota {
	if c == nil {
		return Quota{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roll(time.Now().UTC())
	return c.quota
}
func (c *Client) roll(now time.Time) {
	month := now.Format("2006-01")
	if c.quota.Month != month {
		c.quota.Month, c.quota.Used = month, 0
	}
}

func (c *Client) Preview(input Address) (Preview, error) {
	value, err := Normalize(input)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{Address: value, ExpectedRequests: 1}
	if c == nil {
		return out, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UTC()
	c.roll(now)
	out.Quota = c.quota
	if c.quota.Used >= c.quota.Budget || now.Before(c.quota.BlockedUntil) {
		return out, nil
	}
	for token, entry := range c.waiting {
		if !now.Before(entry.expires) || entry.address == value {
			delete(c.waiting, token)
		}
	}
	if len(c.waiting) >= 128 {
		return out, ErrBusy
	}
	var id [24]byte
	if _, err := rand.Read(id[:]); err != nil {
		return out, err
	}
	out.Approval = hex.EncodeToString(id[:])
	c.waiting[out.Approval] = approval{value, now.Add(5 * time.Minute)}
	return out, nil
}

func (c *Client) Screen(ctx context.Context, input Address, token string) (Result, error) {
	value, err := Normalize(input)
	if err != nil {
		return Result{}, err
	}
	if err := c.consume(value, token); err != nil {
		return Result{}, err
	}
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.inFlight = false
	}()
	args := url.Values{"address": {value.Address}, "chain": {value.Chain}, "page": {"1"}, "perPage": {"50"}, "includePrivate": {"false"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"?"+args.Encode(), nil)
	if err != nil {
		return Result{}, ErrProvider
	}
	req.SetBasicAuth(c.key, c.key)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Result{}, ErrProvider
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusTooManyRequests:
		c.block(res.Header.Get("Retry-After"))
		return Result{}, ErrQuota
	case http.StatusUnauthorized, http.StatusForbidden:
		return Result{}, ErrKey
	case http.StatusOK:
	default:
		return Result{}, ErrProvider
	}
	const maxResponse = 1 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(body) > maxResponse {
		return Result{}, ErrProvider
	}
	var payload struct {
		Reports *[]Report `json:"reports"`
		Count   *int      `json:"count"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Reports == nil || payload.Count == nil || *payload.Count < 0 || len(*payload.Reports) > 50 {
		return Result{}, ErrProvider
	}
	out := Result{Address: value, Count: *payload.Count, Reports: make([]Report, 0, len(*payload.Reports)), Checked: time.Now().UTC()}
	for _, report := range *payload.Reports {
		if !report.Private && report.ID != "" {
			out.Reports = append(out.Reports, report)
		}
	}
	return out, nil
}

func (c *Client) consume(value Address, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UTC()
	c.roll(now)
	entry, ok := c.waiting[token]
	if !ok || entry.address != value || !now.Before(entry.expires) {
		return ErrApproval
	}
	if c.quota.Used >= c.quota.Budget || now.Before(c.quota.BlockedUntil) {
		return ErrQuota
	}
	if c.inFlight {
		return ErrBusy
	}
	c.quota.Used++
	if err := c.save(); err != nil {
		c.quota.Used--
		return err
	}
	delete(c.waiting, token)
	c.inFlight = true
	return nil
}

func (c *Client) block(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UTC()
	until := now.Add(time.Minute)
	if secs, err := strconv.ParseInt(raw, 10, 32); err == nil && secs > 0 {
		until = now.Add(time.Duration(secs) * time.Second)
	} else if date, err := http.ParseTime(raw); err == nil {
		until = date
	}
	c.quota.BlockedUntil = maxTime(now.Add(time.Second), until)
	_ = c.save()
}
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (c *Client) save() error {
	f, err := os.CreateTemp(filepath.Dir(c.path), ".quota-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c.quota)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), c.path)
}

func Normalize(input Address) (Address, error) {
	chain := strings.ToUpper(strings.TrimSpace(input.Chain))
	value := strings.TrimSpace(input.Address)
	switch chain {
	case "ETH", "ETHEREUM", "BASE", "ARBITRUM", "POLYGON", "AVALANCHE", "BINANCE":
		if len(value) != 42 || !strings.EqualFold(value[:2], "0x") {
			break
		}
		if _, err := hex.DecodeString(value[2:]); err != nil {
			break
		}
		if chain == "ETHEREUM" {
			chain = "ETH"
		}
		return Address{chain, strings.ToLower(value)}, nil
	case "BTC", "BITCOIN":
		if legacyBitcoin(value) {
			return Address{"BTC", value}, nil
		}
	}
	return Address{}, ErrAddress
}

func legacyBitcoin(value string) bool {
	if len(value) < 26 || len(value) > 35 || value[0] != '1' && value[0] != '3' {
		return false
	}
	n := new(big.Int)
	base := big.NewInt(58)
	digit := new(big.Int)
	for _, char := range value {
		i := strings.IndexRune("123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz", char)
		if i < 0 {
			return false
		}
		n.Mul(n, base).Add(n, digit.SetInt64(int64(i)))
	}
	leading := len(value) - len(strings.TrimLeft(value, "1"))
	raw := append(make([]byte, leading), n.Bytes()...)
	if len(raw) != 25 || raw[0] != 0 && raw[0] != 5 {
		return false
	}
	digest := sha256.Sum256(raw[:21])
	checksum := sha256.Sum256(digest[:])
	return bytes.Equal(checksum[:4], raw[21:])
}
