package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// BalanceParser converts raw HTTP response body into one or more currency buckets.
type BalanceParser func(body []byte) ([]model.Bucket, error)

// HTTPBalanceProvider is a reusable preset engine for official balance APIs.
type HTTPBalanceProvider struct {
	id        string
	name      string
	shortName string
	apiKey    string
	endpoint  string
	parse     BalanceParser
	Client    *http.Client
	NowFunc   func() time.Time
}

func (p *HTTPBalanceProvider) ID() string       { return p.id }
func (p *HTTPBalanceProvider) Name() string     { return p.name }
func (p *HTTPBalanceProvider) Kind() SourceKind { return SourceRemote }
func (p *HTTPBalanceProvider) Available() bool  { return p.apiKey != "" && p.endpoint != "" }

func (p *HTTPBalanceProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()

	body, err := p.doGet(ctx, p.endpoint)
	if err != nil {
		return model.Snapshot{ProviderID: p.id, ProviderName: p.name, FetchedAt: now, Err: err.Error()}, err
	}
	buckets, err := p.parse(body)
	if err != nil {
		return model.Snapshot{ProviderID: p.id, ProviderName: p.name, FetchedAt: now, Err: err.Error()}, err
	}
	return model.Snapshot{
		ProviderID:   p.id,
		ProviderName: p.name,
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
		id:        "openrouter",
		name:      "OpenRouter",
		shortName: "OpenRouter",
		apiKey:    resolveKey(apiKey, "OPENROUTER_API_KEY"),
		endpoint:  strings.TrimSpace(endpoint),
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
		id:        "moonshot",
		name:      "Moonshot (Kimi)",
		shortName: "Kimi",
		apiKey:    resolveKey(apiKey, "MOONSHOT_API_KEY"),
		endpoint:  strings.TrimSpace(endpoint),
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
		id:        "siliconflow",
		name:      "SiliconFlow",
		shortName: "Silicon",
		apiKey:    resolveKey(apiKey, "SILICONFLOW_API_KEY"),
		endpoint:  strings.TrimSpace(endpoint),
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
	BaseURL  string
	APIKey   string
	Currency string
	Client   *http.Client
	NowFunc  func() time.Time
}

func NewOneAPI(baseURL, apiKey, currency string) *OneAPIProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = strings.TrimSpace(os.Getenv("ONEAPI_BASE_URL"))
	}
	if strings.TrimSpace(currency) == "" {
		currency = "USD"
	}
	return &OneAPIProvider{
		BaseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:   resolveKey(apiKey, "ONEAPI_API_KEY"),
		Currency: strings.ToUpper(strings.TrimSpace(currency)),
		Client:   &http.Client{Timeout: 15 * time.Second},
		NowFunc:  time.Now,
	}
}

func (p *OneAPIProvider) ID() string       { return "oneapi" }
func (p *OneAPIProvider) Name() string     { return "One-API Gateway" }
func (p *OneAPIProvider) Kind() SourceKind { return SourceRemote }
func (p *OneAPIProvider) Available() bool  { return p.BaseURL != "" && p.APIKey != "" }

func (p *OneAPIProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()

	subBody, err := p.get(ctx, p.BaseURL+"/v1/dashboard/billing/subscription")
	if err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}
	var sub struct {
		HardLimitUSD float64 `json:"hard_limit_usd"`
	}
	if err := json.Unmarshal(subBody, &sub); err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}

	usageBody, err := p.get(ctx, p.BaseURL+"/v1/dashboard/billing/usage")
	if err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}
	var usage struct {
		TotalUsage float64 `json:"total_usage"` // OpenAI billing returns cents (1/100 USD)
	}
	if err := json.Unmarshal(usageBody, &usage); err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}

	rem := sub.HardLimitUSD - (usage.TotalUsage / 100.0)
	if rem < 0 {
		rem = 0
	}

	return model.Snapshot{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		Groups: []model.Group{
			{
				ID:        "oneapi",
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
