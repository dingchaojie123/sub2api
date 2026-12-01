package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	pathpkg "path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

const (
	guangyingImageUploadLimit = int64(15 << 20)
	guangyingMediaUploadLimit = int64(500 << 20)
)

// ppVideoStatusAttemptTimeout bounds one upstream status query (connect, TLS, headers and
// body). Without it a stalled connection, for example a dead pooled HTTP/2 connection or a
// stuck TLS handshake, holds the request until TCP gives up, which took minutes in production
// (miaowu: 75-378s). A status query is a read-only GET, so it is safe to cut off and repeat.
// It is a variable only so tests can shorten it.
var ppVideoStatusAttemptTimeout = 20 * time.Second

// ppVideoStatusMaxAttempts is how many times a status query is tried before the caller falls
// back to the stored task state (customer requests) or waits for the next poll (poller).
const ppVideoStatusMaxAttempts = 2

// ppVideoTransportCause returns the short transport failure label (for example "connection reset by
// upstream") carried by a failover error, or "" when err has none. The raw error text of a
// transport failure is not logged by the poller, so this is the only hint of why a poll failed.
func ppVideoTransportCause(err error) string {
	var failoverErr *UpstreamFailoverError
	if errors.As(err, &failoverErr) && failoverErr != nil {
		return strings.TrimSpace(failoverErr.TransportCause)
	}
	return ""
}

var guangyingMediaDownloadClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           safeDialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !guangyingMediaURLAllowed(req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// ppVideoUpstreamErrorBodyLimit caps how much of an unparsed upstream error body is kept as the
// failure reason.
const ppVideoUpstreamErrorBodyLimit = 300

// PPVideoUpstreamErrorMessage returns the human-readable reason of an upstream HTTP error body.
// ExtractUpstreamErrorMessage only knows the OpenAI/Claude style (`error.message`), `detail` and a
// top-level `message`; video upstreams also answer `{"error":"text"}` (miaowu), `error.msg`,
// `errors[0].message` and the like, which used to leave the reason blank ("PP video upstream
// returned HTTP 400" and nothing else) so the operator could not tell what was wrong. When no known
// field matches, a trimmed copy of the raw body is returned instead of nothing.
func PPVideoUpstreamErrorMessage(body []byte) string {
	if message := strings.TrimSpace(ExtractUpstreamErrorMessage(body)); message != "" {
		return message
	}
	if gjson.ValidBytes(body) {
		if value := gjson.GetBytes(body, "error"); value.Type == gjson.String {
			if message := strings.TrimSpace(value.String()); message != "" {
				return message
			}
		}
		for _, path := range []string{
			"error.msg", "error.detail", "error.reason", "error.error", "errors.0.message", "errors.0",
			"data.message", "data.error", "reason", "error_message", "errorMessage", "err_msg", "detail.message",
		} {
			value := gjson.GetBytes(body, path)
			if value.Type != gjson.String {
				continue
			}
			if message := strings.TrimSpace(value.String()); message != "" {
				return message
			}
		}
	}
	raw := strings.Join(strings.Fields(string(body)), " ")
	if raw == "" {
		return ""
	}
	if runes := []rune(raw); len(runes) > ppVideoUpstreamErrorBodyLimit {
		raw = string(runes[:ppVideoUpstreamErrorBodyLimit]) + "..."
	}
	return raw
}

// PPVideoUpstreamError preserves an HTTP error returned by video submission,
// status, or asset endpoints so callers can distinguish permanent provider
// responses from transport failures.
type PPVideoUpstreamError struct {
	StatusCode   int
	ResponseBody []byte
	err          error
}

func (e *PPVideoUpstreamError) Error() string {
	if e == nil || e.err == nil {
		return "PP video upstream request failed"
	}
	return e.err.Error()
}

func (e *PPVideoUpstreamError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

// ForwardPPVideoBuffered forwards one PP video submission or status request
// without writing the response. The caller persists the response before it is
// sent back to the client so billing state cannot be lost.
func (s *OpenAIGatewayService) ForwardPPVideoBuffered(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	operation PPVideoOperation,
	taskID string,
	body []byte,
	publicRequests ...PPVideoPublicRequest,
) (*OpenAIForwardResult, error) {
	return s.ForwardPPVideoSubmissionBuffered(
		ctx,
		c,
		account,
		operation,
		taskID,
		&PPVideoSubmissionBody{JSON: body},
		publicRequests...,
	)
}

// ForwardPPVideoSubmissionBuffered accepts either normalized JSON or a
// request-scoped multipart submission and keeps the response buffered for
// task persistence before it is returned to the client.
func (s *OpenAIGatewayService) ForwardPPVideoSubmissionBuffered(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	operation PPVideoOperation,
	taskID string,
	submission *PPVideoSubmissionBody,
	publicRequests ...PPVideoPublicRequest,
) (*OpenAIForwardResult, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("PP video upstream transport is unavailable")
	}
	if account == nil || !IsPPVideoPlatform(account.Platform) {
		return nil, fmt.Errorf("PP video account is required")
	}
	if submission != nil && submission.Multipart != nil && account.Platform != PlatformMaiTokenSeedance {
		return nil, fmt.Errorf("PP video multipart submission is only supported for %s", PlatformMaiTokenSeedance)
	}

	isCancel := operation == PPVideoOperationCancel
	isStatus := strings.TrimSpace(taskID) != "" && !isCancel
	isSubmission := !isStatus && !isCancel
	publicRequest := PPVideoPublicRequest{}
	if len(publicRequests) > 0 {
		publicRequest = publicRequests[0]
	}
	var upstreamBody []byte
	if submission != nil {
		upstreamBody = submission.JSON
	}
	var path string
	var err error
	if isStatus {
		path, err = PPVideoStatusUpstreamPath(account.Platform, operation, taskID)
	} else if isCancel {
		path, err = PPVideoUpstreamPath(account.Platform, operation, taskID)
	} else {
		path, err = PPVideoUpstreamPath(account.Platform, operation, "")
	}
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(account.GetOpenAIApiKey())
	if token == "" {
		return nil, fmt.Errorf("PP video api key not found in credentials")
	}
	baseURLRaw := account.GetOpenAIBaseURL()
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == Platform88APIVideo {
		baseURLRaw = Video88APIDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformCTMOSeedance {
		baseURLRaw = CTMOSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformXingAPISeedance {
		baseURLRaw = XingAPISeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformJijiuSeedance {
		baseURLRaw = JijiuSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformMiaowuSeedance {
		baseURLRaw = MiaowuSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformPaisioSeedance {
		baseURLRaw = PaisioSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformApophisSeedance {
		baseURLRaw = ApophisSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformXSNSeedance {
		baseURLRaw = XSNSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformFengyueSeedance {
		baseURLRaw = FengyueSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformHongpeiSeedance {
		baseURLRaw = HongpeiSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformVshiSeedance {
		baseURLRaw = VshiSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformHuahuoSeedance {
		baseURLRaw = HuahuoSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformZexiSeedance {
		baseURLRaw = ZexiSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformXMSeedance {
		baseURLRaw = XMSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformNaiwaSeedance {
		baseURLRaw = NaiwaSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformV6KSeedance {
		baseURLRaw = V6KSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformFoxSeedance {
		baseURLRaw = FoxSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformShuikuleSeedance {
		baseURLRaw = ShuikuleSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformJYYSeedance {
		baseURLRaw = JYYSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformEvenSeedance {
		baseURLRaw = EvenSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformDramaSeedance {
		baseURLRaw = DramaSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformKyyWan {
		baseURLRaw = KyyWanDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformMaiTokenSeedance {
		baseURLRaw = MaiTokenSeedanceDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformGuangying {
		baseURLRaw = GuangyingDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformOPONE {
		baseURLRaw = OPONEDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" && account.Platform == PlatformMiniMaxH3CompShare {
		baseURLRaw = CompShareVideoDefaultBaseURL
	}
	if strings.TrimSpace(baseURLRaw) == "" &&
		(account.Platform == PlatformByteDance || account.Platform == PlatformWan3 || account.Platform == PlatformMiniMaxH3 || account.Platform == PlatformPixverseV6 || account.Platform == PlatformGrokImagineVideo || account.Platform == PlatformKuaishou) {
		baseURLRaw = ModelVerseVideoDefaultBaseURL
	}
	baseURL, err := normalizePPVideoBaseURL(baseURLRaw)
	if err != nil {
		return nil, err
	}
	proxyURL := ppVideoAccountProxyURL(account)
	upstreamCtx, release := detachUpstreamContext(ctx)
	defer release()

	method := http.MethodPost
	var reader io.Reader
	var requestBody io.ReadCloser
	var requestContentType string
	if isStatus || isCancel {
		method = http.MethodGet
		if isCancel && account.Platform == PlatformMiniMaxH3CompShare {
			method = http.MethodDelete
		}
	} else {
		if len(upstreamBody) == 0 {
			return nil, fmt.Errorf("PP video request body is empty")
		}
		if strings.TrimSpace(publicRequest.Model) == "" || account.Platform == PlatformMiniMaxH3CompShare {
			var prepared []byte
			prepared, publicRequest, err = PreparePPVideoRequestBodyForAccount(account, operation, upstreamBody)
			if err != nil {
				return nil, err
			}
			upstreamBody = prepared
		}
		upstreamBody = restoreLegacyTikTokSeedanceOneModelInBody(account.Platform, publicRequest, upstreamBody)
		if account.Platform == PlatformByteDance {
			upstreamBody, err = s.prepareByteDancePrivateImageAssets(upstreamCtx, baseURL, token, proxyURL, account, upstreamBody)
			if err != nil {
				return nil, err
			}
		}
		if account.Platform == PlatformGuangying {
			upstreamBody, err = s.prepareGuangyingAssets(upstreamCtx, baseURL, token, proxyURL, account, upstreamBody)
			if err != nil {
				return nil, err
			}
		}
		if submission == nil || submission.Multipart == nil {
			reader = bytes.NewReader(upstreamBody)
		} else {
			effectiveSubmission := &PPVideoSubmissionBody{JSON: upstreamBody, Multipart: submission.Multipart}
			requestBody, requestContentType, err = effectiveSubmission.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = requestBody.Close() }()
			reader = requestBody
		}
	}
	req, err := http.NewRequestWithContext(upstreamCtx, method, strings.TrimRight(baseURL, "/")+path, reader)
	if err != nil {
		return nil, err
	}
	headers, err := PPVideoRequestHeaders(account.Platform, token)
	if err != nil {
		return nil, err
	}
	if isStatus || isCancel {
		headers, err = PPVideoStatusRequestHeaders(account.Platform, token)
		if err != nil {
			return nil, err
		}
	}
	req.Header = headers
	if isSubmission && requestContentType != "" {
		req.Header.Set("Content-Type", requestContentType)
	}
	if isSubmission && (account.Platform == PlatformGuangying || account.Platform == PlatformMaiTokenSeedance || account.Platform == PlatformHongpeiSeedance || account.Platform == PlatformVshiSeedance || account.Platform == PlatformHuahuoSeedance) {
		idempotencyKey := strings.TrimSpace(publicRequest.UpstreamIdempotencyKey)
		if idempotencyKey == "" {
			idempotencyKey, err = NewPPVideoLocalTaskID()
			if err != nil {
				return nil, fmt.Errorf("create PP video idempotency key: %w", err)
			}
		}
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	account.ApplyHeaderOverrides(req.Header)
	start := time.Now()
	// A status query is a read-only GET and is repeated freely; it gets a per-attempt deadline so a
	// stalled connection cannot hold the request for minutes. A cancel is not worth a second try.
	// A submission creates, and bills, a task upstream, so it is only repeated when the previous
	// attempt provably never delivered the request (ppVideoSendProbe): the connection could not be
	// established, or a stalled connect was cut off. A request that may have been written is never
	// resent. A streamed (multipart) body cannot be replayed, so it is sent once.
	maxAttempts := 1
	if isStatus {
		maxAttempts = ppVideoStatusMaxAttempts
	} else if isSubmission && req.GetBody != nil {
		maxAttempts = ppVideoSubmitMaxAttempts
	}
	var resp *http.Response
	var respBody []byte
	for attempt := 1; ; attempt++ {
		attemptReq := req
		cancelAttempt := context.CancelFunc(func() {})
		var sendProbe *ppVideoSendProbe
		if isStatus {
			var attemptCtx context.Context
			attemptCtx, cancelAttempt = context.WithTimeout(upstreamCtx, ppVideoStatusAttemptTimeout)
			attemptReq = req.WithContext(attemptCtx)
		} else if isSubmission && maxAttempts > 1 {
			var attemptCtx context.Context
			sendProbe, attemptCtx, cancelAttempt = newPPVideoSendProbe(upstreamCtx, ppVideoSubmitConnectTimeout)
			attemptReq = req.WithContext(attemptCtx)
			// Every attempt needs its own copy of the body; the previous one may be partly read.
			bodyCopy, bodyErr := req.GetBody()
			if bodyErr != nil {
				cancelAttempt()
				return nil, bodyErr
			}
			attemptReq.Body = bodyCopy
		}
		attemptResp, doErr := s.httpUpstream.Do(attemptReq, proxyURL, account.ID, account.Concurrency)
		if c != nil {
			SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(start).Milliseconds())
		}
		if doErr != nil && sendProbe != nil && sendProbe.connectTimedOut.Load() {
			// The raw error is just "context canceled"; report what actually happened.
			doErr = fmt.Errorf("timed out connecting to upstream after %s: %w", ppVideoSubmitConnectTimeout, context.DeadlineExceeded)
		}
		attemptErr := doErr
		var attemptBody []byte
		if doErr == nil {
			// The body must be read before the attempt's context is cancelled.
			attemptBody, attemptErr = ReadUpstreamResponseBody(attemptResp.Body, s.cfg, c, openAITooLargeError)
			_ = attemptResp.Body.Close()
		}
		// Read before cancelAttempt: afterwards the context always reports Canceled.
		attemptTimedOut := attemptReq.Context().Err() != nil
		cancelAttempt()

		if attemptErr == nil {
			resp, respBody = attemptResp, attemptBody
			break
		}
		// A transport failure or an attempt deadline is worth another try while the caller is still
		// waiting and its own deadline has not passed. Anything else (for example a response that is
		// too large) is final.
		callerWaiting := (ctx == nil || ctx.Err() == nil) && upstreamCtx.Err() == nil
		if isStatus && attempt < maxAttempts && callerWaiting && (doErr != nil || attemptTimedOut) {
			logger.L().Warn("pp_video.status_retry",
				zap.String("platform", account.Platform),
				zap.Int64("account_id", account.ID),
				zap.String("task_id", taskID),
				zap.Int("attempt", attempt),
				zap.Int64("elapsed_ms", time.Since(start).Milliseconds()),
				zap.String("cause", openAITransportErrorLabel(attemptErr)),
			)
			continue
		}
		// A submission is repeated only when the request provably never left this process, and not
		// for durable faults (dead proxy, DNS, refused connection) where another try is pointless.
		if isSubmission && doErr != nil && attempt < maxAttempts && callerWaiting &&
			sendProbe.provablyNotDelivered() && !classifyOpenAITransportError(doErr).Persistent {
			logger.L().Warn("pp_video.submit_retry",
				zap.String("platform", account.Platform),
				zap.Int64("account_id", account.ID),
				zap.Int("attempt", attempt),
				zap.Int64("elapsed_ms", time.Since(start).Milliseconds()),
				zap.Bool("connected", sendProbe.connected.Load()),
				zap.Bool("connect_timed_out", sendProbe.connectTimedOut.Load()),
				zap.String("cause", openAITransportErrorLabel(doErr)),
			)
			select {
			case <-time.After(ppVideoSubmitRetryDelay):
			case <-upstreamCtx.Done():
			}
			continue
		}
		if doErr != nil || (isStatus && attemptTimedOut) {
			return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, attemptErr, false)
		}
		return nil, attemptErr
	}

	if resp.StatusCode >= http.StatusBadRequest {
		upstreamMessage := PPVideoUpstreamErrorMessage(respBody)
		if c != nil {
			SetOpsUpstreamError(c, resp.StatusCode, upstreamMessage, string(respBody))
		}
		upstreamErr := fmt.Errorf("PP video upstream returned HTTP %d", resp.StatusCode)
		if upstreamMessage != "" {
			upstreamErr = fmt.Errorf("PP video upstream returned HTTP %d: %s", resp.StatusCode, upstreamMessage)
		}
		wrappedErr := &PPVideoUpstreamError{
			StatusCode:   resp.StatusCode,
			ResponseBody: append([]byte(nil), respBody...),
			err:          upstreamErr,
		}
		if isStatus && resp.StatusCode >= http.StatusInternalServerError {
			return nil, wrappedErr
		}
		writeGrokMediaResponse(c, resp, respBody, s.responseHeaderFilter)
		if c != nil {
			MarkResponseCommitted(c)
		}
		return nil, wrappedErr
	}
	parsed, err := ParsePPVideoResponse(account.Platform, respBody)
	if err != nil {
		return nil, err
	}
	if isStatus && strings.TrimSpace(parsed.TaskID) == "" {
		parsed.TaskID = strings.TrimSpace(taskID)
	}
	if isSubmission && strings.TrimSpace(parsed.TaskID) == "" {
		return nil, fmt.Errorf("%s response missing task id", account.Platform)
	}
	if account.Platform == Platform88APIVideo && parsed.Status != PPVideoTaskStatusSucceeded {
		respBody = ppVideoWithoutPublicVideoURL(respBody)
	}
	if account.Platform == PlatformMiniMaxH3CompShare && parsed.Status != PPVideoTaskStatusSucceeded {
		respBody = ppVideoWithoutPublicVideoURL(respBody)
	}
	if account.Platform == PlatformMaiTokenSeedance && parsed.Status != PPVideoTaskStatusSucceeded {
		respBody = ppVideoWithoutPublicVideoURL(respBody)
	}
	if account.Platform == PlatformKyyWan && parsed.Status != PPVideoTaskStatusSucceeded {
		respBody = ppVideoWithoutPublicVideoURL(respBody)
	}
	if isStatus && account.Platform == PlatformPixverseV6 && parsed.Status == PPVideoTaskStatusSucceeded {
		if mediaURL := ppVideoExtractVideoURL(respBody); mediaURL != "" {
			ready, probeErr := s.ppVideoPixverseV6MediaURLReady(upstreamCtx, mediaURL, proxyURL, account)
			if probeErr != nil || !ready {
				parsed.Status = PPVideoTaskStatusProcessing
				respBody = ppVideoWithoutPublicVideoURL(respBody)
			}
		}
	}
	responseBody := respBody
	if !isCancel {
		responseBody = NormalizePPVideoPublicResponse(account.Platform, respBody, publicRequest, parsed)
	}
	responseHeaders := resp.Header.Clone()
	if responseHeaders == nil {
		responseHeaders = make(http.Header)
	}
	responseHeaders.Del("Content-Length")
	if len(responseBody) > 0 {
		responseHeaders.Set("Content-Type", "application/json")
	}
	model := strings.TrimSpace(publicRequest.Model)
	if model == "" {
		model = PPVideoModelFromBody(upstreamBody)
	}
	if model == "" {
		model = account.Platform
	}
	upstreamModel := strings.TrimSpace(publicRequest.UpstreamModel)
	if upstreamModel == "" {
		upstreamModel = PPVideoModelFromBody(upstreamBody)
	}
	if upstreamModel == "" {
		upstreamModel = model
	}
	result := &OpenAIForwardResult{
		RequestID:                      parsed.TaskID,
		ResponseID:                     parsed.TaskID,
		Model:                          model,
		BillingModel:                   model,
		UpstreamModel:                  upstreamModel,
		UpstreamEndpoint:               path,
		ResponseHeaders:                responseHeaders,
		Duration:                       time.Since(start),
		TaskStatus:                     parsed.Status,
		ErrorMessage:                   parsed.ErrorMessage,
		ResponseStatusCode:             resp.StatusCode,
		ResponseContentType:            strings.TrimSpace(responseHeaders.Get("Content-Type")),
		ResponseBody:                   append([]byte(nil), responseBody...),
		VideoCount:                     parsed.VideoCount,
		VideoResolution:                parsed.VideoResolution,
		VideoDurationMilliseconds:      parsed.GeneratedDurationMilliseconds,
		VideoInputDurationMilliseconds: parsed.InputVideoDurationMilliseconds,
		VideoProviderBillingSeconds:    parsed.ProviderBillingSeconds,
		VideoOutputWidth:               parsed.OutputWidth,
		VideoOutputHeight:              parsed.OutputHeight,
		VideoFrameRate:                 parsed.FrameRate,
	}
	if isSubmission {
		meta := PPVideoBillingMetadataFromRequest(account.Platform, upstreamBody)
		result.VideoDurationSeconds = meta.RequestedDurationSeconds
		if result.VideoResolution == "" {
			result.VideoResolution = meta.VideoResolution
		}
		if result.VideoCount <= 0 {
			result.VideoCount = meta.VideoCount
		}
		if result.VideoInputDurationMilliseconds <= 0 {
			result.VideoInputDurationMilliseconds = meta.InputVideoDurationMilliseconds
		}
		if result.VideoOutputWidth <= 0 {
			result.VideoOutputWidth = meta.OutputWidth
		}
		if result.VideoOutputHeight <= 0 {
			result.VideoOutputHeight = meta.OutputHeight
		}
		if result.VideoFrameRate <= 0 {
			result.VideoFrameRate = meta.FrameRate
		}
	}
	return result, nil
}

// RefreshPPVideoResultURL recovers delivery metadata lost by older normalization.
// It only reads the original task and never changes its status or billing state.
func (s *OpenAIGatewayService) RefreshPPVideoResultURL(ctx context.Context, account *Account, task *PPVideoTask) *PPVideoTask {
	if task == nil || account == nil || task.Platform != PlatformOPONE || account.Platform != task.Platform ||
		account.ID != task.AccountID || task.Status != PPVideoTaskStatusSucceeded || PPVideoProviderURLFromResponse([]byte(task.ResponseBody)) != "" {
		return task
	}
	refreshCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	providerURL, _ := s.lookupOPONEDeliveryURL(refreshCtx, account, task)
	if providerURL == "" {
		return task
	}
	responseBody, err := sjson.Set(task.ResponseBody, "provider_url", providerURL)
	if err != nil {
		return task
	}
	refreshed := *task
	refreshed.ResponseBody = responseBody
	return &refreshed
}

// lookupOPONEDeliveryURL reads delivery metadata without touching scheduling or billing.
// The boolean permits one more lookup for a transient failure or a still-pending URL.
func (s *OpenAIGatewayService) lookupOPONEDeliveryURL(ctx context.Context, account *Account, task *PPVideoTask) (string, bool) {
	if s == nil || s.httpUpstream == nil || account == nil || task == nil || account.ID != task.AccountID ||
		account.Platform != PlatformOPONE || task.Platform != PlatformOPONE || task.Status != PPVideoTaskStatusSucceeded || task.TaskID == "" {
		return "", false
	}
	base := account.GetOpenAIBaseURL()
	if base == "" {
		base = OPONEDefaultBaseURL
	}
	base, err := normalizePPVideoBaseURL(base)
	if err != nil {
		return "", false
	}
	path, err := PPVideoStatusUpstreamPath(PlatformOPONE, task.Operation, task.TaskID)
	if err != nil {
		return "", false
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), http.MethodGet, base+path, nil)
	if err != nil {
		return "", false
	}
	req.Header, err = PPVideoStatusRequestHeaders(PlatformOPONE, account.GetOpenAIApiKey())
	if err != nil {
		return "", false
	}
	account.ApplyHeaderOverrides(req.Header)
	resp, err := s.httpUpstream.Do(req, ppVideoAccountProxyURL(account), account.ID, account.Concurrency)
	if err != nil || resp == nil {
		return "", true
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500
	}
	raw, err := ReadUpstreamResponseBody(resp.Body, s.cfg, nil, openAITooLargeError)
	if err != nil {
		return "", true
	}
	parsed, err := ParsePPVideoResponse(PlatformOPONE, raw)
	if err != nil || parsed.TaskID != task.TaskID || parsed.Status == PPVideoTaskStatusFailed {
		return "", false
	}
	if parsed.Status != PPVideoTaskStatusSucceeded {
		return "", true
	}
	body := NormalizePPVideoPublicResponse(PlatformOPONE, raw, PPVideoPublicRequest{Model: task.Model}, parsed)
	providerURL := PPVideoProviderURLFromResponse(body)
	return providerURL, providerURL == ""
}

func ppVideoAccountProxyURL(account *Account) string {
	if account.ProxyID != nil && account.Proxy != nil {
		return account.Proxy.URL()
	}
	return ""
}

// ForwardPPVideoTaskContent serves the existing owner-checked /content endpoint.
// Completed OPONE tasks can have a working media URL even when their API stream stalls.
func (s *OpenAIGatewayService) ForwardPPVideoTaskContent(ctx context.Context, account *Account, task *PPVideoTask, rangeHeader, ifRangeHeader string) (*http.Response, error) {
	if s == nil || s.httpUpstream == nil || task == nil || !PPVideoTaskContentAvailable(task.Platform, task.Status, task.BillingStatus) || account == nil || account.ID != task.AccountID || account.Platform != task.Platform || task.TaskID == "" {
		return nil, fmt.Errorf("original video task account is required")
	}
	stored := ""
	if task.Platform == PlatformOPONE || task.Platform == PlatformMiaowuSeedance {
		stored = PPVideoProviderURLFromResponse([]byte(task.ResponseBody))
	}
	if task.Platform == PlatformOPONE && task.Status == PPVideoTaskStatusSucceeded {
		var fresh string
		for attempt := 0; attempt < 2 && ctx.Err() == nil; attempt++ {
			lookupCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			var retry bool
			fresh, retry = s.lookupOPONEDeliveryURL(lookupCtx, account, task)
			cancel()
			if !retry || stored != "" {
				break
			}
		}
		if resp := s.tryOPONEDelivery(ctx, account, fresh, rangeHeader, ifRangeHeader); resp != nil {
			return resp, nil
		}
		if stored != fresh {
			if resp := s.tryOPONEDelivery(ctx, account, stored, rangeHeader, ifRangeHeader); resp != nil {
				return resp, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.ForwardPPVideoContent(ctx, account, task.TaskID, rangeHeader, ifRangeHeader, stored)
}

func (s *OpenAIGatewayService) tryOPONEDelivery(ctx context.Context, account *Account, rawURL, rangeHeader, ifRangeHeader string) *http.Response {
	if !strings.HasPrefix(rawURL, "https://") {
		return nil
	}
	for _, proxy := range ppVideoDeliveryProxies(ppVideoAccountProxyURL(account)) {
		if ctx.Err() != nil {
			break
		}
		resp, err := s.forwardPPVideoExternalContent(WithHTTPUpstreamRedirectsDisabled(ctx), account, proxy, rawURL, rangeHeader, ifRangeHeader)
		if resp == nil {
			continue
		}
		mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err == nil && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) &&
			(mediaType == "" || strings.HasPrefix(mediaType, "video/") || mediaType == "application/octet-stream") {
			return resp
		}
		resp.Body.Close()
	}
	return nil
}

// ForwardPPVideoContent streams an authenticated upstream video through the
// original account. Some providers intentionally do not expose public URLs.
func (s *OpenAIGatewayService) ForwardPPVideoContent(ctx context.Context, account *Account, taskID, rangeHeader, ifRangeHeader string, fallbackURLs ...string) (*http.Response, error) {
	return s.forwardPPVideoContentWithMethod(ctx, http.MethodGet, account, taskID, rangeHeader, ifRangeHeader, fallbackURLs...)
}

func (s *OpenAIGatewayService) forwardPPVideoContentWithMethod(ctx context.Context, method string, account *Account, taskID, rangeHeader, ifRangeHeader string, fallbackURLs ...string) (*http.Response, error) {
	if s == nil || s.httpUpstream == nil {
		return nil, fmt.Errorf("PP video upstream transport is unavailable")
	}
	if account == nil || (account.Platform != PlatformCTMOSeedance && account.Platform != PlatformXingAPISeedance && account.Platform != PlatformJijiuSeedance && account.Platform != PlatformMiaowuSeedance && account.Platform != PlatformPaisioSeedance && account.Platform != PlatformApophisSeedance && account.Platform != PlatformXSNSeedance && account.Platform != PlatformFengyueSeedance && account.Platform != PlatformHongpeiSeedance && account.Platform != PlatformVshiSeedance && account.Platform != PlatformHuahuoSeedance && account.Platform != PlatformZexiSeedance && account.Platform != PlatformXMSeedance && account.Platform != PlatformNaiwaSeedance && account.Platform != PlatformV6KSeedance && account.Platform != PlatformFoxSeedance && account.Platform != PlatformShuikuleSeedance && account.Platform != PlatformEvenSeedance && account.Platform != PlatformDramaSeedance && account.Platform != PlatformMaiTokenSeedance && account.Platform != PlatformOPONE) {
		return nil, fmt.Errorf("authenticated-content PP video account is required")
	}
	if method != http.MethodGet && method != http.MethodHead {
		return nil, fmt.Errorf("PP video content method must be GET or HEAD")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("PP video task id is required")
	}
	token := strings.TrimSpace(account.GetOpenAIApiKey())
	if token == "" {
		return nil, fmt.Errorf("PP video api key not found in credentials")
	}
	baseURLRaw := strings.TrimSpace(account.GetOpenAIBaseURL())
	if baseURLRaw == "" {
		switch account.Platform {
		case PlatformCTMOSeedance:
			baseURLRaw = CTMOSeedanceDefaultBaseURL
		case PlatformXingAPISeedance:
			baseURLRaw = XingAPISeedanceDefaultBaseURL
		case PlatformJijiuSeedance:
			baseURLRaw = JijiuSeedanceDefaultBaseURL
		case PlatformMiaowuSeedance:
			baseURLRaw = MiaowuSeedanceDefaultBaseURL
		case PlatformPaisioSeedance:
			baseURLRaw = PaisioSeedanceDefaultBaseURL
		case PlatformApophisSeedance:
			baseURLRaw = ApophisSeedanceDefaultBaseURL
		case PlatformXSNSeedance:
			baseURLRaw = XSNSeedanceDefaultBaseURL
		case PlatformFengyueSeedance:
			baseURLRaw = FengyueSeedanceDefaultBaseURL
		case PlatformHongpeiSeedance:
			baseURLRaw = HongpeiSeedanceDefaultBaseURL
		case PlatformVshiSeedance:
			baseURLRaw = VshiSeedanceDefaultBaseURL
		case PlatformHuahuoSeedance:
			baseURLRaw = HuahuoSeedanceDefaultBaseURL
		case PlatformZexiSeedance:
			baseURLRaw = ZexiSeedanceDefaultBaseURL
		case PlatformXMSeedance:
			baseURLRaw = XMSeedanceDefaultBaseURL
		case PlatformNaiwaSeedance:
			baseURLRaw = NaiwaSeedanceDefaultBaseURL
		case PlatformV6KSeedance:
			baseURLRaw = V6KSeedanceDefaultBaseURL
		case PlatformFoxSeedance:
			baseURLRaw = FoxSeedanceDefaultBaseURL
		case PlatformShuikuleSeedance:
			baseURLRaw = ShuikuleSeedanceDefaultBaseURL
		case PlatformEvenSeedance:
			baseURLRaw = EvenSeedanceDefaultBaseURL
		case PlatformDramaSeedance:
			baseURLRaw = DramaSeedanceDefaultBaseURL
		case PlatformMaiTokenSeedance:
			baseURLRaw = MaiTokenSeedanceDefaultBaseURL
		case PlatformOPONE:
			baseURLRaw = OPONEDefaultBaseURL
		}
	}
	baseURL, err := normalizePPVideoBaseURL(baseURLRaw)
	if err != nil {
		return nil, err
	}
	contentPath := "/v1/videos/" + url.PathEscape(taskID) + "/content"
	if account.Platform == PlatformVshiSeedance {
		contentPath = vshiUnifiedVideosPath + "/" + url.PathEscape(taskID) + "/content"
	}
	requestMethod := method
	if account.Platform == PlatformXMSeedance || account.Platform == PlatformNaiwaSeedance {
		// The upstream may answer this endpoint with JSON that holds the download address instead
		// of the file; a HEAD request has no body to read it from, so the answer is fetched with
		// GET and followed (the caller of a HEAD request closes the body without reading it).
		requestMethod = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, requestMethod, strings.TrimRight(baseURL, "/")+contentPath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "video/*,application/octet-stream;q=0.9")
	if account.Platform == PlatformXMSeedance || account.Platform == PlatformNaiwaSeedance {
		req.Header.Set("Accept", "video/*,application/octet-stream;q=0.9,application/json;q=0.8")
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Authorization", "Bearer "+token)
	if rangeHeader = strings.TrimSpace(rangeHeader); rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
		if ifRangeHeader = strings.TrimSpace(ifRangeHeader); ifRangeHeader != "" {
			req.Header.Set("If-Range", ifRangeHeader)
		}
	}
	account.ApplyHeaderOverrides(req.Header)
	proxyURL := ppVideoAccountProxyURL(account)
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if account.Platform == PlatformXMSeedance || account.Platform == PlatformNaiwaSeedance {
		return s.followXMContentResponse(ctx, account, proxyURL, resp, err, rangeHeader, ifRangeHeader)
	}
	if (account.Platform != PlatformOPONE && account.Platform != PlatformMiaowuSeedance) || len(fallbackURLs) == 0 || strings.TrimSpace(fallbackURLs[0]) == "" {
		if err != nil {
			return nil, err
		}
		if resp == nil {
			return nil, fmt.Errorf("PP video content request returned no response")
		}
		return resp, nil
	}
	if err == nil && resp != nil && resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}

	// OPONE documents the authenticated /content endpoint as the canonical
	// download path. A stored provider URL is only a fallback for an unavailable
	// or expired OPONE content endpoint, never the primary request.
	for _, providerProxy := range ppVideoDeliveryProxies(proxyURL) {
		providerResp, providerErr := s.forwardPPVideoExternalContent(ctx, account, providerProxy, fallbackURLs[0], rangeHeader, ifRangeHeader)
		if providerErr == nil && providerResp != nil && providerResp.StatusCode >= http.StatusOK && providerResp.StatusCode < http.StatusMultipleChoices {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			return providerResp, nil
		}
		if providerResp != nil && providerResp.Body != nil {
			_ = providerResp.Body.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, fmt.Errorf("PP video content request returned no response")
	}
	return resp, nil
}

func ppVideoDeliveryProxies(configured string) []string {
	if configured != "" {
		return []string{configured, ""}
	}
	return []string{""}
}

func (s *OpenAIGatewayService) forwardPPVideoExternalContent(ctx context.Context, account *Account, proxyURL, rawURL, rangeHeader, ifRangeHeader string) (*http.Response, error) {
	contentURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || contentURL == nil || contentURL.Hostname() == "" || contentURL.User != nil {
		return nil, fmt.Errorf("invalid PP video provider URL")
	}
	switch strings.ToLower(contentURL.Scheme) {
	case "http", "https":
	default:
		return nil, fmt.Errorf("invalid PP video provider URL scheme")
	}
	if isBlockedHostname(contentURL.Hostname()) {
		return nil, fmt.Errorf("unsafe PP video provider URL")
	}
	if ip := net.ParseIP(contentURL.Hostname()); ip != nil && (!ip.IsGlobalUnicast() || isPrivateIP(ip)) {
		return nil, fmt.Errorf("unsafe PP video provider URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, contentURL.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "video/*,application/octet-stream;q=0.9")
	req.Header.Set("Accept-Encoding", "identity")
	if rangeHeader = strings.TrimSpace(rangeHeader); rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
		if ifRangeHeader = strings.TrimSpace(ifRangeHeader); ifRangeHeader != "" {
			req.Header.Set("If-Range", ifRangeHeader)
		}
	}
	// Do not apply account headers here. The signed URL authorizes the download,
	// and provider credentials must never be forwarded to the storage host.
	return s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
}

// ForwardCTMOSeedanceContent is retained for existing callers.
func (s *OpenAIGatewayService) ForwardCTMOSeedanceContent(ctx context.Context, account *Account, taskID, rangeHeader string) (*http.Response, error) {
	return s.ForwardPPVideoContent(ctx, account, taskID, rangeHeader, "")
}

func (s *OpenAIGatewayService) ppVideoPixverseV6MediaURLReady(ctx context.Context, mediaURL string, proxyURL string, account *Account) (bool, error) {
	mediaURL = strings.TrimSpace(mediaURL)
	if mediaURL == "" {
		return false, nil
	}
	if _, err := url.ParseRequestURI(mediaURL); err != nil {
		return false, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return false, nil
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("Accept", "video/*,*/*;q=0.8")
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return false, err
	}
	if resp == nil {
		return false, nil
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices, nil
}

func (s *OpenAIGatewayService) prepareGuangyingAssets(ctx context.Context, baseURL, token, proxyURL string, account *Account, body []byte) ([]byte, error) {
	if !gjson.GetBytes(body, "assets").Exists() {
		return body, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil || payload == nil {
		return nil, fmt.Errorf("parse Guangying request body: %w", err)
	}
	rawAssets, ok := payload["assets"].([]any)
	if !ok {
		return nil, fmt.Errorf("Guangying assets must be an array")
	}
	assets := make([]any, 0, len(rawAssets))
	for index, value := range rawAssets {
		asset, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Guangying assets[%d] must be an object", index)
		}
		assetType := strings.ToLower(guangyingAssetString(asset, "type"))
		name := guangyingAssetString(asset, "name")
		fileID := guangyingAssetString(asset, "fileId")
		rawURL := guangyingAssetString(asset, "url")
		if fileID == "" {
			if rawURL == "" {
				return nil, fmt.Errorf("Guangying assets[%d] requires fileId or url", index)
			}
			var err error
			fileID, err = s.uploadGuangyingAsset(ctx, baseURL, token, proxyURL, account, assetType, rawURL)
			if err != nil {
				return nil, fmt.Errorf("upload Guangying assets[%d]: %w", index, err)
			}
		}
		assets = append(assets, map[string]any{
			"type":   assetType,
			"fileId": fileID,
			"name":   name,
		})
	}
	payload["assets"] = assets
	prepared, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal Guangying request body: %w", err)
	}
	return prepared, nil
}

func guangyingAssetString(asset map[string]any, key string) string {
	value, ok := asset[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

func (s *OpenAIGatewayService) uploadGuangyingAsset(ctx context.Context, baseURL, token, proxyURL string, account *Account, assetType, rawURL string) (string, error) {
	sourceURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !guangyingMediaURLAllowed(sourceURL) {
		return "", fmt.Errorf("reference URL must be a public HTTP or HTTPS URL")
	}
	downloadReq, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL.String(), nil)
	if err != nil {
		return "", err
	}
	downloadReq.Header.Set("Accept", guangyingAssetAcceptHeader(assetType))
	downloadResp, err := guangyingMediaDownloadClient.Do(downloadReq)
	if err != nil {
		return "", fmt.Errorf("download reference: %w", err)
	}
	if downloadResp == nil {
		return "", fmt.Errorf("download reference returned no response")
	}
	if downloadResp.StatusCode < http.StatusOK || downloadResp.StatusCode >= http.StatusMultipleChoices {
		_ = downloadResp.Body.Close()
		return "", fmt.Errorf("download reference returned HTTP %d", downloadResp.StatusCode)
	}

	filename := pathpkg.Base(sourceURL.Path)
	contentType, limit, err := guangyingAssetContentType(assetType, downloadResp.Header.Get("Content-Type"), filename)
	if err != nil {
		_ = downloadResp.Body.Close()
		return "", err
	}
	if downloadResp.ContentLength > limit {
		_ = downloadResp.Body.Close()
		return "", fmt.Errorf("reference exceeds %d bytes", limit)
	}
	if filename == "" || filename == "." || filename == "/" {
		filename = "reference" + guangyingExtensionForContentType(contentType)
	}

	pipeReader, pipeWriter := io.Pipe()
	multipartWriter := multipart.NewWriter(pipeWriter)
	streamErr := make(chan error, 1)
	go func() {
		defer func() { _ = downloadResp.Body.Close() }()
		writeErr := multipartWriter.WriteField("type", assetType)
		if writeErr == nil {
			var part io.Writer
			header := make(textproto.MIMEHeader)
			header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
			header.Set("Content-Type", contentType)
			part, writeErr = multipartWriter.CreatePart(header)
			if writeErr == nil {
				var copied int64
				copied, writeErr = io.Copy(part, io.LimitReader(downloadResp.Body, limit+1))
				if writeErr == nil && copied > limit {
					writeErr = fmt.Errorf("reference exceeds %d bytes", limit)
				}
			}
		}
		if closeErr := multipartWriter.Close(); writeErr == nil {
			writeErr = closeErr
		}
		_ = pipeWriter.CloseWithError(writeErr)
		streamErr <- writeErr
	}()

	uploadReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/media/uploads", pipeReader)
	if err != nil {
		_ = pipeReader.Close()
		return "", err
	}
	uploadReq.Header.Set("Authorization", "Bearer "+token)
	uploadReq.Header.Set("Accept", "application/json")
	uploadReq.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	account.ApplyHeaderOverrides(uploadReq.Header)
	uploadResp, requestErr := s.httpUpstream.Do(uploadReq, proxyURL, account.ID, account.Concurrency)
	_ = pipeReader.Close()
	copyErr := <-streamErr
	if requestErr != nil {
		return "", requestErr
	}
	if copyErr != nil {
		if uploadResp != nil && uploadResp.Body != nil {
			_ = uploadResp.Body.Close()
		}
		return "", copyErr
	}
	if uploadResp == nil {
		return "", fmt.Errorf("Guangying upload returned no response")
	}
	defer func() { _ = uploadResp.Body.Close() }()
	responseBody, err := ReadUpstreamResponseBody(uploadResp.Body, s.cfg, nil, openAITooLargeError)
	if err != nil {
		return "", err
	}
	if uploadResp.StatusCode < http.StatusOK || uploadResp.StatusCode >= http.StatusMultipleChoices {
		return "", &PPVideoUpstreamError{
			StatusCode:   uploadResp.StatusCode,
			ResponseBody: append([]byte(nil), responseBody...),
			err:          fmt.Errorf("Guangying upload returned HTTP %d", uploadResp.StatusCode),
		}
	}
	fileID := strings.TrimSpace(gjson.GetBytes(responseBody, "data.id").String())
	if fileID == "" {
		return "", fmt.Errorf("Guangying upload response missing data.id")
	}
	return fileID, nil
}

func guangyingMediaURLAllowed(value *url.URL) bool {
	if value == nil || (value.Scheme != "http" && value.Scheme != "https") || value.User != nil || isBlockedHostname(value.Hostname()) {
		return false
	}
	if ip := net.ParseIP(value.Hostname()); ip != nil {
		return ip.IsGlobalUnicast() && !isPrivateIP(ip)
	}
	return true
}

func guangyingAssetAcceptHeader(assetType string) string {
	switch assetType {
	case "image":
		return "image/jpeg,image/png,image/webp"
	case "video":
		return "video/mp4,video/webm"
	case "audio":
		return "audio/mpeg,audio/wav,audio/mp4"
	default:
		return "application/octet-stream"
	}
}

func guangyingAssetContentType(assetType, rawContentType, filename string) (string, int64, error) {
	contentType, _, _ := mime.ParseMediaType(rawContentType)
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if contentType == "" || contentType == "application/octet-stream" {
		extension := strings.ToLower(pathpkg.Ext(filename))
		if assetType == "audio" && (extension == ".mp4" || extension == ".m4a") {
			contentType = "audio/mp4"
		} else {
			contentType = guangyingContentTypeForExtension(extension)
		}
	}
	allowed := false
	switch assetType {
	case "image":
		allowed = contentType == "image/jpeg" || contentType == "image/png" || contentType == "image/webp"
		if allowed {
			return contentType, guangyingImageUploadLimit, nil
		}
	case "video":
		allowed = contentType == "video/mp4" || contentType == "video/webm"
	case "audio":
		allowed = contentType == "audio/mpeg" || contentType == "audio/wav" || contentType == "audio/x-wav" || contentType == "audio/mp4"
	}
	if !allowed {
		return "", 0, fmt.Errorf("unsupported %s content type %q", assetType, contentType)
	}
	return contentType, guangyingMediaUploadLimit, nil
}

func guangyingContentTypeForExtension(extension string) string {
	switch strings.ToLower(strings.TrimSpace(extension)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".mp4", ".m4a":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	default:
		return ""
	}
}

func guangyingExtensionForContentType(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "video/mp4", "audio/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	default:
		return ""
	}
}

func (s *OpenAIGatewayService) prepareByteDancePrivateImageAssets(ctx context.Context, baseURL, token, proxyURL string, account *Account, body []byte) ([]byte, error) {
	imageURLs := ppVideoByteDancePublicImageURLPaths(body)
	if len(imageURLs) == 0 {
		return body, nil
	}
	upstreamModel := byteDanceUpstreamModel(PPVideoModelFromBody(body))
	if upstreamModel == "" {
		upstreamModel = ByteDanceVideoDefaultModel
	}
	groupID, err := s.ensureByteDanceAIGCAssetGroup(ctx, baseURL, token, proxyURL, account, upstreamModel)
	if isByteDanceAssetGroupProviderUnavailable(err) {
		groupID, err = s.recreateByteDanceAIGCAssetGroup(ctx, baseURL, token, proxyURL, account, upstreamModel, "")
	}
	if err != nil {
		return nil, err
	}
	rewritten := body
	for _, item := range imageURLs {
		assetID, err := s.ensureByteDanceImageAsset(ctx, baseURL, token, proxyURL, account, groupID, item.url)
		if isByteDanceAssetGroupProviderUnavailable(err) {
			groupID, err = s.recreateByteDanceAIGCAssetGroup(ctx, baseURL, token, proxyURL, account, upstreamModel, groupID)
			if err == nil {
				assetID, err = s.ensureByteDanceImageAsset(ctx, baseURL, token, proxyURL, account, groupID, item.url)
			}
		}
		if err != nil {
			return nil, err
		}
		rewritten, err = sjson.SetBytes(rewritten, item.path, "asset://"+assetID)
		if err != nil {
			return nil, err
		}
	}
	return rewritten, nil
}

type ppVideoByteDanceImageURLPath struct {
	path string
	url  string
}

func ppVideoByteDancePublicImageURLPaths(body []byte) []ppVideoByteDanceImageURLPath {
	content := gjson.GetBytes(body, "input.content")
	if !content.Exists() || !content.IsArray() {
		return nil
	}
	var result []ppVideoByteDanceImageURLPath
	for index, item := range content.Array() {
		if strings.TrimSpace(item.Get("type").String()) != "image_url" {
			continue
		}
		if strings.TrimSpace(item.Get("role").String()) != "reference_image" {
			continue
		}
		rawURL := strings.TrimSpace(item.Get("image_url.url").String())
		lowerURL := strings.ToLower(rawURL)
		if rawURL == "" || strings.HasPrefix(lowerURL, "asset://") || strings.HasPrefix(lowerURL, "data:") {
			continue
		}
		if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") {
			result = append(result, ppVideoByteDanceImageURLPath{
				path: fmt.Sprintf("input.content.%d.image_url.url", index),
				url:  rawURL,
			})
		}
	}
	return result
}

const ppVideoByteDanceSeedance20AssetGroupName = "seedance-2.0-i2v"
const ppVideoByteDanceAssetStatusPolls = 30
const ppVideoByteDanceAssetStatusPollInterval = 2 * time.Second

func (s *OpenAIGatewayService) ensureByteDanceAIGCAssetGroup(ctx context.Context, baseURL, token, proxyURL string, account *Account, model string) (string, error) {
	cacheKey := byteDanceAssetGroupCacheKey(account, model)
	if cached, ok := s.byteDanceAssetGroupOverrides.Load(cacheKey); ok {
		if groupID, _ := cached.(string); strings.TrimSpace(groupID) != "" {
			return groupID, nil
		}
	}
	groupName := ppVideoByteDanceAssetGroupName(model)
	listBody := []byte(fmt.Sprintf(`{"filter":{"group_type":"AIGC","name":%q},"page_number":1,"page_size":100,"sort_by":"UpdateTime","sort_order":"Desc"}`, groupName))
	respBody, err := s.doByteDanceAssetRequest(ctx, baseURL, token, proxyURL, account, "/v1/volce-asset/groups/list", listBody)
	if err != nil {
		return "", err
	}
	for _, item := range gjson.GetBytes(respBody, "items").Array() {
		if strings.TrimSpace(item.Get("name").String()) == groupName {
			if id := strings.TrimSpace(item.Get("id").String()); id != "" {
				return id, nil
			}
		}
	}
	return s.createByteDanceAIGCAssetGroup(ctx, baseURL, token, proxyURL, account, groupName, model)
}

func (s *OpenAIGatewayService) recreateByteDanceAIGCAssetGroup(ctx context.Context, baseURL, token, proxyURL string, account *Account, model, staleGroupID string) (string, error) {
	cacheKey := byteDanceAssetGroupCacheKey(account, model)
	lockValue, _ := s.byteDanceAssetGroupRecoveryLocks.LoadOrStore(cacheKey, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	if cached, ok := s.byteDanceAssetGroupOverrides.Load(cacheKey); ok {
		if groupID, _ := cached.(string); strings.TrimSpace(groupID) != "" && groupID != staleGroupID {
			return groupID, nil
		}
	}
	groupID, err := s.createByteDanceAIGCAssetGroup(ctx, baseURL, token, proxyURL, account, ppVideoByteDanceAssetGroupName(model), model)
	if err != nil {
		return "", err
	}
	s.byteDanceAssetGroupOverrides.Store(cacheKey, groupID)
	return groupID, nil
}

func (s *OpenAIGatewayService) createByteDanceAIGCAssetGroup(ctx context.Context, baseURL, token, proxyURL string, account *Account, groupName, model string) (string, error) {
	createBody, err := json.Marshal(map[string]any{
		"name":       groupName,
		"group_type": "AIGC",
		"model":      model,
	})
	if err != nil {
		return "", err
	}
	respBody, err := s.doByteDanceAssetRequest(ctx, baseURL, token, proxyURL, account, "/v1/volce-asset/groups/create", createBody)
	if err != nil {
		return "", err
	}
	if id := strings.TrimSpace(gjson.GetBytes(respBody, "id").String()); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("ByteDance asset group response missing id")
}

func byteDanceAssetGroupCacheKey(account *Account, model string) string {
	var accountID int64
	if account != nil {
		accountID = account.ID
	}
	return fmt.Sprintf("%d:%s", accountID, strings.ToLower(strings.TrimSpace(model)))
}

func isByteDanceAssetGroupProviderUnavailable(err error) bool {
	var upstreamErr *PPVideoUpstreamError
	if !errors.As(err, &upstreamErr) || upstreamErr.StatusCode < http.StatusBadRequest || upstreamErr.StatusCode >= http.StatusInternalServerError {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(ExtractUpstreamErrorMessage(upstreamErr.ResponseBody)))
	return strings.Contains(message, "asset group provider unavailable")
}

func ppVideoByteDanceAssetGroupName(model string) string {
	if strings.EqualFold(strings.TrimSpace(model), ByteDanceVideoDefaultModel) {
		return ppVideoByteDanceSeedance20AssetGroupName
	}
	return "sub2api-private-portrait-assets"
}

func (s *OpenAIGatewayService) ensureByteDanceImageAsset(ctx context.Context, baseURL, token, proxyURL string, account *Account, groupID, imageURL string) (string, error) {
	assetName := ppVideoByteDanceAssetName(imageURL)
	if assetID, err := s.findActiveByteDanceImageAsset(ctx, baseURL, token, proxyURL, account, groupID, assetName, imageURL); err != nil {
		return "", err
	} else if assetID != "" {
		return assetID, nil
	}
	return s.createByteDanceImageAsset(ctx, baseURL, token, proxyURL, account, groupID, assetName, imageURL)
}

func (s *OpenAIGatewayService) findActiveByteDanceImageAsset(ctx context.Context, baseURL, token, proxyURL string, account *Account, groupID, assetName, imageURL string) (string, error) {
	listPayload, _ := json.Marshal(map[string]any{
		"filter": map[string]any{
			"group_ids":  []string{groupID},
			"group_type": "AIGC",
			"statuses":   []string{"Active"},
			"name":       assetName,
		},
		"page_number": 1,
		"page_size":   100,
		"sort_by":     "UpdateTime",
		"sort_order":  "Desc",
	})
	respBody, err := s.doByteDanceAssetRequest(ctx, baseURL, token, proxyURL, account, "/v1/volce-asset/assets/list", listPayload)
	if err != nil {
		return "", err
	}
	for _, item := range gjson.GetBytes(respBody, "items").Array() {
		if strings.TrimSpace(item.Get("name").String()) != assetName {
			continue
		}
		if strings.TrimSpace(item.Get("url").String()) != imageURL {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(item.Get("asset_type").String()), "Image") {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(item.Get("status").String()), "Active") {
			continue
		}
		if id := strings.TrimSpace(item.Get("id").String()); id != "" {
			return id, nil
		}
	}
	return "", nil
}

func (s *OpenAIGatewayService) createByteDanceImageAsset(ctx context.Context, baseURL, token, proxyURL string, account *Account, groupID, assetName, imageURL string) (string, error) {
	createPayload, _ := json.Marshal(map[string]any{
		"group_id":   groupID,
		"url":        imageURL,
		"name":       assetName,
		"asset_type": "Image",
	})
	respBody, err := s.doByteDanceAssetRequest(ctx, baseURL, token, proxyURL, account, "/v1/volce-asset/assets/create", createPayload)
	if err != nil {
		return "", err
	}
	assetID := strings.TrimSpace(gjson.GetBytes(respBody, "id").String())
	if assetID == "" {
		return "", fmt.Errorf("ByteDance asset create response missing id")
	}
	for attempt := 0; attempt < ppVideoByteDanceAssetStatusPolls; attempt++ {
		status, statusErr := s.getByteDanceImageAssetStatus(ctx, baseURL, token, proxyURL, account, assetID)
		if statusErr != nil {
			return "", statusErr
		}
		switch strings.ToLower(status) {
		case "active":
			return assetID, nil
		case "failed":
			return "", fmt.Errorf("ByteDance image asset %s failed processing", assetID)
		}
		if attempt < ppVideoByteDanceAssetStatusPolls-1 {
			timer := time.NewTimer(ppVideoByteDanceAssetStatusPollInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}
	return "", fmt.Errorf("ByteDance image asset %s is not active yet", assetID)
}

func ppVideoByteDanceAssetName(imageURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(imageURL)))
	return "sub2api-image-" + hex.EncodeToString(sum[:])[:16]
}

func (s *OpenAIGatewayService) getByteDanceImageAssetStatus(ctx context.Context, baseURL, token, proxyURL string, account *Account, assetID string) (string, error) {
	getPayload, _ := json.Marshal(map[string]any{"id": assetID})
	respBody, err := s.doByteDanceAssetRequest(ctx, baseURL, token, proxyURL, account, "/v1/volce-asset/assets/get", getPayload)
	if err != nil {
		return "", err
	}
	status := strings.TrimSpace(gjson.GetBytes(respBody, "status").String())
	if status == "" {
		return "", fmt.Errorf("ByteDance asset get response missing status")
	}
	return status, nil
}

func (s *OpenAIGatewayService) doByteDanceAssetRequest(ctx context.Context, baseURL, token, proxyURL string, account *Account, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	account.ApplyHeaderOverrides(req.Header)
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, fmt.Errorf("ByteDance asset request returned no response")
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := ReadUpstreamResponseBody(resp.Body, s.cfg, nil, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, &PPVideoUpstreamError{
			StatusCode:   resp.StatusCode,
			ResponseBody: append([]byte(nil), respBody...),
			err:          fmt.Errorf("ByteDance asset request %s returned HTTP %d", path, resp.StatusCode),
		}
	}
	return respBody, nil
}

func (s *OpenAIGatewayService) WritePPVideoForwardResult(c *gin.Context, result *OpenAIForwardResult) {
	if c == nil || result == nil {
		return
	}
	status := result.ResponseStatusCode
	if status == 0 {
		status = http.StatusOK
	}
	contentType := result.ResponseContentType
	if contentType == "" {
		contentType = "application/json"
	}
	headers := result.ResponseHeaders.Clone()
	if headers == nil {
		headers = make(http.Header)
	}
	if headers.Get("Content-Type") == "" {
		headers.Set("Content-Type", contentType)
	}
	writeGrokMediaResponse(c, &http.Response{StatusCode: status, Header: headers}, result.ResponseBody, s.responseHeaderFilter)
}

func (s *OpenAIGatewayService) SelectPPVideoAccount(ctx context.Context, groupID *int64, platform string, requestedModel string) (*AccountSelectionResult, error) {
	return s.selectPPVideoAccount(ctx, groupID, platform, func(account *Account) bool {
		return isPPVideoAccountEligibleForModel(account, requestedModel)
	})
}

func (s *OpenAIGatewayService) SelectPPVideoAccountForRequest(ctx context.Context, groupID *int64, platform string, public PPVideoPublicRequest) (*AccountSelectionResult, error) {
	return s.selectPPVideoAccount(ctx, groupID, platform, func(account *Account) bool {
		return isPPVideoAccountEligibleForRequest(account, public)
	})
}

func (s *OpenAIGatewayService) selectPPVideoAccount(ctx context.Context, groupID *int64, platform string, eligible func(*Account) bool) (*AccountSelectionResult, error) {
	if s == nil || s.accountRepo == nil || !IsPPVideoPlatform(platform) {
		return nil, ErrNoAvailableAccounts
	}
	var (
		accounts []Account
		err      error
	)
	if groupID != nil {
		accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, *groupID, platform)
	} else {
		accounts, err = s.accountRepo.ListSchedulableByPlatform(ctx, platform)
	}
	if err != nil {
		return nil, err
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i].Priority != accounts[j].Priority {
			return accounts[i].Priority < accounts[j].Priority
		}
		return accounts[i].ID < accounts[j].ID
	})
	for i := range accounts {
		account := accounts[i]
		if eligible == nil || !eligible(&account) {
			continue
		}
		slot, acquireErr := s.tryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if acquireErr != nil || slot == nil || !slot.Acquired {
			continue
		}
		return &AccountSelectionResult{Account: &account, Acquired: true, ReleaseFunc: slot.ReleaseFunc}, nil
	}
	return nil, ErrNoAvailableAccounts
}

func isPPVideoAccountEligibleForModel(account *Account, requestedModel string) bool {
	if account == nil {
		return false
	}
	requestedModel = strings.TrimSpace(requestedModel)
	if account.Platform == Platform88APIVideo {
		_, ok := account.GetModelMapping()[requestedModel]
		return requestedModel != "" && ok
	}
	if requestedModel == "" {
		return true
	}
	if ppVideoModelKnownForeignToPlatform(account.Platform, requestedModel) {
		return false
	}
	if account.Platform == PlatformByteDance && ppVideoByteDanceModelAllowed(requestedModel) {
		return true
	}
	if account.Platform == PlatformWan3 && ppVideoWan30ModelAllowed(requestedModel) {
		return true
	}
	if account.Platform == PlatformMiniMaxH3 && ppVideoMiniMaxH3ModelAllowedForAccount(requestedModel, account) {
		return true
	}
	if account.Platform == PlatformMiniMaxH3CompShare {
		return compShareVideoModelAllowed(requestedModel)
	}
	if account.Platform == PlatformPixverseV6 && ppVideoPixverseV6ModelAllowed(requestedModel) {
		return true
	}
	if account.Platform == PlatformGrokImagineVideo && ppVideoGrokImagineVideoModelAllowed(requestedModel) {
		return true
	}
	if account.Platform == PlatformKuaishou && ppVideoKuaishouModelAllowed(requestedModel) {
		return true
	}
	if account.IsModelSupported(requestedModel) {
		return true
	}
	for _, mappedModel := range account.GetModelMapping() {
		if strings.EqualFold(strings.TrimSpace(mappedModel), requestedModel) {
			return true
		}
	}
	return false
}

func isPPVideoAccountEligibleForRequest(account *Account, public PPVideoPublicRequest) bool {
	if account == nil {
		return false
	}
	if isPPVideoAccountEligibleForModel(account, public.Model) {
		return true
	}
	return isPPVideoAccountEligibleForModel(
		account,
		ppVideoUpstreamModelForAccount(account.Platform, public, account),
	)
}

func (s *OpenAIGatewayService) SelectPPVideoTaskAccountForStatus(ctx context.Context, accountID int64, platform string) (*AccountSelectionResult, error) {
	if s == nil || s.accountRepo == nil || accountID <= 0 || !IsPPVideoPlatform(platform) {
		return nil, ErrNoAvailableAccounts
	}
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil || account == nil || account.Platform != platform {
		return nil, ErrNoAvailableAccounts
	}
	slot, err := s.tryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
	if err != nil || slot == nil || !slot.Acquired {
		return nil, ErrNoAvailableAccounts
	}
	return &AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: slot.ReleaseFunc}, nil
}

func normalizePPVideoBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("PP video base URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid PP video base URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("PP video base URL must use http or https")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if strings.HasSuffix(parsed.Path, "/v1") {
		parsed.Path = strings.TrimSuffix(parsed.Path, "/v1")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func PPVideoModelFromBody(body []byte) string {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return ""
	}
	for _, path := range []string{"model", "model_name", "data.model", "parameters.model"} {
		if value := strings.TrimSpace(gjson.GetBytes(body, path).String()); value != "" {
			return value
		}
	}
	return ""
}
