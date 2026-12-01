package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

var (
	ErrPPVideoBillingHoldFailed       = infraerrors.New(502, "PP_VIDEO_BILLING_HOLD_FAILED", "PP video balance hold failed")
	ErrPPVideoSettlementBillingFailed = infraerrors.New(502, "PP_VIDEO_SETTLEMENT_BILLING_FAILED", "PP video settlement billing failed")
	ErrPPVideoInsufficientBalance     = infraerrors.New(402, "PP_VIDEO_INSUFFICIENT_BALANCE", "insufficient balance for PP video generation")
)

type PPVideoBillingQuote struct {
	Formula           string
	Units             float64
	UnitPrice         float64
	FallbackUnitPrice float64
	Cost              float64
}

const byteDanceSeedance25BillingMultiplier = 3.0

func (s *OpenAIGatewayService) calculateCTMOSeedanceCost(
	ctx context.Context,
	meta PPVideoBillingMetadata,
	key *APIKey,
) (PPVideoBillingQuote, error) {
	// A Seedance aggregate group prices every line under the line's public name, on the
	// group's own platform. The request itself is handled (and metered) as a request of the
	// line's platform, so meta.Platform is that platform; a price estimate has no account and
	// carries the group's platform.
	isHub := key != nil && key.Group != nil && key.Group.Platform == PlatformSeedanceHub
	platformLabel := "CTMO Seedance"
	if isHub {
		platformLabel = "Seedance Hub"
	} else if meta.Platform == PlatformGuangying {
		platformLabel = "Guangying"
	} else if meta.Platform == PlatformOPONE {
		platformLabel = "OPONE"
	} else if meta.Platform == PlatformXingAPISeedance {
		platformLabel = "XingAPI Seedance"
	} else if meta.Platform == PlatformJijiuSeedance {
		platformLabel = "Jijiu Seedance"
	} else if meta.Platform == PlatformMiaowuSeedance {
		platformLabel = "Miaowu Seedance"
	} else if meta.Platform == PlatformPaisioSeedance {
		platformLabel = "Paisio Seedance"
	} else if meta.Platform == PlatformApophisSeedance {
		platformLabel = "Apophis Seedance"
	} else if meta.Platform == PlatformXSNSeedance {
		platformLabel = "XSN Seedance"
	} else if meta.Platform == PlatformFengyueSeedance {
		platformLabel = "Fengyue Seedance"
	} else if meta.Platform == PlatformHongpeiSeedance {
		platformLabel = "Hongpei Seedance"
	} else if meta.Platform == PlatformVshiSeedance {
		platformLabel = "VSHI Seedance"
	} else if meta.Platform == PlatformHuahuoSeedance {
		platformLabel = "HUAHUO Seedance"
	} else if meta.Platform == PlatformZexiSeedance {
		platformLabel = "Zexi Seedance"
	} else if meta.Platform == PlatformXMSeedance {
		platformLabel = "XM Seedance"
	} else if meta.Platform == PlatformNaiwaSeedance {
		platformLabel = "Naiwa Seedance"
	} else if meta.Platform == PlatformV6KSeedance {
		platformLabel = "V6K Seedance"
	} else if meta.Platform == PlatformFoxSeedance {
		platformLabel = "Fox Seedance"
	} else if meta.Platform == PlatformShuikuleSeedance {
		platformLabel = "Shuikule Seedance"
	} else if meta.Platform == PlatformJYYSeedance {
		platformLabel = "JYY Seedance"
	} else if meta.Platform == PlatformEvenSeedance {
		platformLabel = "Even Seedance"
	} else if meta.Platform == PlatformDramaSeedance {
		platformLabel = "Drama Seedance"
	} else if meta.Platform == PlatformMaiTokenSeedance {
		platformLabel = "Mai Token Seedance"
	} else if meta.Platform == PlatformKyyWan {
		platformLabel = "Kyy Wan"
	}
	missing := func(reason string) error {
		groupID := int64(0)
		if key != nil && key.GroupID != nil {
			groupID = *key.GroupID
		}
		return fmt.Errorf("configure %s pricing for model %q in the group's channel (group_id=%d): %s", platformLabel, meta.Model, groupID, reason)
	}
	if s == nil || s.resolver == nil {
		return PPVideoBillingQuote{}, missing("pricing service is unavailable")
	}
	if key == nil || key.GroupID == nil {
		return PPVideoBillingQuote{}, missing("API key has no pricing group")
	}
	if meta.VideoCount <= 0 {
		return PPVideoBillingQuote{}, missing("video count must be positive")
	}

	pricingPlatform := meta.Platform
	pricingModel := strings.TrimSpace(meta.Model)
	var hubLegacyNames []string
	if isHub {
		// The prepared request carries the platform's own (or upstream) name of the model;
		// the price is configured under the line's public name.
		line, ok := SeedanceHubLineByName(pricingModel)
		// The platform that runs the request is the line's platform, except for a routed line:
		// the price of the line the client asked for applies whichever platform runs it.
		if !ok || (meta.Platform != PlatformSeedanceHub && line.Platform != meta.Platform && !meta.HubLineRouted) {
			return PPVideoBillingQuote{}, missing("the model is not a line of this group")
		}
		pricingPlatform = PlatformSeedanceHub
		pricingModel = line.Name
		hubLegacyNames = line.LegacyNames
	} else if meta.Platform == PlatformCTMOSeedance || meta.Platform == PlatformMaiTokenSeedance || meta.Platform == PlatformJijiuSeedance || meta.Platform == PlatformHongpeiSeedance || meta.Platform == PlatformVshiSeedance || meta.Platform == PlatformHuahuoSeedance || meta.Platform == PlatformXMSeedance || meta.Platform == PlatformNaiwaSeedance || meta.Platform == PlatformV6KSeedance || meta.Platform == PlatformFoxSeedance || meta.Platform == PlatformShuikuleSeedance || meta.Platform == PlatformJYYSeedance || meta.Platform == PlatformEvenSeedance || meta.Platform == PlatformDramaSeedance {
		// The prepared request carries the upstream name; prices are looked up under the
		// public name first, and the alias fallback below still finds upstream-name prices.
		pricingModel = PPVideoPublicModelName(meta.Platform, pricingModel)
	}
	resolved := s.resolver.Resolve(ctx, PricingInput{Model: pricingModel, GroupID: key.GroupID})
	p := resolved.channelPricing
	pricingMatchesExactly := func(candidate *ChannelModelPricing, model string) bool {
		if candidate == nil || candidate.Platform != pricingPlatform {
			return false
		}
		for _, configuredModel := range candidate.Models {
			if strings.EqualFold(strings.TrimSpace(configuredModel), strings.TrimSpace(model)) {
				return true
			}
		}
		return false
	}
	if !isHub && (meta.Platform == PlatformCTMOSeedance || meta.Platform == PlatformGuangying || meta.Platform == PlatformMaiTokenSeedance || meta.Platform == PlatformJijiuSeedance || meta.Platform == PlatformHongpeiSeedance || meta.Platform == PlatformVshiSeedance || meta.Platform == PlatformHuahuoSeedance || meta.Platform == PlatformXMSeedance || meta.Platform == PlatformNaiwaSeedance || meta.Platform == PlatformV6KSeedance || meta.Platform == PlatformFoxSeedance || meta.Platform == PlatformShuikuleSeedance || meta.Platform == PlatformJYYSeedance || meta.Platform == PlatformEvenSeedance || meta.Platform == PlatformDramaSeedance) && !pricingMatchesExactly(p, pricingModel) {
		for _, alias := range ppVideoPricingModelAliases(meta.Platform, pricingModel) {
			if strings.EqualFold(alias, pricingModel) {
				continue
			}
			candidate := s.resolver.Resolve(ctx, PricingInput{Model: alias, GroupID: key.GroupID}).channelPricing
			if pricingMatchesExactly(candidate, alias) {
				p = candidate
				pricingModel = alias
				break
			}
		}
	}
	if isHub && !pricingMatchesExactly(p, pricingModel) {
		// A line that was renamed keeps the price saved under its earlier name until the operator
		// saves it under the new one.
		for _, legacy := range hubLegacyNames {
			candidate := s.resolver.Resolve(ctx, PricingInput{Model: legacy, GroupID: key.GroupID}).channelPricing
			if pricingMatchesExactly(candidate, legacy) {
				p = candidate
				pricingModel = legacy
				break
			}
		}
	}
	if p == nil {
		return PPVideoBillingQuote{}, missing("no channel model price matched; check the active channel, group association, platform and model name")
	}
	if p.Platform != pricingPlatform {
		return PPVideoBillingQuote{}, missing("matched price belongs to another platform")
	}
	exact := false
	for _, model := range p.Models {
		if strings.EqualFold(strings.TrimSpace(model), pricingModel) {
			exact = true
			break
		}
	}
	if !exact {
		return PPVideoBillingQuote{}, missing("an exact model price is required; wildcard prices are not supported")
	}
	priceValue := ppVideoChannelPriceForMetadata(p, meta)
	if priceValue == nil || *priceValue < 0 || math.IsNaN(*priceValue) || math.IsInf(*priceValue, 0) {
		return PPVideoBillingQuote{}, missing("the model has no valid default price")
	}

	price := *priceValue
	count := float64(meta.VideoCount)
	switch p.BillingMode {
	case BillingModePerRequest:
		return PPVideoBillingQuote{
			Formula:   PPVideoBillingFormulaPerRequest,
			Units:     count,
			UnitPrice: price,
			Cost:      count * price,
		}, nil
	case BillingModeVideo:
		durationMs := meta.RequestedDurationMilliseconds
		if durationMs <= 0 {
			durationMs = int64(meta.RequestedDurationSeconds) * 1000
		}
		if durationMs <= 0 {
			return PPVideoBillingQuote{}, missing("requested duration must be positive for per-second billing")
		}
		if meta.Platform == PlatformOPONE && strings.EqualFold(meta.Model, "seedance-2.5-s5") {
			durationMs += meta.InputVideoDurationMilliseconds
		}
		units := float64(durationMs) / 1000 * count
		return PPVideoBillingQuote{
			Formula:   PPVideoBillingFormulaPerSecond,
			Units:     units,
			UnitPrice: price,
			Cost:      units * price,
		}, nil
	default:
		return PPVideoBillingQuote{}, missing("billing mode must be per_request or video")
	}
}

