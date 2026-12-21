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

// DeepSeekProvider queries the official DeepSeek balance API.
type DeepSeekProvider struct {
	id           string
	AccountLabel string
	APIKey       string
	Endpoint     string
	Client       *http.Client
	NowFunc      func() time.Time
}

func NewDeepSeek(apiKey, endpoint string) *DeepSeekProvider {
	if strings.TrimSpace(apiKey) == "" {
		apiKey = strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	}
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "https://api.deepseek.com/user/balance"
	}
	return &DeepSeekProvider{
		id:       "deepseek",
		APIKey:   strings.TrimSpace(apiKey),
		Endpoint: endpoint,
		Client:   &http.Client{Timeout: 15 * time.Second},
		NowFunc:  time.Now,
	}
}

// WithAccount assigns an instance-specific disambiguation label and derived provider ID.
func (p *DeepSeekProvider) WithAccount(label string) *DeepSeekProvider {
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		lbl = fallbackAccountLabel(p.APIKey, p.Endpoint, false)
	}
	p.AccountLabel = lbl
	p.id = slugifyAccountID("deepseek", lbl)
	return p
}

func (p *DeepSeekProvider) ID() string {
	if p.id != "" {
		return p.id
	}
	return "deepseek"
}
func (p *DeepSeekProvider) Name() string     { return "DeepSeek" }
func (p *DeepSeekProvider) Kind() SourceKind { return SourceRemote }

func (p *DeepSeekProvider) Available() bool {
	return p.APIKey != ""
}

type deepSeekBalanceResp struct {
	IsAvailable  bool `json:"is_available"`
	BalanceInfos []struct {
		Currency        string `json:"currency"`
		TotalBalance    string `json:"total_balance"`
		GrantedBalance  string `json:"granted_balance"`
		ToppedUpBalance string `json:"topped_up_balance"`
	} `json:"balance_infos"`
}

func (p *DeepSeekProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()
	hint := sanitizeSourceHint(p.Endpoint)
	errSnap := func(err error) model.Snapshot {
		return model.Snapshot{
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			ProviderType: "deepseek",
			SourceTag:    "API",
			AccountLabel: p.AccountLabel,
			SourceHint:   hint,
			FetchedAt:    now,
			Err:          err.Error(),
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Endpoint, nil)
	if err != nil {
		return errSnap(err), err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Accept", "application/json")

	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return errSnap(err), err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return errSnap(err), err
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("deepseek balance HTTP %d", resp.StatusCode)
		return errSnap(err), err
	}

	var parsed deepSeekBalanceResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return errSnap(err), err
	}

	buckets := make([]model.Bucket, 0, len(parsed.BalanceInfos)*2)
	for _, info := range parsed.BalanceInfos {
		bal, err := strconv.ParseFloat(strings.TrimSpace(info.TotalBalance), 64)
		if err != nil {
			continue
		}
		cur := strings.ToUpper(strings.TrimSpace(info.Currency))
		buckets = append(buckets, model.Bucket{
			Window:   model.WindowBalance,
			Kind:     model.MetricCurrency,
			Label:    "余额",
			Balance:  bal,
			Currency: cur,
		})
		if granted, err := strconv.ParseFloat(strings.TrimSpace(info.GrantedBalance), 64); err == nil && granted > 0 {
			buckets = append(buckets, model.Bucket{
				Window:   model.WindowUsed,
				Kind:     model.MetricCurrency,
				Label:    "赠金",
				Balance:  granted,
				Currency: cur,
			})
		}
	}
	if len(buckets) == 0 {
		err := fmt.Errorf("deepseek balance_infos is empty")
		return errSnap(err), err
	}

	return model.Snapshot{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		ProviderType: "deepseek",
		SourceTag:    "API",
		AccountLabel: p.AccountLabel,
		SourceHint:   hint,
		Groups: []model.Group{
			{
				ID:        p.ID(),
				Name:      "DeepSeek",
				ShortName: "DeepSeek",
				Buckets:   buckets,
			},
		},
		FetchedAt: now,
	}, nil
}
