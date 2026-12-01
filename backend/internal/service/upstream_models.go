package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/geminicli"
)

const upstreamModelsBodyLimit int64 = 8 << 20

// UpstreamModelSyncErrorKind classifies model sync failures for safe HTTP mapping.
type UpstreamModelSyncErrorKind string

const (
	// UpstreamModelSyncErrorConfiguration means the account or server configuration cannot perform the sync.
	UpstreamModelSyncErrorConfiguration UpstreamModelSyncErrorKind = "configuration"
	// UpstreamModelSyncErrorUnsupported means the account format is intentionally unsupported for live model sync.
	UpstreamModelSyncErrorUnsupported UpstreamModelSyncErrorKind = "unsupported"
	// UpstreamModelSyncErrorUpstream means the configured upstream failed or returned an unusable response.
	UpstreamModelSyncErrorUpstream UpstreamModelSyncErrorKind = "upstream"
)

// UpstreamModelSyncError keeps internal failure details wrapped while exposing a safe client message.
type UpstreamModelSyncError struct {
	Kind    UpstreamModelSyncErrorKind
	Message string
	Err     error
}

func (e *UpstreamModelSyncError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return e.Message
	}
	return e.Message + ": " + e.Err.Error()
}

func (e *UpstreamModelSyncError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// SafeMessage returns the sanitized message that can be sent to API clients.
func (e *UpstreamModelSyncError) SafeMessage() string {
	if e == nil || strings.TrimSpace(e.Message) == "" {
		return "Failed to sync upstream models"
	}
	return e.Message
}

func newUpstreamModelSyncConfigError(message string, err error) error {
	return &UpstreamModelSyncError{Kind: UpstreamModelSyncErrorConfiguration, Message: message, Err: err}
}

func newUpstreamModelSyncUnsupportedError(message string, err error) error {
	return &UpstreamModelSyncError{Kind: UpstreamModelSyncErrorUnsupported, Message: message, Err: err}
}

func newUpstreamModelSyncUpstreamError(message string, err error) error {
	return &UpstreamModelSyncError{Kind: UpstreamModelSyncErrorUpstream, Message: message, Err: err}
}

// FetchUpstreamSupportedModels fetches the live model list from the account's upstream API format.
func (s *AccountTestService) FetchUpstreamSupportedModels(ctx context.Context, account *Account) ([]string, error) {
	if s == nil {
		return nil, newUpstreamModelSyncConfigError("Account test service is not configured", nil)
	}
	if account == nil {
		return nil, newUpstreamModelSyncConfigError("Account is required", nil)
	}
	if account.Platform == PlatformMiniMaxH3CompShare {
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("CompShare requires an API key account", nil)
		}
		return []string{MiniMaxH3VideoDefaultModel, CompShareVideoLiteModel}, nil
	}
	if account.Platform == PlatformApophisSeedance {
		// The upstream documents no model-list endpoint (its video models are not callable as
		// chat models, and GET /v1/models answers a list without them), while the models this
		// platform serves are all in the local table. Like CompShare, the list is local.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Apophis Seedance requires an API key account", nil)
		}
		return apophisModelNames(), nil
	}
	if account.Platform == PlatformXSNSeedance {
		// The models this platform serves are all in the local table (one model whose limits and
		// price are known); another upstream model cannot be called until a row is added. Like
		// CompShare and Apophis, the list is local and needs no request.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("XSN Seedance requires an API key account", nil)
		}
		return xsnModelNames(), nil
	}
	if account.Platform == PlatformFengyueSeedance {
		// Local table, like XSN: one model whose limits are known, no request needed.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Fengyue Seedance requires an API key account", nil)
		}
		return fengyueModelNames(), nil
	}
	if account.Platform == PlatformHongpeiSeedance {
		// Local table, like XSN: the four models whose limits are known, no request needed.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Hongpei Seedance requires an API key account", nil)
		}
		return hongpeiModelNames(), nil
	}
	if account.Platform == PlatformVshiSeedance {
		// Local table, like XSN: the models whose limits are known, no request needed.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("VSHI Seedance requires an API key account", nil)
		}
		return vshiModelNames(), nil
	}
	if account.Platform == PlatformHuahuoSeedance {
		// Local table, like XSN: the models whose limits are known, no request needed. The
		// upstream's own model list (GET /v1/market) needs a customer key and carries every
		// product of the site, so it is not used here.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("HUAHUO Seedance requires an API key account", nil)
		}
		return huahuoModelNames(), nil
	}
	if account.Platform == PlatformZexiSeedance {
		// Local table, like XSN: the four models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Zexi Seedance requires an API key account", nil)
		}
		return zexiModelNames(), nil
	}
	if account.Platform == PlatformXMSeedance {
		// Local table, like XSN: the three models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("XM Seedance requires an API key account", nil)
		}
		return xmModelNames(), nil
	}
	if account.Platform == PlatformNaiwaSeedance {
		// Local table, like XM: the three models whose limits are known, no request needed. Which of
		// them a key may call depends on the key on the upstream, so the administrator removes the
		// models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Naiwa Seedance requires an API key account", nil)
		}
		return naiwaModelNames(), nil
	}
	if account.Platform == PlatformV6KSeedance {
		// Local table, like XM: the three models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("V6K Seedance requires an API key account", nil)
		}
		return v6kModelNames(), nil
	}
	if account.Platform == PlatformFoxSeedance {
		// Local table, like XM: the three models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Fox Seedance requires an API key account", nil)
		}
		return foxModelNames(), nil
	}
	if account.Platform == PlatformDramaSeedance {
		// Local table, like XM: the three models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Drama Seedance requires an API key account", nil)
		}
		return dramaModelNames(), nil
	}
	if account.Platform == PlatformShuikuleSeedance {
		// Local table, like XM: the two models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Shuikule Seedance requires an API key account", nil)
		}
		return shuikuleModelNames(), nil
	}
	if account.Platform == PlatformJYYSeedance {
		// Local table, like XM: the four models whose limits are known, no request needed. Which of
		// them a key may call depends on the key's group on the upstream, so the administrator removes
		// the models the key cannot use from the whitelist.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("JYY Seedance requires an API key account", nil)
		}
		return jyyModelNames(), nil
	}
	if account.Platform == PlatformKyyWan {
		// Local table: the model whose limits are known, no request needed. The upstream's center has
		// more Wan3.0 models, but only those in kyyWanModels can be called through this platform.
		if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("Kyy Wan requires an API key account", nil)
		}
		return kyyWanModelNames(), nil
	}
	if account.Platform == PlatformByteDance || account.Platform == PlatformWan3 || account.Platform == PlatformMiniMaxH3 || account.Platform == PlatformPixverseV6 || account.Platform == PlatformGrokImagineVideo || account.Platform == PlatformKuaishou {
		platformLabel := "ByteDance"
		fixedModels := byteDanceModels()
		if account.Platform == PlatformWan3 {
			platformLabel = "Wan3.0"
			fixedModels = []string{Wan30VideoDefaultModel, Wan30VideoPrimeModel}
		} else if account.Platform == PlatformMiniMaxH3 {
			platformLabel = "MiniMax-H3"
			fixedModels = []string{MiniMaxH3VideoDefaultModel, MiniMaxHailuo23VideoModel}
		} else if account.Platform == PlatformPixverseV6 {
			platformLabel = "Pixverse-V6"
			fixedModels = []string{PixverseV6VideoDefaultModel}
		} else if account.Platform == PlatformGrokImagineVideo {
			platformLabel = "Grok Imagine Video"
			fixedModels = []string{GrokImagineVideoDefaultModel}
		} else if account.Platform == PlatformKuaishou {
			platformLabel = "Kuaishou"
			fixedModels = []string{KuaishouVideoDefaultModel}
		}
		if account.Type != AccountTypeAPIKey {
			return nil, newUpstreamModelSyncUnsupportedError(
				fmt.Sprintf("Unsupported %s account type for upstream model sync: %s", platformLabel, account.Type), nil,
			)
		}
		if strings.TrimSpace(account.GetOpenAIApiKey()) == "" {
			return nil, newUpstreamModelSyncConfigError("No "+platformLabel+" API key is available", nil)
		}
		return fixedModels, nil
	}

	if account.Platform == PlatformAntigravity && account.Type != AccountTypeAPIKey {
		return s.fetchAntigravityOAuthUpstreamModels(ctx, account)
	}

	if s.httpUpstream == nil {
		return nil, newUpstreamModelSyncConfigError("Upstream HTTP client is not configured", nil)
	}

	req, err := s.buildUpstreamModelsRequest(ctx, account)
	if err != nil {
		return nil, err
	}

	proxyURL := upstreamModelsProxyURL(account)
	resp, err := s.doUpstreamModelsRequest(req, proxyURL, account)
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to request upstream model list", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, upstreamModelsBodyLimit+1))
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to read upstream model list", err)
	}
	if int64(len(body)) > upstreamModelsBodyLimit {
		return nil, newUpstreamModelSyncUpstreamError("Upstream model list response is too large", fmt.Errorf("response exceeds %d bytes", upstreamModelsBodyLimit))
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// The client only gets "HTTP <status>"; the host and the start of the body are what
		// tell a blocked server IP (an HTML challenge page) from a bad key or a wrong path.
		snippet := strings.Join(strings.Fields(string(body)), " ")
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		slog.Warn("upstream_model_list_http_error",
			"platform", account.Platform,
			"host", req.URL.Host,
			"path", req.URL.Path,
			"status", resp.StatusCode,
			"content_type", resp.Header.Get("Content-Type"),
			"body_snippet", snippet,
		)
		return nil, newUpstreamModelSyncUpstreamError(
			fmt.Sprintf("Upstream model list request failed with HTTP %d", resp.StatusCode),
			fmt.Errorf("upstream model list returned HTTP %d", resp.StatusCode),
		)
	}

	models, err := extractUpstreamModelIDs(body)
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Upstream model list response was not valid JSON", err)
	}
	models = filterUpstreamModelsForPlatform(account.Platform, models)
	if len(models) == 0 {
		return nil, newUpstreamModelSyncUpstreamError(
			"Upstream model list did not contain usable model IDs; verify that the configured Base URL supports GET /models",
			nil,
		)
	}

	return models, nil
}