func ppVideoChannelPriceForMetadata(pricing *ChannelModelPricing, meta PPVideoBillingMetadata) *float64 {
	if pricing == nil {
		return nil
	}
	// Models with a choice of resolution are priced per resolution tier (labels 480p / 720p /
	// 1080p); a model without a matching tier uses the default price. Lines of the Seedance
	// aggregate group are priced the same way.
	if meta.Platform == PlatformOPONE || meta.Platform == PlatformKyyWan || meta.Platform == PlatformMaiTokenSeedance || meta.Platform == PlatformJijiuSeedance || meta.Platform == PlatformMiaowuSeedance || meta.Platform == PlatformPaisioSeedance || meta.Platform == PlatformApophisSeedance || meta.Platform == PlatformXSNSeedance || meta.Platform == PlatformFengyueSeedance || meta.Platform == PlatformHongpeiSeedance || meta.Platform == PlatformVshiSeedance || meta.Platform == PlatformHuahuoSeedance || meta.Platform == PlatformZexiSeedance || meta.Platform == PlatformXMSeedance || meta.Platform == PlatformNaiwaSeedance || meta.Platform == PlatformV6KSeedance || meta.Platform == PlatformFoxSeedance || meta.Platform == PlatformShuikuleSeedance || meta.Platform == PlatformJYYSeedance || meta.Platform == PlatformEvenSeedance || meta.Platform == PlatformDramaSeedance || pricing.Platform == PlatformSeedanceHub {
		if tier := pricing.GetTierByLabel(meta.VideoResolution); tier != nil {
			return tier.PerRequestPrice
		}
	}
	return pricing.PerRequestPrice
}

