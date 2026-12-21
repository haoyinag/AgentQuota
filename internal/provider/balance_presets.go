package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
)

func sanitizeSourceHint(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "" {
		return u.Scheme + "://" + u.Host
	}
	return u.Host
}

func fallbackAccountLabel(apiKey, rawURL string, preferHost bool) string {
	if preferHost {
		if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && u.Host != "" {
			return u.Host
		}
	}
	k := strings.TrimSpace(apiKey)
	if len(k) >= 4 {
		return "..." + k[len(k)-4:]
	}
	if k != "" {
		return "..." + k
	}
	return "extra"
}

func slugifyAccountID(baseType, label string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if r == '-' || r == '_' || r == '.' || r == ' ' {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "acct"
	}
	return baseType + ":" + slug
}

// BalanceParser converts raw HTTP response body into one or more currency buckets.
type BalanceParser func(body []byte) ([]model.Bucket, error)

// HTTPBalanceProvider is a reusable preset engine for official balance APIs.
type HTTPBalanceProvider struct {
	id           string
	providerType string
	name         string
	shortName    string
	sourceTag    string
	accountLabel string
	apiKey       string
	endpoint     string
	parse        BalanceParser
	Client       *http.Client
	NowFunc      func() time.Time
}

// WithAccount assigns an instance-specific disambiguation label and derived provider ID.
func (p *HTTPBalanceProvider) WithAccount(label string) *HTTPBalanceProvider {
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		lbl = fallbackAccountLabel(p.apiKey, p.endpoint, false)
	}
	baseType := p.providerType
	if baseType == "" {
		baseType = p.id
	}
	p.providerType = baseType
	p.accountLabel = lbl
	p.id = slugifyAccountID(baseType, lbl)
	return p
}

func (p *HTTPBalanceProvider) ID() string       { return p.id }
func (p *HTTPBalanceProvider) Name() string     { return p.name }
func (p *HTTPBalanceProvider) Kind() SourceKind { return SourceRemote }
func (p *HTTPBalanceProvider) Available() bool  { return p.apiKey != "" && p.endpoint != "" }

func (p *HTTPBalanceProvider) baseType() string {
	if p.providerType != "" {
		return p.providerType
	}
	return p.id
}

func (p *HTTPBalanceProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()
	hint := sanitizeSourceHint(p.endpoint)

	body, err := p.doGet(ctx, p.endpoint)
	if err != nil {
		return model.Snapshot{
			ProviderID:   p.id,
			ProviderName: p.name,
			ProviderType: p.baseType(),
			SourceTag:    p.sourceTag,
			AccountLabel: p.accountLabel,
			SourceHint:   hint,
			FetchedAt:    now,
			Err:          err.Error(),
		}, err
	}
	buckets, err := p.parse(body)
	if err != nil {
		return model.Snapshot{
			ProviderID:   p.id,
			ProviderName: p.name,
			ProviderType: p.baseType(),
			SourceTag:    p.sourceTag,
			AccountLabel: p.accountLabel,
			SourceHint:   hint,
			FetchedAt:    now,
			Err:          err.Error(),
		}, err
	}
	return model.Snapshot{
		ProviderID:   p.id,
		ProviderName: p.name,
		ProviderType: p.baseType(),
		SourceTag:    p.sourceTag,
		AccountLabel: p.accountLabel,
		SourceHint:   hint,
		Groups: []model.Group{
			{
				ID:        p.id,
				Name:      p.name,
				ShortName: p.shortName,
				Buckets:   buckets,
			},
		},
		FetchedAt: now,
	}, nil
}

func (p *HTTPBalanceProvider) doGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Accept", "application/json")

	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s HTTP %d", p.id, resp.StatusCode)
	}
	return body, nil
}