func (s *AccountTestService) buildUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	switch {
	case IsAudioPlatform(account.Platform):
		return s.buildAudioUpstreamModelsRequest(ctx, account)
	case account.Platform == PlatformAntigravity:
		return s.buildAntigravityAPIKeyModelsRequest(ctx, account)
	case account.IsGrok():
		return s.buildGrokUpstreamModelsRequest(ctx, account)
	case account.IsJimeng():
		return s.buildJimengUpstreamModelsRequest(ctx, account)
	case IsPPVideoPlatform(account.Platform):
		return s.buildPPVideoUpstreamModelsRequest(ctx, account)
	case account.IsOpenAICompatible():
		return s.buildOpenAIUpstreamModelsRequest(ctx, account)
	case account.IsGemini():
		return s.buildGeminiUpstreamModelsRequest(ctx, account)
	case account.IsAnthropic():
		return s.buildAnthropicUpstreamModelsRequest(ctx, account)
	default:
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported platform for upstream model sync: %s", account.Platform), nil,
		)
	}
}

func (s *AccountTestService) buildAudioUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported audio account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetOpenAIApiKey())
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No audio API key is available", nil)
	}
	baseURL := strings.TrimSpace(account.GetOpenAIBaseURL())
	if baseURL == "" {
		baseURL = AudioDefaultBaseURL
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid audio base URL", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid audio model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildGrokUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Grok account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No Grok API key is available", nil)
	}

	baseURL := strings.TrimSpace(account.GetCredential("base_url"))
	if baseURL == "" {
		baseURL = "https://api.x.ai"
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Grok base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Grok model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildJimengUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Jimeng account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetOpenAIApiKey())
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No Jimeng API key is available", nil)
	}

	baseURL := strings.TrimSpace(account.GetOpenAIBaseURL())
	if baseURL == "" {
		return nil, newUpstreamModelSyncConfigError("Jimeng base URL is required for upstream model sync", nil)
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Jimeng base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Jimeng model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildPPVideoUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Platform == PlatformMiniMaxH3CompShare {
		return nil, newUpstreamModelSyncUnsupportedError("CompShare has no model-list endpoint; models are configured locally", nil)
	}
	if account.Platform == PlatformByteDance || account.Platform == PlatformWan3 || account.Platform == PlatformMiniMaxH3 || account.Platform == PlatformPixverseV6 || account.Platform == PlatformGrokImagineVideo || account.Platform == PlatformKuaishou {
		platformLabel := "ByteDance"
		if account.Platform == PlatformWan3 {
			platformLabel = "Wan3.0"
		} else if account.Platform == PlatformMiniMaxH3 {
			platformLabel = "MiniMax-H3"
		} else if account.Platform == PlatformPixverseV6 {
			platformLabel = "Pixverse-V6"
		} else if account.Platform == PlatformGrokImagineVideo {
			platformLabel = "Grok Imagine Video"
		} else if account.Platform == PlatformKuaishou {
			platformLabel = "Kuaishou"
		}
		return nil, newUpstreamModelSyncUnsupportedError(
			platformLabel+" ModelVerse does not expose a model-list endpoint; its fixed model is configured locally",
			nil,
		)
	}
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported PP video account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetOpenAIApiKey())
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No PP video API key is available", nil)
	}

	baseURL := strings.TrimSpace(account.GetOpenAIBaseURL())
	if baseURL == "" && account.Platform == Platform88APIVideo {
		baseURL = Video88APIDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformCTMOSeedance {
		baseURL = CTMOSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformXingAPISeedance {
		baseURL = XingAPISeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformJijiuSeedance {
		baseURL = JijiuSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformMiaowuSeedance {
		baseURL = MiaowuSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformPaisioSeedance {
		baseURL = PaisioSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformApophisSeedance {
		baseURL = ApophisSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformXSNSeedance {
		baseURL = XSNSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformFengyueSeedance {
		baseURL = FengyueSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformHongpeiSeedance {
		baseURL = HongpeiSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformVshiSeedance {
		baseURL = VshiSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformHuahuoSeedance {
		baseURL = HuahuoSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformZexiSeedance {
		baseURL = ZexiSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformXMSeedance {
		baseURL = XMSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformNaiwaSeedance {
		baseURL = NaiwaSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformV6KSeedance {
		baseURL = V6KSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformFoxSeedance {
		baseURL = FoxSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformShuikuleSeedance {
		baseURL = ShuikuleSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformJYYSeedance {
		baseURL = JYYSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformEvenSeedance {
		baseURL = EvenSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformDramaSeedance {
		baseURL = DramaSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformKyyWan {
		baseURL = KyyWanDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformMaiTokenSeedance {
		baseURL = MaiTokenSeedanceDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformGuangying {
		baseURL = GuangyingDefaultBaseURL
	}
	if baseURL == "" && account.Platform == PlatformOPONE {
		baseURL = OPONEDefaultBaseURL
	}
	if baseURL == "" {
		return nil, newUpstreamModelSyncConfigError("PP video base URL is required for upstream model sync", nil)
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid PP video base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid PP video model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildAnthropicUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.IsBedrock() || account.Type == AccountTypeServiceAccount {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Anthropic account type for upstream model sync: %s", account.Type), nil,
		)
	}

	baseURL := "https://api.anthropic.com"
	authHeaderName := ""
	authHeaderValue := ""
	apiKeyAuthToken := ""
	betaHeader := ""

	if account.IsOAuth() {
		accessToken := strings.TrimSpace(account.GetCredential("access_token"))
		if accessToken == "" && s.claudeTokenProvider != nil {
			token, tokenErr := s.claudeTokenProvider.GetAccessToken(ctx, account)
			if tokenErr != nil {
				return nil, newUpstreamModelSyncUpstreamError("Failed to get Anthropic access token", tokenErr)
			}
			accessToken = strings.TrimSpace(token)
		}
		if accessToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Anthropic access token is available", nil)
		}
		authHeaderName = "Authorization"
		authHeaderValue = "Bearer " + accessToken
		betaHeader = claude.DefaultBetaHeader
	} else if account.Type == AccountTypeAPIKey {
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return nil, newUpstreamModelSyncConfigError("No Anthropic API key is available", nil)
		}
		baseURL = account.GetBaseURL()
		if strings.TrimSpace(baseURL) == "" {
			baseURL = "https://api.anthropic.com"
		}
		apiKeyAuthToken = apiKey
		betaHeader = claude.APIKeyBetaHeader
	} else {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Anthropic account type for upstream model sync: %s", account.Type), nil,
		)
	}

	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Anthropic base URL", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildV1ModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Anthropic model list URL", err)
	}
	for key, value := range claude.DefaultHeaders {
		req.Header.Set(key, value)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", betaHeader)
	if authHeaderName != "" {
		req.Header.Set(authHeaderName, authHeaderValue)
	} else {
		setAnthropicAPIKeyAuthHeader(req.Header, account, apiKeyAuthToken)
	}
	// 账号级请求头覆写：模型列表探测与真实转发保持一致的最终头
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildAntigravityAPIKeyModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Antigravity account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No Antigravity API key is available", nil)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(account.GetCredential("base_url")), "/")
	if baseURL == "" {
		return nil, newUpstreamModelSyncConfigError("Antigravity API-key base URL is required for upstream model sync", nil)
	}
	if !strings.HasSuffix(strings.ToLower(baseURL), "/antigravity") {
		return nil, newUpstreamModelSyncUnsupportedError(
			"Antigravity API-key upstream model sync requires a compatible gateway base URL ending in /antigravity; use Antigravity OAuth for official Cloud Code upstreams",
			nil,
		)
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Antigravity base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildV1ModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Antigravity model list URL", err)
	}
	for key, value := range claude.DefaultHeaders {
		req.Header.Set(key, value)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", claude.APIKeyBetaHeader)
	req.Header.Set("x-api-key", apiKey)
	return req, nil
}

func (s *AccountTestService) buildOpenAIUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	if account.Type != AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported OpenAI-compatible account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No OpenAI-compatible API key is available", nil)
	}

	baseURL := account.GetBaseURL()
	if strings.TrimSpace(baseURL) == "" {
		if account.IsOpenAI() {
			baseURL = "https://api.openai.com"
		} else {
			return nil, newUpstreamModelSyncConfigError("OpenAI-compatible base URL is required for upstream model sync", nil)
		}
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid OpenAI-compatible base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid OpenAI-compatible model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	// 账号级请求头覆写：模型列表探测与真实转发保持一致的最终头
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildGeminiUpstreamModelsRequest(ctx context.Context, account *Account) (*http.Request, error) {
	baseURL := account.GetGeminiBaseURL(geminicli.AIStudioBaseURL)
	if strings.TrimSpace(baseURL) == "" {
		baseURL = geminicli.AIStudioBaseURL
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Gemini base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildGeminiModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Gemini model list URL", err)
	}
	req.Header.Set("Accept", "application/json")

	switch account.Type {
	case AccountTypeAPIKey:
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return nil, newUpstreamModelSyncConfigError("No Gemini API key is available", nil)
		}
		req.Header.Set("x-goog-api-key", apiKey)
	case AccountTypeOAuth:
		if strings.TrimSpace(account.GetCredential("project_id")) != "" {
			return nil, newUpstreamModelSyncUnsupportedError("Gemini Code Assist model listing is not supported by this sync button", nil)
		}
		if s.geminiTokenProvider == nil {
			return nil, newUpstreamModelSyncConfigError("Gemini token provider is not configured", nil)
		}
		accessToken, tokenErr := s.geminiTokenProvider.GetAccessToken(ctx, account)
		if tokenErr != nil {
			return nil, newUpstreamModelSyncUpstreamError("Failed to get Gemini access token", tokenErr)
		}
		accessToken = strings.TrimSpace(accessToken)
		if accessToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Gemini access token is available", nil)
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
	default:
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Gemini account type for upstream model sync: %s", account.Type), nil,
		)
	}

	return req, nil
}

func (s *AccountTestService) fetchAntigravityOAuthUpstreamModels(ctx context.Context, account *Account) ([]string, error) {
	if s.antigravityGatewayService == nil || s.antigravityGatewayService.GetTokenProvider() == nil {
		return nil, newUpstreamModelSyncConfigError("Antigravity token provider is not configured", nil)
	}

	accessToken, err := s.antigravityGatewayService.GetTokenProvider().GetAccessToken(ctx, account)
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to get Antigravity access token", err)
	}
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, newUpstreamModelSyncConfigError("No Antigravity access token is available", nil)
	}

	client, err := antigravity.NewClient(upstreamModelsProxyURL(account))
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Failed to configure Antigravity client", err)
	}
	modelsResp, _, err := client.FetchAvailableModels(ctx, accessToken, strings.TrimSpace(account.GetCredential("project_id")))
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to fetch Antigravity available models", err)
	}
	if modelsResp == nil || len(modelsResp.Models) == 0 {
		return nil, newUpstreamModelSyncUpstreamError("Upstream returned no supported models", nil)
	}

	models := make([]string, 0, len(modelsResp.Models))
	for modelID := range modelsResp.Models {
		models = append(models, strings.TrimSpace(modelID))
	}
	return dedupeAndSortModelIDs(models), nil
}

func (s *AccountTestService) doUpstreamModelsRequest(req *http.Request, proxyURL string, account *Account) (*http.Response, error) {
	if s.tlsFPProfileService == nil {
		return s.httpUpstream.DoWithTLS(req, proxyURL, account.ID, account.Concurrency, nil)
	}
	return s.httpUpstream.DoWithTLS(req, proxyURL, account.ID, account.Concurrency, s.tlsFPProfileService.ResolveTLSProfile(account))
}

func upstreamModelsProxyURL(account *Account) string {
	if account != nil && account.ProxyID != nil && account.Proxy != nil {
		return account.Proxy.URL()
	}
	return ""
}

func buildV1ModelsURL(base string) string {
	normalized := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(normalized, "/v1/models") {
		return normalized
	}
	if strings.HasSuffix(normalized, "/v1") {
		return normalized + "/models"
	}
	return normalized + "/v1/models"
}

func buildOpenAIModelsURL(base string) string {
	return buildOpenAIEndpointURL(base, "/v1/models")
}

func buildGeminiModelsURL(base string) string {
	normalized := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(normalized, "/v1beta/models") {
		return normalized
	}
	if strings.HasSuffix(normalized, "/v1beta") {
		return normalized + "/models"
	}
	return normalized + "/v1beta/models"
}

type upstreamModelEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func extractUpstreamModelIDs(body []byte) ([]string, error) {
	var response struct {
		Data   []upstreamModelEntry `json:"data"`
		Models []upstreamModelEntry `json:"models"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		var arrayResponse []upstreamModelEntry
		if arrayErr := json.Unmarshal(body, &arrayResponse); arrayErr != nil {
			return nil, fmt.Errorf("parse upstream model list: %w", err)
		}

		models := make([]string, 0, len(arrayResponse))
		for _, entry := range arrayResponse {
			models = append(models, upstreamModelEntryID(entry))
		}
		return dedupeAndSortModelIDs(models), nil
	}

	models := make([]string, 0, len(response.Data)+len(response.Models))
	for _, entry := range response.Data {
		models = append(models, upstreamModelEntryID(entry))
	}
	for _, entry := range response.Models {
		models = append(models, upstreamModelEntryID(entry))
	}

	if len(models) == 0 {
		var arrayResponse []upstreamModelEntry
		if err := json.Unmarshal(body, &arrayResponse); err == nil {
			for _, entry := range arrayResponse {
				models = append(models, upstreamModelEntryID(entry))
			}
		}
	}

	return dedupeAndSortModelIDs(models), nil
}

func upstreamModelEntryID(entry upstreamModelEntry) string {
	modelID := strings.TrimSpace(entry.ID)
	if modelID == "" {
		modelID = strings.TrimSpace(entry.Name)
	}
	return strings.TrimPrefix(modelID, "models/")
}

func dedupeAndSortModelIDs(models []string) []string {
	seen := make(map[string]struct{}, len(models))
	result := make([]string, 0, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if _, exists := seen[model]; exists {
			continue
		}
		seen[model] = struct{}{}
		result = append(result, model)
	}
	sort.Strings(result)
	return result
}

func filterUpstreamModelsForPlatform(platform string, models []string) []string {
	if platform == Platform88APIVideo || platform == PlatformOPONE || platform == PlatformMiaowuSeedance || platform == PlatformPaisioSeedance || platform == PlatformApophisSeedance || platform == PlatformEvenSeedance {
		// Model discovery must remain open to new upstream names. Administrators
		// select video models from the live list before saving the account.
		return models
	}
	if !IsPPVideoPlatform(platform) && !IsAudioPlatform(platform) {
		return models
	}

	filtered := make([]string, 0, len(models))
	for _, model := range models {
		normalized := strings.ToLower(strings.TrimSpace(model))
		switch platform {
		case PlatformMiniMaxSpeech:
			if strings.HasPrefix(normalized, "speech-") ||
				(strings.Contains(normalized, "minimax") && strings.Contains(normalized, "speech")) {
				filtered = append(filtered, model)
			}
		case PlatformQwenTTS:
			if strings.HasPrefix(normalized, "qwen") && strings.Contains(normalized, "tts") {
				filtered = append(filtered, model)
			}
		case PlatformKling:
			if strings.HasPrefix(normalized, "kling-") {
				filtered = append(filtered, model)
			}
		case PlatformHappyHourse:
			if strings.HasPrefix(normalized, "happyhorse-") {
				filtered = append(filtered, model)
			}
		case PlatformSeedance:
			if strings.HasPrefix(normalized, "doubao-seedance-") ||
				strings.HasPrefix(normalized, "seedance") {
				filtered = append(filtered, model)
			}
		case PlatformCTMOSeedance:
			if ppVideoIsCTMOSeedanceModel(model) {
				filtered = append(filtered, model)
			}
		case PlatformXingAPISeedance:
			if ppVideoIsXingAPISeedanceModel(model) {
				filtered = append(filtered, model)
			}
		case PlatformJijiuSeedance:
			// The upstream lists every model of the site (chat, image, music); keep only its Seedance models.
			if publicModel, ok := ppVideoJijiuPublicModel(model); ok {
				filtered = append(filtered, publicModel)
			}
		case PlatformMaiTokenSeedance:
			if publicModel, ok := ppVideoMaiTokenPublicModel(model); ok {
				filtered = append(filtered, publicModel)
			}
		case PlatformGuangying:
			if publicModel, ok := ppVideoGuangyingPublicModel(model); ok {
				filtered = append(filtered, publicModel)
			}
		case PlatformByteDance:
			if ppVideoByteDanceModelAllowed(model) {
				filtered = append(filtered, model)
			}
		case PlatformWan3:
			if ppVideoIsWan30Model(model) {
				filtered = append(filtered, model)
			}
		case PlatformKyyWan:
			if spec, ok := kyyWanModelSpecFor(model); ok {
				filtered = append(filtered, spec.Name)
			}
		case PlatformMiniMaxH3:
			if ppVideoIsMiniMaxModel(model) {
				filtered = append(filtered, model)
			}
		case PlatformMiniMaxH3CompShare:
			if ppVideoModelBelongsToPlatform(platform, model) {
				filtered = append(filtered, model)
			}
		case PlatformPixverseV6:
			if strings.EqualFold(strings.TrimSpace(model), PixverseV6VideoDefaultModel) {
				filtered = append(filtered, model)
			}
		case PlatformGrokImagineVideo:
			if strings.EqualFold(strings.TrimSpace(model), GrokImagineVideoDefaultModel) {
				filtered = append(filtered, model)
			}
		case PlatformKuaishou:
			if strings.EqualFold(strings.TrimSpace(model), KuaishouVideoDefaultModel) {
				filtered = append(filtered, model)
			}
		}
	}
	return filtered
}