func (s *OpenAIGatewayService) calculatePPVideoGroupVideoCost(
	meta PPVideoBillingMetadata,
	apiKey *APIKey,
) (PPVideoBillingQuote, error) {
	billingService := (*BillingService)(nil)
	if s != nil {
		billingService = s.billingService
	}
	if billingService == nil {
		billingService = NewBillingService(nil, nil)
	}

	durationMs := meta.RequestedDurationMilliseconds
	if durationMs <= 0 {
		durationMs = int64(meta.RequestedDurationSeconds) * 1000
	}
	if durationMs <= 0 || meta.VideoCount <= 0 {
		return PPVideoBillingQuote{}, fmt.Errorf("PP video duration and count must be positive")
	}

	resolution := ppVideoGroupBillingResolution(meta)
	groupConfig := videoPriceConfigFromAPIKey(apiKey)
	unitPrice := billingService.getVideoUnitPrice(meta.Model, resolution, groupConfig)
	fallbackUnitPrice := 0.0
	if meta.Platform == PlatformMiniMaxH3CompShare {
		var err error
		unitPrice, fallbackUnitPrice, err = compShareVideoPrices(meta.VideoResolution, apiKey)
		if err != nil {
			return PPVideoBillingQuote{}, err
		}
	}
	if meta.Platform == PlatformByteDance && byteDanceIsSeedance25Model(meta.Model) {
		unitPrice *= byteDanceSeedance25BillingMultiplier
	}
	units := float64(durationMs) / 1000 * float64(meta.VideoCount)
	return PPVideoBillingQuote{
		Formula:           PPVideoBillingFormulaPerSecond,
		Units:             units,
		UnitPrice:         unitPrice,
		FallbackUnitPrice: fallbackUnitPrice,
		Cost:              units * unitPrice,
	}, nil
}

func ppVideoGroupBillingResolution(meta PPVideoBillingMetadata) string {
	rawResolution := strings.ToLower(strings.TrimSpace(meta.VideoResolution))
	resolution := normalizePPVideoResolution(rawResolution)
	if meta.Platform == PlatformSeedance && rawResolution == "4k" {
		resolution = VideoBillingResolution1080P
	}
	if meta.Platform == PlatformPixverseV6 {
		resolution = pixverseV6BillingResolution(rawResolution)
	}
	if meta.Platform == PlatformKling {
		switch strings.ToLower(strings.TrimSpace(meta.KlingMode)) {
		case "", "std", "2x":
			resolution = VideoBillingResolution720P
		case "pro", "2x_pro", "2x-pro":
			resolution = VideoBillingResolution1080P
		case "4k":
			// The existing group rate card has no 4K tier. Use its highest
			// configured video tier instead of introducing a second PP-only rate card.
			resolution = VideoBillingResolution1080P
		}
	}
	if resolution == "" {
		resolution = SiteVideoDefaultResolution
	}
	return NormalizeVideoBillingResolutionOrDefault(resolution)
}

type PPVideoSettlementInput struct {
	Task               *PPVideoTask
	FinalStatus        string
	APIKey             *APIKey
	User               *User
	Account            *Account
	Subscription       *UserSubscription
	InboundEndpoint    string
	UpstreamEndpoint   string
	RequestPayloadHash string
	APIKeyService      APIKeyQuotaUpdater
	QuotaPlatform      string
}