func resolveKey(cfgKey, envName string) string {
	if k := strings.TrimSpace(cfgKey); k != "" {
		return k
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// NewOpenRouter creates an OpenRouter credits provider (`GET /api/v1/credits`).
func NewOpenRouter(apiKey, endpoint string) *HTTPBalanceProvider {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://openrouter.ai/api/v1/credits"
	}
	return &HTTPBalanceProvider{
		id:           "openrouter",
		providerType: "openrouter",
		name:         "OpenRouter",
		shortName:    "OpenRouter",
		sourceTag:    "API",
		apiKey:       resolveKey(apiKey, "OPENROUTER_API_KEY"),
		endpoint:     strings.TrimSpace(endpoint),
		parse: func(body []byte) ([]model.Bucket, error) {
			var resp struct {
				Data struct {
					TotalCredits float64 `json:"total_credits"`
					TotalUsage   float64 `json:"total_usage"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &resp); err != nil {
				return nil, err
			}
			rem := resp.Data.TotalCredits - resp.Data.TotalUsage
			if rem < 0 {
				rem = 0
			}
			return []model.Bucket{
				{
					Window:   model.WindowBalance,
					Kind:     model.MetricCurrency,
					Label:    "余额",
					Balance:  rem,
					Currency: "USD",
				},
				{
					Window:   model.WindowUsed,
					Kind:     model.MetricCurrency,
					Label:    "已用",
					Balance:  resp.Data.TotalUsage,
					Currency: "USD",
				},
			}, nil
		},
	}
}

// NewMoonshot creates a Moonshot (Kimi) balance provider (`GET /v1/users/me/balance`).
func NewMoonshot(apiKey, endpoint string) *HTTPBalanceProvider {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://api.moonshot.cn/v1/users/me/balance"
	}
	return &HTTPBalanceProvider{
		id:           "moonshot",
		providerType: "moonshot",
		name:         "Moonshot (Kimi)",
		shortName:    "Kimi",
		sourceTag:    "API",
		apiKey:       resolveKey(apiKey, "MOONSHOT_API_KEY"),
		endpoint:     strings.TrimSpace(endpoint),
		parse: func(body []byte) ([]model.Bucket, error) {
			var resp struct {
				Status bool `json:"status"`
				Data   struct {
					AvailableBalance float64 `json:"available_balance"`
					VoucherBalance   float64 `json:"voucher_balance"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &resp); err != nil {
				return nil, err
			}
			buckets := []model.Bucket{{
				Window:   model.WindowBalance,
				Kind:     model.MetricCurrency,
				Label:    "余额",
				Balance:  resp.Data.AvailableBalance,
				Currency: "CNY",
			}}
			if resp.Data.VoucherBalance > 0 {
				buckets = append(buckets, model.Bucket{
					Window:   model.WindowUsed,
					Kind:     model.MetricCurrency,
					Label:    "代金券",
					Balance:  resp.Data.VoucherBalance,
					Currency: "CNY",
				})
			}
			return buckets, nil
		},
	}
}

// NewSiliconFlow creates a SiliconFlow balance provider (`GET /v1/user/info`).
func NewSiliconFlow(apiKey, endpoint string) *HTTPBalanceProvider {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://api.siliconflow.cn/v1/user/info"
	}
	return &HTTPBalanceProvider{
		id:           "siliconflow",
		providerType: "siliconflow",
		name:         "SiliconFlow",
		shortName:    "Silicon",
		sourceTag:    "API",
		apiKey:       resolveKey(apiKey, "SILICONFLOW_API_KEY"),
		endpoint:     strings.TrimSpace(endpoint),
		parse: func(body []byte) ([]model.Bucket, error) {
			var resp struct {
				Data struct {
					TotalBalance string `json:"totalBalance"`
					Balance      string `json:"balance"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &resp); err != nil {
				return nil, err
			}
			raw := strings.TrimSpace(resp.Data.TotalBalance)
			if raw == "" {
				raw = strings.TrimSpace(resp.Data.Balance)
			}
			bal, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return nil, fmt.Errorf("parse siliconflow balance %q: %w", raw, err)
			}
			return []model.Bucket{{
				Window:   model.WindowBalance,
				Kind:     model.MetricCurrency,
				Label:    "余额",
				Balance:  bal,
				Currency: "CNY",
			}}, nil
		},
	}
}

// OneAPIProvider queries OpenAI-compatible billing endpoints used by One-API / New-API gateways.
type OneAPIProvider struct {
	id           string
	AccountLabel string
	BaseURL      string
	APIKey       string
	Currency     string
	Client       *http.Client
	NowFunc      func() time.Time
}

func NewOneAPI(baseURL, apiKey, currency string) *OneAPIProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = strings.TrimSpace(os.Getenv("ONEAPI_BASE_URL"))
	}
	if strings.TrimSpace(currency) == "" {
		currency = "USD"
	}
	return &OneAPIProvider{
		id:       "oneapi",
		BaseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:   resolveKey(apiKey, "ONEAPI_API_KEY"),
		Currency: strings.ToUpper(strings.TrimSpace(currency)),
		Client:   &http.Client{Timeout: 15 * time.Second},
		NowFunc:  time.Now,
	}
}

// WithAccount assigns an instance-specific disambiguation label and derived provider ID.
func (p *OneAPIProvider) WithAccount(label string) *OneAPIProvider {
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		lbl = fallbackAccountLabel(p.APIKey, p.BaseURL, true)
	}
	p.AccountLabel = lbl
	p.id = slugifyAccountID("oneapi", lbl)
	return p
}

func (p *OneAPIProvider) ID() string {
	if p.id != "" {
		return p.id
	}
	return "oneapi"
}
func (p *OneAPIProvider) Name() string     { return "One-API Gateway" }
func (p *OneAPIProvider) Kind() SourceKind { return SourceRemote }
func (p *OneAPIProvider) Available() bool  { return p.BaseURL != "" && p.APIKey != "" }

func (p *OneAPIProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()
	hint := sanitizeSourceHint(p.BaseURL)
	errSnap := func(err error) model.Snapshot {
		return model.Snapshot{
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			ProviderType: "oneapi",
			SourceTag:    "中转",
			AccountLabel: p.AccountLabel,
			SourceHint:   hint,
			FetchedAt:    now,
			Err:          err.Error(),
		}
	}

	subBody, err := p.get(ctx, p.BaseURL+"/v1/dashboard/billing/subscription")
	if err != nil {
		return errSnap(err), err
	}
	var sub struct {
		HardLimitUSD float64 `json:"hard_limit_usd"`
	}
	if err := json.Unmarshal(subBody, &sub); err != nil {
		return errSnap(err), err
	}

	usageBody, err := p.get(ctx, p.BaseURL+"/v1/dashboard/billing/usage")
	if err != nil {
		return errSnap(err), err
	}
	var usage struct {
		TotalUsage float64 `json:"total_usage"` // OpenAI billing returns cents (1/100 USD)
	}
	if err := json.Unmarshal(usageBody, &usage); err != nil {
		return errSnap(err), err
	}

	rem := sub.HardLimitUSD - (usage.TotalUsage / 100.0)
	if rem < 0 {
		rem = 0
	}

	return model.Snapshot{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		ProviderType: "oneapi",
		SourceTag:    "中转",
		AccountLabel: p.AccountLabel,
		SourceHint:   hint,
		Groups: []model.Group{
			{
				ID:        p.ID(),
				Name:      "One-API Gateway",
				ShortName: "OneAPI",
				Buckets: []model.Bucket{
					{
						Window:   model.WindowBalance,
						Kind:     model.MetricCurrency,
						Label:    "余额",
						Balance:  rem,
						Currency: p.Currency,
					},
					{
						Window:   model.WindowUsed,
						Kind:     model.MetricCurrency,
						Label:    "已用",
						Balance:  usage.TotalUsage / 100.0,
						Currency: p.Currency,
					},
				},
			},
		},
		FetchedAt: now,
	}, nil
}

// NewBalanceAccount builds a balance Provider instance from a BalanceAccountConfig entry.
// Unlike single-field defaults, balance_accounts entries do not implicitly inherit global env keys.
func NewBalanceAccount(cfg config.BalanceAccountConfig) Provider {
	if !cfg.IsEnabled() {
		return nil
	}
	key := strings.TrimSpace(cfg.APIKey)
	if key == "" {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "deepseek":
		p := NewDeepSeek(key, cfg.Endpoint)
		p.APIKey = key
		return p.WithAccount(cfg.Label)
	case "openrouter":
		p := NewOpenRouter(key, cfg.Endpoint)
		p.apiKey = key
		return p.WithAccount(cfg.Label)
	case "moonshot", "kimi":
		p := NewMoonshot(key, cfg.Endpoint)
		p.apiKey = key
		return p.WithAccount(cfg.Label)
	case "siliconflow":
		p := NewSiliconFlow(key, cfg.Endpoint)
		p.apiKey = key
		return p.WithAccount(cfg.Label)
	case "oneapi", "newapi", "one-api", "new-api":
		baseURL := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
		if baseURL == "" {
			return nil
		}
		p := NewOneAPI(baseURL, key, cfg.Currency)
		p.BaseURL = baseURL
		p.APIKey = key
		return p.WithAccount(cfg.Label)
	default:
		return nil
	}
}

func (p *OneAPIProvider) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Accept", "application/json")

	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oneapi HTTP %d", resp.StatusCode)
	}
	return body, nil
}