func (s *OpenAIGatewayService) CalculatePPVideoCost(
	ctx context.Context,
	apiKey *APIKey,
	user *User,
	account *Account,
	meta PPVideoBillingMetadata,
) (*CostBreakdown, error) {
	if apiKey == nil || apiKey.Group == nil || account == nil {
		return nil, fmt.Errorf("PP video billing requires API key, group and account")
	}
	if meta.ValidationError != nil {
		return nil, meta.ValidationError
	}
	if meta.Platform == PlatformMiniMaxH3CompShare {
		if err := validateCompShareVideoDuration(meta.RequestedDurationMilliseconds); err != nil {
			return nil, err
		}
	}
	if meta.Platform == PlatformByteDance {
		maxDurationSeconds := byteDanceMaxDurationSeconds(meta.Model)
		if meta.RequestedDurationMilliseconds <= 0 ||
			meta.RequestedDurationMilliseconds%1000 != 0 ||
			meta.RequestedDurationMilliseconds < 4000 ||
			meta.RequestedDurationMilliseconds > int64(maxDurationSeconds)*1000 {
			return nil, fmt.Errorf("%s duration must be an integer number of seconds from 4 to %d", meta.Platform, maxDurationSeconds)
		}
	}
	if meta.Platform == PlatformMiniMaxH3 && !ppVideoIsMiniMaxHailuo23Model(meta.Model) {
		if meta.RequestedDurationMilliseconds <= 0 ||
			meta.RequestedDurationMilliseconds%1000 != 0 ||
			meta.RequestedDurationMilliseconds < 4000 ||
			meta.RequestedDurationMilliseconds > 15000 {
			return nil, fmt.Errorf("%s duration must be an integer number of seconds from 4 to 15", meta.Platform)
		}
	}
	if meta.Platform == PlatformMiniMaxH3 && ppVideoIsMiniMaxHailuo23Model(meta.Model) {
		if meta.RequestedDurationMilliseconds != 6000 && meta.RequestedDurationMilliseconds != 10000 {
			return nil, fmt.Errorf("MiniMax-Hailuo-2.3 duration must be 6 or 10 seconds")
		}
	}
	if meta.Platform == PlatformPixverseV6 &&
		(meta.RequestedDurationMilliseconds <= 0 ||
			meta.RequestedDurationMilliseconds%1000 != 0 ||
			meta.RequestedDurationMilliseconds < 1000 ||
			meta.RequestedDurationMilliseconds > 15000) {
		return nil, fmt.Errorf("%s duration must be an integer number of seconds from 1 to 15", meta.Platform)
	}
	if meta.Platform == PlatformGrokImagineVideo &&
		(meta.RequestedDurationMilliseconds <= 0 ||
			meta.RequestedDurationMilliseconds%1000 != 0 ||
			meta.RequestedDurationMilliseconds < 1000 ||
			meta.RequestedDurationMilliseconds > 15000) {
		return nil, fmt.Errorf("%s duration must be an integer number of seconds from 1 to 15", meta.Platform)
	}
	if meta.Platform == PlatformKuaishou &&
		(meta.RequestedDurationMilliseconds <= 0 ||
			meta.RequestedDurationMilliseconds%1000 != 0 ||
			meta.RequestedDurationMilliseconds < 3000 ||
			meta.RequestedDurationMilliseconds > 15000) {
		return nil, fmt.Errorf("%s duration must be an integer number of seconds from 3 to 15", meta.Platform)
	}
	billingAPIKey := apiKey
	if s != nil {
		billingAPIKey = s.apiKeyWithFreshGroupMediaPricing(ctx, apiKey)
	}
	var quote PPVideoBillingQuote
	var err error
	if meta.Platform == Platform88APIVideo {
		quote, err = s.calculate88APIVideoCost(ctx, meta, billingAPIKey)
	} else if meta.Platform == PlatformCTMOSeedance || meta.Platform == PlatformKyyWan || meta.Platform == PlatformXingAPISeedance || meta.Platform == PlatformJijiuSeedance || meta.Platform == PlatformMiaowuSeedance || meta.Platform == PlatformPaisioSeedance || meta.Platform == PlatformApophisSeedance || meta.Platform == PlatformXSNSeedance || meta.Platform == PlatformFengyueSeedance || meta.Platform == PlatformHongpeiSeedance || meta.Platform == PlatformVshiSeedance || meta.Platform == PlatformHuahuoSeedance || meta.Platform == PlatformZexiSeedance || meta.Platform == PlatformXMSeedance || meta.Platform == PlatformNaiwaSeedance || meta.Platform == PlatformV6KSeedance || meta.Platform == PlatformFoxSeedance || meta.Platform == PlatformShuikuleSeedance || meta.Platform == PlatformJYYSeedance || meta.Platform == PlatformEvenSeedance || meta.Platform == PlatformDramaSeedance || meta.Platform == PlatformMaiTokenSeedance || meta.Platform == PlatformSeedanceHub || meta.Platform == PlatformGuangying || meta.Platform == PlatformOPONE {
		quote, err = s.calculateCTMOSeedanceCost(ctx, meta, billingAPIKey)
	} else if meta.Platform == PlatformMiniMaxH3CompShare {
		quote, err = s.calculateCompShareVideoCost(ctx, meta, billingAPIKey)
	} else {
		quote, err = s.calculatePPVideoGroupVideoCost(meta, billingAPIKey)
	}
	if err != nil {
		return nil, err
	}
	baseMultiplier := 1.0
	if s != nil && user != nil && apiKey.GroupID != nil {
		baseMultiplier = s.ResolveUserGroupRateMultiplier(ctx, user.ID, *apiKey.GroupID, apiKey.Group.RateMultiplier)
	} else if apiKey.Group.RateMultiplier > 0 {
		baseMultiplier = apiKey.Group.RateMultiplier
	}
	videoMultiplier := resolveVideoRateMultiplier(apiKey, baseMultiplier)
	return &CostBreakdown{
		TotalCost:                quote.Cost,
		OutputCost:               quote.Cost,
		ActualCost:               quote.Cost * videoMultiplier,
		BillingMode:              string(BillingModeVideo),
		BillingFormula:           quote.Formula,
		BillingUnits:             quote.Units,
		BillingUnitPrice:         quote.UnitPrice,
		BillingFallbackUnitPrice: quote.FallbackUnitPrice,
	}, nil
}

func (s *OpenAIGatewayService) ReservePPVideoBalanceHold(ctx context.Context, task *PPVideoTask, payloadHash string) error {
	if s == nil || s.usageBillingRepo == nil || task == nil || task.HoldAmount <= 0 {
		return nil
	}
	_, err := s.usageBillingRepo.ReserveBatchImageBalance(ctx, &BatchImageBalanceHoldCommand{
		RequestID:            task.HoldID,
		APIKeyID:             task.APIKeyID,
		UserID:               task.UserID,
		BillingSource:        task.BillingSource,
		OrganizationID:       task.BillingOrganizationID,
		OrganizationMemberID: task.BillingMemberUserID,
		BatchID:              task.LocalTaskID,
		HoldRequestID:        task.HoldID,
		HoldAmount:           task.HoldAmount,
		RequestPayloadHash:   strings.TrimSpace(payloadHash),
	})
	if err != nil {
		if errors.Is(err, ErrBatchImageInsufficientBalance) {
			return ErrPPVideoInsufficientBalance
		}
		return ErrPPVideoBillingHoldFailed.WithCause(err)
	}
	return nil
}

// ErrPPVideoHoldAlreadyReleased 表示这个任务的冻结已经释放过（钱已经退回用户），不能再扣款。
var ErrPPVideoHoldAlreadyReleased = errors.New("pp video hold was already released")

func (s *OpenAIGatewayService) CapturePPVideoBalanceHold(ctx context.Context, task *PPVideoTask, actualAmount float64, payloadHash string) error {
	if s == nil || s.usageBillingRepo == nil || task == nil || (task.HoldAmount <= 0 && actualAmount <= 0) {
		return nil
	}
	_, err := s.usageBillingRepo.CaptureBatchImageBalance(ctx, &BatchImageBalanceHoldCommand{
		RequestID:            task.CaptureID,
		APIKeyID:             task.APIKeyID,
		UserID:               task.UserID,
		BillingSource:        task.BillingSource,
		OrganizationID:       task.BillingOrganizationID,
		OrganizationMemberID: task.BillingMemberUserID,
		BatchID:              task.LocalTaskID,
		HoldRequestID:        task.HoldID,
		ReleaseRequestID:     task.ReleaseID,
		HoldAmount:           task.HoldAmount,
		ActualAmount:         actualAmount,
		RequestPayloadHash:   strings.TrimSpace(payloadHash),
	})
	if err != nil {
		if errors.Is(err, ErrBatchImageHoldAlreadyReleased) {
			return ErrPPVideoHoldAlreadyReleased
		}
		return ErrPPVideoSettlementBillingFailed.WithCause(err)
	}
	return nil
}

func (s *OpenAIGatewayService) ReleasePPVideoBalanceHold(ctx context.Context, task *PPVideoTask, payloadHash string) error {
	if s == nil || s.usageBillingRepo == nil || task == nil || task.HoldAmount <= 0 {
		return nil
	}
	_, err := s.usageBillingRepo.ReleaseBatchImageBalance(ctx, &BatchImageBalanceHoldCommand{
		RequestID:            task.ReleaseID,
		APIKeyID:             task.APIKeyID,
		UserID:               task.UserID,
		BillingSource:        task.BillingSource,
		OrganizationID:       task.BillingOrganizationID,
		OrganizationMemberID: task.BillingMemberUserID,
		BatchID:              task.LocalTaskID,
		HoldRequestID:        task.HoldID,
		HoldAmount:           task.HoldAmount,
		RequestPayloadHash:   strings.TrimSpace(payloadHash),
	})
	if errors.Is(err, ErrUsageBillingRequestConflict) {
		return nil
	}
	if err != nil {
		return ErrPPVideoSettlementBillingFailed.WithCause(err)
	}
	return nil
}

func (s *OpenAIGatewayService) SettlePPVideoTask(ctx context.Context, in *PPVideoSettlementInput) error {
	if in == nil || in.Task == nil {
		return ErrPPVideoTaskNotFound
	}
	finalStatus := NormalizePPVideoTaskStatus(in.FinalStatus)
	if finalStatus != PPVideoTaskStatusSucceeded && finalStatus != PPVideoTaskStatusFailed {
		return nil
	}
	if finalStatus == PPVideoTaskStatusSucceeded {
		if err := validatePPVideoSuccessfulSettlement(in); err != nil {
			return err
		}
	}
	repo, err := s.ppVideoTaskRepo()
	if err != nil {
		return err
	}
	task, claimed, err := repo.ClaimPPVideoTaskSettlement(ctx, ClaimPPVideoTaskSettlementParams{
		TaskID:      in.Task.TaskID,
		FinalStatus: finalStatus,
	})
	if err != nil {
		return err
	}
	if !claimed {
		// A previous worker may have completed the compare-and-set transition
		// and failed during the downstream accounting step. The polling query
		// intentionally returns settling rows so the idempotent capture/apply
		// operations can be retried.
		switch strings.TrimSpace(in.Task.BillingStatus) {
		case PPVideoBillingStatusSettling, PPVideoBillingStatusSettlingNone:
			task = in.Task
		default:
			return nil
		}
	}
	if task == nil {
		return nil
	}
	settlement := *in
	settlement.Task = task
	settlement.FinalStatus = NormalizePPVideoTaskStatus(task.Status)
	if settlement.FinalStatus == "" {
		settlement.FinalStatus = finalStatus
	}
	if settlement.FinalStatus != PPVideoTaskStatusSucceeded && settlement.FinalStatus != PPVideoTaskStatusFailed {
		return nil
	}
	if settlement.FinalStatus == PPVideoTaskStatusSucceeded {
		return s.captureAndRecordPPVideoTask(ctx, &settlement)
	}
	return s.releaseAndMarkPPVideoTask(ctx, &settlement)
}

func validatePPVideoSuccessfulSettlement(in *PPVideoSettlementInput) error {
	if in == nil || in.Task == nil {
		return ErrPPVideoTaskNotFound
	}
	hasFinalVideo := ppVideoResponseHasFinalVideo([]byte(in.Task.ResponseBody)) ||
		(in.Task.Platform == PlatformMaiTokenSeedance && strings.TrimSpace(in.Task.TaskID) != "")
	if !hasFinalVideo {
		return ErrPPVideoSettlementBillingFailed.WithCause(errors.New("PP video settlement missing final video URL"))
	}
	if in.Task.Platform == PlatformMaiTokenSeedance && in.Task.ProviderBillingSeconds <= 0 {
		return ErrPPVideoSettlementBillingFailed.WithCause(errors.New("Mai Token settlement missing provider billing seconds"))
	}
	if in.APIKey == nil || in.Account == nil {
		return ErrPPVideoSettlementBillingFailed.WithCause(errors.New("PP video settlement missing api key or account"))
	}
	if isPPVideoSubscriptionTask(in.Task) && in.Subscription == nil {
		return ErrPPVideoSettlementBillingFailed.WithCause(errors.New("PP video subscription settlement missing subscription"))
	}
	return nil
}

func (s *OpenAIGatewayService) captureAndRecordPPVideoTask(ctx context.Context, in *PPVideoSettlementInput) error {
	task := in.Task
	if task.BillingStatus == PPVideoBillingStatusCaptured || task.BillingStatus == PPVideoBillingStatusReleased {
		return nil
	}
	actualCost := ppVideoActualSettlementCost(task)
	isSubscription := isPPVideoSubscriptionTask(task)
	if !isSubscription && task.HoldAmount > 0 &&
		(task.BillingStatus == PPVideoBillingStatusHeld || task.BillingStatus == PPVideoBillingStatusSettling) {
		if err := s.CapturePPVideoBalanceHold(ctx, task, ppVideoBalanceCaptureAmount(task, actualCost), in.RequestPayloadHash); err != nil {
			if errors.Is(err, ErrPPVideoHoldAlreadyReleased) {
				return s.closePPVideoTaskReleasedBeforeSuccess(ctx, task)
			}
			return err
		}
	}
	if err := s.recordPPVideoUsage(ctx, in, actualCost, isSubscription); err != nil {
		return ErrPPVideoSettlementBillingFailed.WithCause(err)
	}
	repo, err := s.ppVideoTaskRepo()
	if err != nil {
		return err
	}
	_, err = repo.MarkPPVideoTaskSettled(ctx, MarkPPVideoTaskSettledParams{
		TaskID: task.TaskID, Status: PPVideoTaskStatusSucceeded,
		BillingStatus: PPVideoBillingStatusCaptured, ActualCost: actualCost,
	})
	return err
}

// closePPVideoTaskReleasedBeforeSuccess 收尾一个"先被释放、后来才成功"的任务。
// 这类任务的冻结在任务成功之前就已经退回用户（例如处理超时后被释放），这时再扣款会重复解冻同一笔金额，
// 从用户冻结池里拿走属于其他任务的钱。所以这里不再扣款、不记用量，只把任务标记为已结算（已释放），
// 让轮询器不再反复重试。视频已经交付但没有收费，这个损失在这里只留下一条日志，由运营决定是否追收。
func (s *OpenAIGatewayService) closePPVideoTaskReleasedBeforeSuccess(ctx context.Context, task *PPVideoTask) error {
	repo, err := s.ppVideoTaskRepo()
	if err != nil {
		return err
	}
	logger.L().Warn("pp_video.settle_skipped_hold_already_released",
		zap.String("local_task_id", task.LocalTaskID),
		zap.String("task_id", task.TaskID),
		zap.Int64("user_id", task.UserID),
		zap.String("platform", task.Platform),
		zap.Float64("hold_amount", task.HoldAmount),
	)
	_, err = repo.MarkPPVideoTaskSettled(ctx, MarkPPVideoTaskSettledParams{
		TaskID: task.TaskID, Status: PPVideoTaskStatusSucceeded,
		BillingStatus: PPVideoBillingStatusReleased,
	})
	return err
}

func (s *OpenAIGatewayService) releaseAndMarkPPVideoTask(ctx context.Context, in *PPVideoSettlementInput) error {
	task := in.Task
	if task.BillingStatus == PPVideoBillingStatusCaptured || task.BillingStatus == PPVideoBillingStatusReleased {
		return nil
	}
	if task.BillingStatus == PPVideoBillingStatusHeld || task.BillingStatus == PPVideoBillingStatusSettling {
		if err := s.ReleasePPVideoBalanceHold(ctx, task, in.RequestPayloadHash); err != nil {
			return err
		}
	}
	repo, err := s.ppVideoTaskRepo()
	if err != nil {
		return err
	}
	_, err = repo.MarkPPVideoTaskSettled(ctx, MarkPPVideoTaskSettledParams{
		TaskID: task.TaskID, Status: PPVideoTaskStatusFailed,
		BillingStatus: PPVideoBillingStatusReleased,
	})
	return err
}

func ppVideoActualSettlementCost(task *PPVideoTask) float64 {
	rawCost := ppVideoRawSettlementCost(task)
	if rawCost <= 0 {
		return 0
	}
	multiplier := 1.0
	if task != nil && task.EstimatedTotalCost > 0 && task.HoldAmount > 0 {
		multiplier = task.HoldAmount / task.EstimatedTotalCost
	}
	return rawCost * multiplier
}

func ppVideoRawSettlementCost(task *PPVideoTask) float64 {
	if task == nil {
		return 0
	}
	if task.Platform == PlatformMaiTokenSeedance {
		if task.ProviderBillingSeconds <= 0 || task.BillingUnitPrice <= 0 {
			return 0
		}
		return ppVideoTaskBillingUnits(task, task.ProviderBillingSeconds*1000) * task.BillingUnitPrice
	}
	if task.Platform == PlatformMiniMaxH3CompShare {
		durationMs := task.GeneratedVideoDurationMilliseconds
		if durationMs <= 0 {
			durationMs = task.RequestedVideoDurationMilliseconds
		}
		price := task.BillingUnitPrice
		if strings.EqualFold(task.VideoResolution, "768P") {
			price = task.BillingFallbackUnitPrice
		}
		return ppVideoTaskBillingUnits(task, durationMs) * price
	}
	if task.BillingFormula != "" && task.BillingUnitPrice > 0 {
		durationMs := task.GeneratedVideoDurationMilliseconds
		if durationMs <= 0 {
			durationMs = task.RequestedVideoDurationMilliseconds
		}
		units := ppVideoTaskBillingUnits(task, durationMs)
		rawCost := units * task.BillingUnitPrice
		if rawCost <= 0 {
			return 0
		}
		return rawCost
	}
	base := task.EstimatedTotalCost
	if base <= 0 {
		base = task.HoldAmount
	}
	if base <= 0 {
		return 0
	}
	requestedMs := task.RequestedVideoDurationMilliseconds
	if requestedMs <= 0 {
		requestedMs = int64(task.RequestedVideoDurationSeconds) * 1000
	}
	if task.GeneratedVideoDurationMilliseconds <= 0 || requestedMs <= 0 {
		return base
	}
	actual := base * float64(task.GeneratedVideoDurationMilliseconds) / float64(requestedMs)
	if actual < 0 {
		return 0
	}
	return actual
}

func ppVideoBalanceCaptureAmount(task *PPVideoTask, actualCost float64) float64 {
	if task == nil || actualCost <= 0 {
		return 0
	}
	if task.HoldAmount <= 0 {
		return 0
	}
	if task.HoldAmount > 0 && actualCost > task.HoldAmount {
		return task.HoldAmount
	}
	return actualCost
}

func ppVideoTaskBillingUnits(task *PPVideoTask, outputDurationMilliseconds int64) float64 {
	if task == nil || task.VideoCount <= 0 {
		return 0
	}
	count := float64(task.VideoCount)
	switch task.BillingFormula {
	case PPVideoBillingFormulaPerRequest:
		return count
	case PPVideoBillingFormulaPerSecond:
		if outputDurationMilliseconds <= 0 {
			return 0
		}
		if task.Platform == PlatformOPONE && strings.EqualFold(task.Model, "seedance-2.5-s5") {
			outputDurationMilliseconds += task.InputVideoDurationMilliseconds
		}
		return float64(outputDurationMilliseconds) / 1000 * count
	default:
		return 0
	}
}

func (s *OpenAIGatewayService) recordPPVideoUsage(
	ctx context.Context,
	in *PPVideoSettlementInput,
	actualCost float64,
	isSubscription bool,
) error {
	if s == nil || in == nil || in.Task == nil || in.APIKey == nil || in.Account == nil {
		return nil
	}
	task := in.Task
	totalCost := task.EstimatedTotalCost
	if totalCost <= 0 {
		totalCost = actualCost
	}
	outputCost := ppVideoRawSettlementCost(task)
	if outputCost <= 0 && task.Platform != PlatformMiniMaxH3CompShare {
		outputCost = totalCost
	}
	rateMultiplier := 1.0
	if outputCost > 0 {
		rateMultiplier = actualCost / outputCost
	}
	videoCount := task.VideoCount
	if videoCount <= 0 {
		videoCount = 1
	}
	resolution := normalizePPVideoResolution(task.VideoResolution)
	if task.Platform == PlatformMiniMaxH3CompShare || task.Platform == Platform88APIVideo {
		resolution = strings.ToLower(task.VideoResolution)
	}
	if resolution == "" {
		resolution = VideoBillingResolution720P
	}
	durationSeconds := task.RequestedVideoDurationSeconds
	if task.GeneratedVideoDurationMilliseconds > 0 {
		durationSeconds = int((task.GeneratedVideoDurationMilliseconds + 999) / 1000)
	}
	if durationSeconds <= 0 {
		durationSeconds = 1
	}
	billingType := BillingTypeBalance
	if isSubscription {
		billingType = BillingTypeSubscription
	}
	billingMode := string(BillingModeVideo)
	accountRateMultiplier := in.Account.BillingRateMultiplier()
	model := strings.TrimSpace(task.Model)
	if model == "" {
		model = task.Platform
	}
	usageLog := &UsageLog{
		UserID:                task.UserID,
		APIKeyID:              task.APIKeyID,
		AccountID:             task.AccountID,
		RequestID:             ppVideoUsageRequestID(task),
		Model:                 model,
		RequestedModel:        model,
		InboundEndpoint:       optionalTrimmedStringPtr(in.InboundEndpoint),
		UpstreamEndpoint:      optionalTrimmedStringPtr(in.UpstreamEndpoint),
		GroupID:               task.GroupID,
		VideoCount:            videoCount,
		VideoResolution:       &resolution,
		VideoDurationSeconds:  &durationSeconds,
		OutputCost:            outputCost,
		TotalCost:             outputCost,
		ActualCost:            actualCost,
		RateMultiplier:        rateMultiplier,
		AccountRateMultiplier: &accountRateMultiplier,
		BillingType:           billingType,
		RequestType:           RequestTypeSync,
		BillingMode:           &billingMode,
		CreatedAt:             time.Now().UTC(),
	}
	if outputCost <= 0 {
		usageLog.TotalCost = totalCost
	}
	if isSubscription && in.Subscription != nil {
		usageLog.SubscriptionID = &in.Subscription.ID
	}
	if err := s.applyPPVideoUsageAccounting(ctx, in, usageLog, usageLog.TotalCost, actualCost, accountRateMultiplier, isSubscription); err != nil {
		return err
	}
	if s.usageLogRepo != nil {
		writeUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.pp_video_billing")
	}
	return nil
}

func (s *OpenAIGatewayService) applyPPVideoUsageAccounting(
	ctx context.Context,
	in *PPVideoSettlementInput,
	usageLog *UsageLog,
	totalCost float64,
	actualCost float64,
	accountRateMultiplier float64,
	isSubscription bool,
) error {
	if s == nil || in == nil || in.Task == nil || in.APIKey == nil || in.Account == nil {
		return nil
	}
	repo := s.usageBillingRepo
	if repo == nil {
		return nil
	}
	user := in.User
	if user == nil {
		user = in.APIKey.User
	}
	if user == nil {
		user = &User{ID: in.Task.UserID}
	}
	cmd := &UsageBillingCommand{
		RequestID:          PPVideoAccountingRequestID(in.Task.LocalTaskID),
		APIKeyID:           in.APIKey.ID,
		UserID:             user.ID,
		AccountID:          in.Account.ID,
		AccountType:        in.Account.Type,
		Model:              usageLog.Model,
		BillingType:        usageLog.BillingType,
		MediaType:          string(BillingModeVideo),
		RequestPayloadHash: strings.TrimSpace(in.RequestPayloadHash),
	}
	if in.Task.BillingSource == APIKeyBillingSourceOrganization {
		cmd.OrganizationID = in.Task.BillingOrganizationID
		cmd.OrganizationMemberID = in.Task.BillingMemberUserID
	}
	if isSubscription && in.Subscription != nil {
		cmd.SubscriptionID = &in.Subscription.ID
		cmd.SubscriptionCost = actualCost
	}
	if !isSubscription && actualCost > 0 {
		capturedAmount := ppVideoBalanceCaptureAmount(in.Task, actualCost)
		if extraBalanceCost := actualCost - capturedAmount; extraBalanceCost > 0 {
			cmd.BalanceCost = extraBalanceCost
		}
	}
	if actualCost > 0 && in.APIKey.Quota > 0 && in.APIKeyService != nil {
		cmd.APIKeyQuotaCost = actualCost
	}
	if actualCost > 0 && in.APIKey.HasRateLimits() && in.APIKeyService != nil {
		cmd.APIKeyRateLimitCost = actualCost
	}
	if totalCost > 0 && in.Account.IsAPIKeyOrBedrock() && in.Account.HasAnyQuotaLimit() {
		cmd.AccountQuotaCost = totalCost * accountRateMultiplier
	}
	cmd.Normalize()
	billingCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	result, err := repo.Apply(billingCtx, cmd)
	if err != nil {
		return err
	}
	if result == nil || !result.Applied {
		if s.deferredService != nil {
			s.deferredService.ScheduleLastUsedUpdate(in.Account.ID)
		}
		return nil
	}
	if result.APIKeyQuotaExhausted {
		if invalidator, ok := in.APIKeyService.(apiKeyAuthCacheInvalidator); ok && in.APIKey.Key != "" {
			invalidator.InvalidateAuthCacheByKey(billingCtx, in.APIKey.Key)
		}
	}
	s.finalizePPVideoUsageAccounting(billingCtx, in, totalCost, actualCost, accountRateMultiplier, isSubscription, result)
	return nil
}

func (s *OpenAIGatewayService) finalizePPVideoUsageAccounting(
	ctx context.Context,
	in *PPVideoSettlementInput,
	totalCost float64,
	actualCost float64,
	accountRateMultiplier float64,
	isSubscription bool,
	result *UsageBillingApplyResult,
) {
	if s == nil || in == nil || in.Task == nil || in.APIKey == nil || in.Account == nil {
		return
	}
	deps := s.billingDeps()
	if deps == nil {
		return
	}
	if actualCost > 0 && isSubscription && deps.billingCacheService != nil && in.APIKey.GroupID != nil {
		userID := in.Task.UserID
		if in.User != nil {
			userID = in.User.ID
		}
		deps.billingCacheService.QueueUpdateSubscriptionUsage(userID, *in.APIKey.GroupID, actualCost)
	}
	if actualCost > 0 && in.APIKey.HasRateLimits() && deps.billingCacheService != nil {
		deps.billingCacheService.QueueUpdateAPIKeyRateLimitUsage(in.APIKey.ID, actualCost)
	}
	if s.deferredService != nil {
		s.deferredService.ScheduleLastUsedUpdate(in.Account.ID)
	}
	user := in.User
	if user == nil {
		user = in.APIKey.User
	}
	if user == nil {
		user = &User{ID: in.Task.UserID}
	}
	if !isSubscription && in.QuotaPlatform != "" && actualCost > 0 &&
		deps.billingCacheService != nil && deps.userPlatformQuotaRepo != nil &&
		deps.billingCacheService.HasUserPlatformQuotaLimit(ctx, user.ID, in.QuotaPlatform) {
		deps.billingCacheService.IncrementUserPlatformQuotaUsage(user.ID, in.QuotaPlatform, actualCost)
		if deps.cfg == nil || !deps.cfg.Database.UserPlatformQuotaFlusherEnabled {
			dbCtx, dbCancel := detachUpstreamContext(ctx)
			userID, platform, cost := user.ID, in.QuotaPlatform, actualCost
			go func() {
				defer dbCancel()
				if err := deps.userPlatformQuotaRepo.IncrementUsageWithReset(dbCtx, userID, platform, cost, time.Now().UTC()); err != nil {
					userPlatformQuotaDBIncrErrorTotal.Add(1)
					logger.L().Warn("pp_video.user_platform_quota_increment_failed",
						zap.Int64("user_id", userID),
						zap.String("platform", platform),
						zap.Float64("cost", cost),
						zap.Error(err),
					)
				}
			}()
		}
	}
	if totalCost > 0 && deps.balanceNotifyService != nil {
		notifyAccountQuota(&postUsageBillingParams{
			Cost:                  &CostBreakdown{TotalCost: totalCost, ActualCost: actualCost, BillingMode: string(BillingModeVideo)},
			User:                  user,
			APIKey:                in.APIKey,
			Account:               in.Account,
			RequestPayloadHash:    strings.TrimSpace(in.RequestPayloadHash),
			AccountRateMultiplier: accountRateMultiplier,
			APIKeyService:         in.APIKeyService,
			Platform:              in.QuotaPlatform,
			IsSubscriptionBill:    isSubscription,
		}, deps, result)
	}
}

func ppVideoUsageRequestID(task *PPVideoTask) string {
	if task == nil {
		return ""
	}
	if taskID := strings.TrimSpace(task.TaskID); taskID != "" {
		return taskID
	}
	return strings.TrimSpace(task.LocalTaskID)
}
