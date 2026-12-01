package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// Line routes of a Seedance aggregate group.
//
// An operator can point one line of a group at another line ("route"): from then on the requests
// of that group that ask for the line are run by the target line's upstream platform, while the
// client keeps sending, being billed for and seeing the line it asked for. Only the upstream that
// runs the request changes. Routes are per group, because a customer's exclusive group has its
// own accounts and its own channel prices; a route is only allowed when the group has schedulable
// accounts that serve the target line, so a switch can never leave a group without an upstream.
//
// A route is one hop: a request for A is served by A's target B, even when B has a route of its
// own. Tasks that were already submitted stay on the account that took them; only new
// submissions follow the route.

var errPPVideoLineRouteRepositoryMissing = ErrPPVideoTaskRepositoryMissing

// ErrPPVideoLineRouteGroupNotFound is returned when the group of a route does not exist.
var ErrPPVideoLineRouteGroupNotFound = infraerrors.NotFound("PP_VIDEO_LINE_ROUTE_GROUP_NOT_FOUND", "group not found")

func ppVideoLineRouteInvalid(format string, args ...any) error {
	return infraerrors.BadRequest("PP_VIDEO_LINE_ROUTE_INVALID", fmt.Sprintf(format, args...))
}

// PPVideoLineRouteRepository stores the routes. It is an optional capability of the usage billing
// repository, like the task queries, so the existing repository interfaces stay unchanged.
type PPVideoLineRouteRepository interface {
	// ListPPVideoLineRoutes returns the routes of one group: line name -> target line name.
	ListPPVideoLineRoutes(ctx context.Context, groupID int64) (map[string]string, error)
	// SetPPVideoLineRoute creates or replaces the route of one line of a group.
	SetPPVideoLineRoute(ctx context.Context, groupID int64, lineName, targetLineName string) error
	// DeletePPVideoLineRoute removes the route of one line of a group; a missing route is not an error.
	DeletePPVideoLineRoute(ctx context.Context, groupID int64, lineName string) error
	// GetPPVideoLineRouteGroupPlatform returns the platform of a group, or ErrPPVideoLineRouteGroupNotFound.
	GetPPVideoLineRouteGroupPlatform(ctx context.Context, groupID int64) (string, error)
	// GetPPVideoLineRoutesEnabled reads the global switch of line routes; absent means off.
	GetPPVideoLineRoutesEnabled(ctx context.Context) (bool, error)
	// SetPPVideoLineRoutesEnabled writes the global switch of line routes.
	SetPPVideoLineRoutesEnabled(ctx context.Context, enabled bool) error
}

func (s *OpenAIGatewayService) ppVideoLineRouteRepo() (PPVideoLineRouteRepository, error) {
	if s == nil || s.usageBillingRepo == nil {
		return nil, errPPVideoLineRouteRepositoryMissing
	}
	repo, ok := s.usageBillingRepo.(PPVideoLineRouteRepository)
	if !ok || repo == nil {
		return nil, errPPVideoLineRouteRepositoryMissing
	}
	return repo, nil
}

// PPVideoLineRouteShortRule is the second target of a route: the requests that state a length of
// at most MaxSeconds are served by TargetLineName. The zero value means the route has none.
type PPVideoLineRouteShortRule struct {
	TargetLineName string
	MaxSeconds     int
}

// PPVideoLineRouteShortRuleRepository is the optional capability that stores a short rule with a
// route (migrations 237 / 238). A repository without it can only store routes that serve every
// request through one target.
type PPVideoLineRouteShortRuleRepository interface {
	// ListPPVideoLineRouteShortRules returns the short rule of every route of a group, line name ->
	// rule, the zero rule for a route without one. Every route of the group is listed.
	ListPPVideoLineRouteShortRules(ctx context.Context, groupID int64) (map[string]PPVideoLineRouteShortRule, error)
	// SetPPVideoLineRouteWithShortRule creates or replaces a route together with its short rule (the
	// zero rule = none) in one write. targetLineName equals lineName when the line is not switched as
	// a whole.
	SetPPVideoLineRouteWithShortRule(ctx context.Context, groupID int64, lineName, targetLineName string, rule PPVideoLineRouteShortRule) error
}

// ppVideoLineRouteMaxSecondsLimit is the largest length limit an operator can set. It only guards
// against a typo; no Seedance line accepts requests anywhere near it.
const ppVideoLineRouteMaxSecondsLimit = 600

// The routes of a group are read on every submission, so they are cached for a few seconds. A
// write through this service drops the entry of its group at once; another instance sees the
// change after the TTL.
const ppVideoLineRouteCacheTTL = 5 * time.Second

type ppVideoLineRouteCacheEntry struct {
	// routes: seedanceHubKey(line name) -> line 1, the target of every request that no short rule
	// takes. It is the line itself when the line is not switched as a whole.
	routes map[string]string
	// shortRules is the short rule of a route, under the same key; a missing key or the zero rule
	// means the route has none.
	shortRules map[string]PPVideoLineRouteShortRule
	expires    time.Time
}

var ppVideoLineRouteCache = struct {
	sync.RWMutex
	entries map[int64]ppVideoLineRouteCacheEntry
}{entries: make(map[int64]ppVideoLineRouteCacheEntry)}

func invalidatePPVideoLineRouteCache(groupID int64) {
	ppVideoLineRouteCache.Lock()
	delete(ppVideoLineRouteCache.entries, groupID)
	ppVideoLineRouteCache.Unlock()
}

// The global switch of line routes. It is OFF until an operator turns it on (the dialog of a
// group's line routes has the switch); while it is off no request is routed, whatever routes are
// saved, and the video submission flow is the one it was before line routes existed. It is read
// through a short cache like the routes. A missing storage, a missing row and a read error all mean
// off: a problem with the switch must never turn routing on.
const ppVideoLineRoutesSwitchCacheTTL = 5 * time.Second

var ppVideoLineRoutesSwitchCache = struct {
	sync.RWMutex
	enabled bool
	expires time.Time
}{}

func invalidatePPVideoLineRoutesSwitchCache() {
	ppVideoLineRoutesSwitchCache.Lock()
	ppVideoLineRoutesSwitchCache.expires = time.Time{}
	ppVideoLineRoutesSwitchCache.Unlock()
}

// PPVideoLineRoutesEnabled reports whether line routes are switched on.
func (s *OpenAIGatewayService) PPVideoLineRoutesEnabled(ctx context.Context) bool {
	now := time.Now()
	ppVideoLineRoutesSwitchCache.RLock()
	enabled, expires := ppVideoLineRoutesSwitchCache.enabled, ppVideoLineRoutesSwitchCache.expires
	ppVideoLineRoutesSwitchCache.RUnlock()
	if now.Before(expires) {
		return enabled
	}
	repo, err := s.ppVideoLineRouteRepo()
	if err != nil {
		return false
	}
	enabled, err = repo.GetPPVideoLineRoutesEnabled(ctx)
	if err != nil {
		logger.L().Warn("pp_video.line_routes_switch_read_failed", zap.Error(err))
		enabled = false
	}
	ppVideoLineRoutesSwitchCache.Lock()
	ppVideoLineRoutesSwitchCache.enabled = enabled
	ppVideoLineRoutesSwitchCache.expires = now.Add(ppVideoLineRoutesSwitchCacheTTL)
	ppVideoLineRoutesSwitchCache.Unlock()
	return enabled
}

// SetPPVideoLineRoutesEnabled turns line routes on or off for every group.
func (s *OpenAIGatewayService) SetPPVideoLineRoutesEnabled(ctx context.Context, enabled bool) error {
	repo, err := s.ppVideoLineRouteRepo()
	if err != nil {
		return err
	}
	if err := repo.SetPPVideoLineRoutesEnabled(ctx, enabled); err != nil {
		return err
	}
	invalidatePPVideoLineRoutesSwitchCache()
	logger.L().Info("pp_video.line_routes_switch_set", zap.Bool("enabled", enabled))
	return nil
}

// ppVideoLineRoutesFromStored keys the stored routes by the lowercase current name of their line. A
// route saved under an earlier name of a renamed line (LegacyNames) still applies to that line; when
// both an old and a current row exist the current one wins.
func ppVideoLineRoutesFromStored(stored map[string]string) map[string]string {
	return ppVideoLineRouteKeyedByCurrentName(stored)
}

// ppVideoLineRouteKeyedByCurrentName is the rule above for any per-row value, so that the target
// and the length limit of a line always come from the same row.
func ppVideoLineRouteKeyedByCurrentName[V any](stored map[string]V) map[string]V {
	routes := make(map[string]V, len(stored))
	for pass := 0; pass < 2; pass++ {
		for name, value := range stored {
			key := seedanceHubKey(name)
			current := key
			if line, ok := SeedanceHubLineByName(name); ok {
				current = seedanceHubKey(line.Name)
			}
			isCurrent := key == current
			if (pass == 0) == isCurrent {
				continue // pass 0 takes the earlier-name rows, pass 1 the current-name rows
			}
			routes[current] = value
		}
	}
	return routes
}

// ppVideoLineRouteShortRulesStored reads the short rules of a group's routes. A repository that
// cannot store them has none; a read error is returned (the caller must not apply a route whose
// short rule it could not read: the route would then serve requests the rule was meant to take).
func ppVideoLineRouteShortRulesStored(ctx context.Context, repo PPVideoLineRouteRepository, groupID int64) (map[string]PPVideoLineRouteShortRule, error) {
	ruleRepo, ok := repo.(PPVideoLineRouteShortRuleRepository)
	if !ok {
		return map[string]PPVideoLineRouteShortRule{}, nil
	}
	stored, err := ruleRepo.ListPPVideoLineRouteShortRules(ctx, groupID)
	if err != nil {
		return nil, err
	}
	return ppVideoLineRouteKeyedByCurrentName(stored), nil
}

func (s *OpenAIGatewayService) ppVideoLineRoutes(ctx context.Context, groupID int64) (ppVideoLineRouteCacheEntry, error) {
	now := time.Now()
	ppVideoLineRouteCache.RLock()
	entry, ok := ppVideoLineRouteCache.entries[groupID]
	ppVideoLineRouteCache.RUnlock()
	if ok && now.Before(entry.expires) {
		return entry, nil
	}
	repo, err := s.ppVideoLineRouteRepo()
	if err != nil {
		return ppVideoLineRouteCacheEntry{}, err
	}
	stored, err := repo.ListPPVideoLineRoutes(ctx, groupID)
	if err != nil {
		return ppVideoLineRouteCacheEntry{}, err
	}
	shortRules, err := ppVideoLineRouteShortRulesStored(ctx, repo, groupID)
	if err != nil {
		return ppVideoLineRouteCacheEntry{}, err
	}
	entry = ppVideoLineRouteCacheEntry{
		routes:     ppVideoLineRoutesFromStored(stored),
		shortRules: shortRules,
		expires:    now.Add(ppVideoLineRouteCacheTTL),
	}
	ppVideoLineRouteCache.Lock()
	ppVideoLineRouteCache.entries[groupID] = entry
	ppVideoLineRouteCache.Unlock()
	return entry, nil
}

// ppVideoLineRouteTarget resolves the name of a route target. A target that is unknown, is the line
// itself or is of another version is ignored (logged): the line then serves itself.
func ppVideoLineRouteTarget(groupID int64, line SeedanceHubLine, targetName string) (SeedanceHubLine, bool) {
	target, ok := SeedanceHubLineByName(targetName)
	if !ok || target.Name == line.Name || target.Version != line.Version {
		logger.L().Warn("pp_video.line_route_ignored",
			zap.Int64("group_id", groupID), zap.String("line", line.Name), zap.String("target", targetName))
		return SeedanceHubLine{}, false
	}
	return target, true
}

// ResolvePPVideoLineRouteCandidates returns the lines that may serve a request for `line` in a group,
// in the order to try them, or nil when the line serves itself. A request that states a length
// (durationMilliseconds > 0) within the route's short rule is offered to the short target first; then
// comes the route's own target (line 1), unless that is the line itself. A missing route, an unknown
// or incompatible target and every storage error leave out the target concerned: a routing problem
// must never make a request fail that would have worked without routing.
func (s *OpenAIGatewayService) ResolvePPVideoLineRouteCandidates(ctx context.Context, groupID *int64, line SeedanceHubLine, durationMilliseconds int64) []SeedanceHubLine {
	if s == nil || groupID == nil || *groupID <= 0 {
		return nil
	}
	if !s.PPVideoLineRoutesEnabled(ctx) {
		return nil
	}
	set, err := s.ppVideoLineRoutes(ctx, *groupID)
	if err != nil {
		if !errors.Is(err, errPPVideoLineRouteRepositoryMissing) {
			logger.L().Warn("pp_video.line_route_lookup_failed",
				zap.Int64("group_id", *groupID), zap.String("line", line.Name), zap.Error(err))
		}
		return nil
	}
	key := seedanceHubKey(line.Name)
	targetName, ok := set.routes[key]
	if !ok {
		return nil
	}
	var candidates []SeedanceHubLine
	if rule := set.shortRules[key]; rule.TargetLineName != "" && rule.MaxSeconds > 0 &&
		ppVideoLineRouteWithinLimit(durationMilliseconds, rule.MaxSeconds) {
		if short, ok := ppVideoLineRouteTarget(*groupID, line, rule.TargetLineName); ok {
			candidates = append(candidates, short)
		}
	}
	if seedanceHubKey(targetName) != key {
		if target, ok := ppVideoLineRouteTarget(*groupID, line, targetName); ok &&
			(len(candidates) == 0 || candidates[0].Name != target.Name) {
			candidates = append(candidates, target)
		}
	}
	return candidates
}

// ResolvePPVideoLineRoute returns the line that serves `line` for the requests of a group, and
// true, when the group has a valid route for it. The length of the request is not known here, so a
// short rule does not apply; use ResolvePPVideoLineRouteCandidates for a request whose length is known.
func (s *OpenAIGatewayService) ResolvePPVideoLineRoute(ctx context.Context, groupID *int64, line SeedanceHubLine) (SeedanceHubLine, bool) {
	return s.ResolvePPVideoLineRouteForDuration(ctx, groupID, line, 0)
}

// ResolvePPVideoLineRouteForDuration is the first line ResolvePPVideoLineRouteCandidates offers.
func (s *OpenAIGatewayService) ResolvePPVideoLineRouteForDuration(ctx context.Context, groupID *int64, line SeedanceHubLine, durationMilliseconds int64) (SeedanceHubLine, bool) {
	candidates := s.ResolvePPVideoLineRouteCandidates(ctx, groupID, line, durationMilliseconds)
	if len(candidates) == 0 {
		return SeedanceHubLine{}, false
	}
	return candidates[0], true
}

// ppVideoLineRouteWithinLimit reports whether a request of the given length (milliseconds; <= 0 is
// unknown) is at most limitSeconds long. An unknown length is never within a limit, and 15.5 s is
// longer than a 15 s limit.
func ppVideoLineRouteWithinLimit(durationMilliseconds int64, limitSeconds int) bool {
	return durationMilliseconds > 0 && durationMilliseconds <= int64(limitSeconds)*1000
}


// PPVideoRoutedRequest is a client request prepared for the line it is routed to.
type PPVideoRoutedRequest struct {
	Line         SeedanceHubLine
	Platform     string
	PipelineBody []byte
	Body         []byte
	Public       PPVideoPublicRequest
	// PaddedFromSeconds / PaddedToSeconds are set when the request asked for fewer seconds than the
	// target line accepts and was lengthened to the target's minimum. The client is still billed for
	// the seconds it asked for; the extra seconds the upstream produces are the operator's cost.
	PaddedFromSeconds int
	PaddedToSeconds   int
}

// ppVideoRouteDurationKeys are the top-level fields a request states its length in, in the order
// the billing metadata reads them.
var ppVideoRouteDurationKeys = []string{"duration", "duration_seconds", "seconds"}

// padPPVideoRoutedDuration lengthens a request that is shorter than the target line's minimum
// length to that minimum, so that a line route can also carry short requests. It only touches a
// whole-second length stated in one of the top-level duration fields, and only when the target has
// a continuous range of lengths (a target with a fixed set of lengths is left alone: which length
// to round to is not obvious). It returns the body unchanged and from == to == 0 otherwise; the
// target's own validation then decides as before.
func padPPVideoRoutedDuration(target SeedanceHubLine, body []byte) (padded []byte, from, to int) {
	duration := PPVideoCapabilitiesForModel(PlatformSeedanceHub, target.Name).Duration
	if duration == nil || duration.Min <= 0 || len(duration.Values) > 0 {
		return body, 0, 0
	}
	for _, key := range ppVideoRouteDurationKeys {
		value := gjson.GetBytes(body, key)
		if !value.Exists() || value.Type == gjson.Null {
			continue
		}
		var seconds float64
		switch value.Type {
		case gjson.Number:
			seconds = value.Float()
		case gjson.String:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value.String()), 64)
			if err != nil {
				return body, 0, 0
			}
			seconds = parsed
		default:
			return body, 0, 0
		}
		// Only whole seconds below the target's minimum are lengthened ("auto" -1, fractions and
		// anything at or above the minimum are left to the target's validation).
		if seconds <= 0 || seconds != math.Trunc(seconds) || int(seconds) >= duration.Min {
			return body, 0, 0
		}
		next, err := sjson.SetBytes(body, key, duration.Min)
		if err != nil {
			return body, 0, 0
		}
		return next, int(seconds), duration.Min
	}
	return body, 0, 0
}

// PreparePPVideoRoutedRequest prepares the client's original request body for the target line of
// a route: the `model` is rewritten to the name the target platform accepts, a v2 (unified)
// request is translated for that platform, a request shorter than the target's minimum length is
// lengthened to it, and the platform's own request preparation and billing metadata validation
// run. A non-nil error (with a short reason) means the target cannot take this particular request;
// the caller then serves the line the client asked for instead.
func PreparePPVideoRoutedRequest(target SeedanceHubLine, operation PPVideoOperation, originalBody []byte, unified bool) (*PPVideoRoutedRequest, string, error) {
	pipelineBody := ReplaceModelInBody(originalBody, target.Model)
	if unified {
		translated, err := TranslatePPVideoUnifiedRequest(target.Platform, pipelineBody)
		if err != nil {
			return nil, "translate", err
		}
		pipelineBody = translated
	}
	pipelineBody, paddedFrom, paddedTo := padPPVideoRoutedDuration(target, pipelineBody)
	body, public, err := PreparePPVideoRequestBody(target.Platform, operation, pipelineBody)
	if err != nil {
		return nil, "prepare", err
	}
	if meta := PPVideoBillingMetadataFromRequest(target.Platform, body); meta.ValidationError != nil {
		return nil, "billing_metadata", meta.ValidationError
	}
	return &PPVideoRoutedRequest{
		Line: target, Platform: target.Platform, PipelineBody: pipelineBody, Body: body, Public: public,
		PaddedFromSeconds: paddedFrom, PaddedToSeconds: paddedTo,
	}, "", nil
}

// PPVideoLineRouteLine is one line of a group in the admin view.
type PPVideoLineRouteLine struct {
	LineName string `json:"line_name"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
	Billing  string `json:"billing"`
	// Hidden lines are withdrawn from the site; they are listed only because they carry a route.
	Hidden bool `json:"hidden"`
	// Accounts is how many schedulable accounts of the group serve the line itself.
	Accounts int `json:"accounts"`
	// TargetLineName is the line that serves this one now; empty means the line serves itself.
	TargetLineName string `json:"target_line_name"`
	// TargetAccounts is how many schedulable accounts of the group serve the current target. It
	// is 0 when the route is broken (the target lost its accounts); such a route is skipped at
	// request time only if the target does not exist, so a broken one is shown to the operator.
	TargetAccounts int `json:"target_accounts"`
	// ShortTargetLineName is the line that serves this line's short requests, those that state a
	// length of at most MaxDurationSeconds; empty = no short rule. Requests that are longer (or state
	// no length) go to TargetLineName, or stay on the line itself when that is empty.
	ShortTargetLineName string `json:"short_target_line_name"`
	// ShortTargetAccounts is how many schedulable accounts of the group serve the short target.
	ShortTargetAccounts int `json:"short_target_accounts"`
	// MaxDurationSeconds is the length limit of the short rule; 0 = no short rule.
	MaxDurationSeconds int `json:"max_duration_seconds"`
	// Candidates are the lines the operator can route this line to: visible lines of the same
	// version that the group has schedulable accounts for.
	Candidates []PPVideoLineRouteCandidate `json:"candidates"`
}

// PPVideoLineRouteCandidate is a line a route can point at.
type PPVideoLineRouteCandidate struct {
	LineName string `json:"line_name"`
	Platform string `json:"platform"`
	Accounts int    `json:"accounts"`
	// Duration and Resolutions are what the target line accepts. A request outside them cannot be
	// run by the target; it is served by the line the client asked for instead (the route is
	// skipped for that request), so the operator needs to see the limits when choosing a target.
	// Omitted when the line's limits are not known.
	Duration    *PPVideoDurationRange `json:"duration,omitempty"`
	Resolutions []string              `json:"resolutions,omitempty"`
}

// ppVideoGroupServedLines counts, per line name, the schedulable accounts that serve the line. An
// account serves a line when it belongs to the line's platform and the request pipeline would
// accept the line's model for it: the rule a real request is selected by, so an account with no
// model mapping (which accepts every model of its platform) counts for every line of its platform.
func ppVideoGroupServedLines(accounts []Account) map[string]int {
	served := make(map[string]int)
	lines := SeedanceHubLines()
	for i := range accounts {
		acc := &accounts[i]
		if !IsSeedanceHubMemberPlatform(acc.Platform) {
			continue
		}
		for _, line := range lines {
			if line.Platform == acc.Platform && isPPVideoAccountEligibleForModel(acc, line.Model) {
				served[line.Name]++
			}
		}
	}
	return served
}

func (s *OpenAIGatewayService) ppVideoLineRouteGroupAccounts(ctx context.Context, groupID int64) ([]Account, error) {
	if s == nil || s.accountRepo == nil {
		return nil, ErrNoAvailableAccounts
	}
	return s.accountRepo.ListSchedulableByGroupID(ctx, groupID)
}

// ppVideoLineRouteGroupPlatform returns the platform of a group that can carry line routes: a
// Seedance aggregate group, or the ordinary group of a Seedance platform (see ppVideoRouteSourceLine
// in the handler: the line of a request there is found from the platform and the requested model).
func (s *OpenAIGatewayService) ppVideoLineRouteGroupPlatform(ctx context.Context, repo PPVideoLineRouteRepository, groupID int64) (string, error) {
	if groupID <= 0 {
		return "", ppVideoLineRouteInvalid("group_id is required")
	}
	platform, err := repo.GetPPVideoLineRouteGroupPlatform(ctx, groupID)
	if err != nil {
		return "", err
	}
	platform = strings.TrimSpace(platform)
	if platform != PlatformSeedanceHub && !IsSeedanceHubMemberPlatform(platform) {
		return "", ppVideoLineRouteInvalid("line routes are only available for Seedance aggregate groups and Seedance platform groups")
	}
	return platform, nil
}

// ppVideoLineRouteGroupOwnsLine reports whether requests of a group can ask for the line: any
// line in an aggregate group, only the lines of the group's own platform in an ordinary group.
func ppVideoLineRouteGroupOwnsLine(groupPlatform string, line SeedanceHubLine) bool {
	return groupPlatform == PlatformSeedanceHub || line.Platform == groupPlatform
}

// GetPPVideoLineRoutesForAdmin lists the lines of a group with their routes and the targets the
// operator can choose.
func (s *OpenAIGatewayService) GetPPVideoLineRoutesForAdmin(ctx context.Context, groupID int64) ([]PPVideoLineRouteLine, error) {
	repo, err := s.ppVideoLineRouteRepo()
	if err != nil {
		return nil, err
	}
	groupPlatform, err := s.ppVideoLineRouteGroupPlatform(ctx, repo, groupID)
	if err != nil {
		return nil, err
	}
	stored, err := repo.ListPPVideoLineRoutes(ctx, groupID)
	if err != nil {
		return nil, err
	}
	accounts, err := s.ppVideoLineRouteGroupAccounts(ctx, groupID)
	if err != nil && !errors.Is(err, ErrNoAvailableAccounts) {
		return nil, err
	}
	served := ppVideoGroupServedLines(accounts)
	routes := ppVideoLineRoutesFromStored(stored)
	shortRules, err := ppVideoLineRouteShortRulesStored(ctx, repo, groupID)
	if err != nil {
		return nil, err
	}

	all := SeedanceHubLines()
	lines := make([]PPVideoLineRouteLine, 0, len(served)+len(routes))
	for _, line := range all {
		key := seedanceHubKey(line.Name)
		target, hasRoute := routes[key]
		// A route whose target is the line itself carries only a short rule: line 1 is "not switched".
		if seedanceHubKey(target) == key {
			target = ""
		}
		// A line is listed when the group serves it (visible lines only) or it already has a route
		// (so the operator can always see and remove it). An ordinary group lists only the lines of
		// its own platform as lines to route: the accounts of other platforms it holds are backups,
		// they are not lines its customers ask for.
		if !ppVideoLineRouteGroupOwnsLine(groupPlatform, line) {
			continue
		}
		if (line.Hidden || served[line.Name] == 0) && !hasRoute {
			continue
		}
		item := PPVideoLineRouteLine{
			LineName:       line.Name,
			Platform:       line.Platform,
			Version:        line.Version,
			Billing:        string(line.Billing),
			Hidden:         line.Hidden,
			Accounts:       served[line.Name],
			TargetLineName: target,
			Candidates:     []PPVideoLineRouteCandidate{},
		}
		if target != "" {
			if targetLine, ok := SeedanceHubLineByName(target); ok {
				item.TargetLineName = targetLine.Name
				item.TargetAccounts = served[targetLine.Name]
			}
		}
		if rule := shortRules[key]; rule.TargetLineName != "" {
			item.ShortTargetLineName = rule.TargetLineName
			item.MaxDurationSeconds = rule.MaxSeconds
			if shortLine, ok := SeedanceHubLineByName(rule.TargetLineName); ok {
				item.ShortTargetLineName = shortLine.Name
				item.ShortTargetAccounts = served[shortLine.Name]
			}
		}
		for _, candidate := range all {
			if candidate.Hidden || candidate.Name == line.Name || candidate.Version != line.Version || served[candidate.Name] == 0 {
				continue
			}
			capabilities := PPVideoCapabilitiesForModel(PlatformSeedanceHub, candidate.Name)
			item.Candidates = append(item.Candidates, PPVideoLineRouteCandidate{
				LineName: candidate.Name, Platform: candidate.Platform, Accounts: served[candidate.Name],
				Duration: capabilities.Duration, Resolutions: capabilities.Resolutions,
			})
		}
		lines = append(lines, item)
	}
	return lines, nil
}

// SetPPVideoLineRoute points a line of a group at another line. An empty target removes the
// route. The target must be a visible line of the same version that the group has schedulable
// accounts for. The route serves every request of the line.
func (s *OpenAIGatewayService) SetPPVideoLineRoute(ctx context.Context, groupID int64, lineName, targetLineName string) error {
	return s.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineName, targetLineName, "", 0)
}

// SetPPVideoLineRouteWithShortRule sets the route of a line with up to two targets:
//
//   - targetLineName ("line 1") serves every request of the line that the short rule does not take;
//     empty (or the line itself) leaves those requests on the line itself;
//   - shortTargetLineName ("line 2") serves the requests that state a length of at most maxSeconds
//     (1-600). A longer request, and one that does not state its length, goes to line 1.
//
// Typical use: a per-request line (up to 30 s) whose short requests go to a cheaper per-second line
// while the customer is still billed on the line it asked for. With no short target the length
// limit is ignored; with both targets empty the route is removed. Both targets are validated like
// any route target: visible, of the line's version, and served by schedulable accounts of the group.
func (s *OpenAIGatewayService) SetPPVideoLineRouteWithShortRule(ctx context.Context, groupID int64, lineName, targetLineName, shortTargetLineName string, maxSeconds int) error {
	if maxSeconds < 0 || maxSeconds > ppVideoLineRouteMaxSecondsLimit {
		return ppVideoLineRouteInvalid("max_duration_seconds must be between 1 and %d", ppVideoLineRouteMaxSecondsLimit)
	}
	shortTargetLineName = strings.TrimSpace(shortTargetLineName)
	if shortTargetLineName == "" {
		maxSeconds = 0
	} else if maxSeconds == 0 {
		return ppVideoLineRouteInvalid("max_duration_seconds is required with a short target (between 1 and %d)", ppVideoLineRouteMaxSecondsLimit)
	}
	repo, err := s.ppVideoLineRouteRepo()
	if err != nil {
		return err
	}
	groupPlatform, err := s.ppVideoLineRouteGroupPlatform(ctx, repo, groupID)
	if err != nil {
		return err
	}
	line, known := SeedanceHubLineByName(lineName)
	targetIsSelf := strings.TrimSpace(targetLineName) == "" || (known && seedanceHubKey(targetLineName) == seedanceHubKey(line.Name))
	if targetIsSelf && shortTargetLineName == "" {
		// Removing a route needs no valid line: a route left behind by a line that has since left
		// the line table can still be removed.
		name := strings.TrimSpace(lineName)
		if known {
			name = line.Name
		}
		if err := repo.DeletePPVideoLineRoute(ctx, groupID, name); err != nil {
			return err
		}
		if known {
			// A route saved under an earlier name of the line would otherwise keep applying.
			for _, legacy := range line.LegacyNames {
				if err := repo.DeletePPVideoLineRoute(ctx, groupID, legacy); err != nil {
					return err
				}
			}
		}
		invalidatePPVideoLineRouteCache(groupID)
		return nil
	}
	if !known {
		return ppVideoLineRouteInvalid("unknown line %q", strings.TrimSpace(lineName))
	}
	if !ppVideoLineRouteGroupOwnsLine(groupPlatform, line) {
		return ppVideoLineRouteInvalid("line %q is not a line of a %s group", line.Name, groupPlatform)
	}
	accounts, err := s.ppVideoLineRouteGroupAccounts(ctx, groupID)
	if err != nil && !errors.Is(err, ErrNoAvailableAccounts) {
		return err
	}
	served := ppVideoGroupServedLines(accounts)
	// A target must be a visible line of the same version that the group has schedulable accounts for.
	validTarget := func(name string) (SeedanceHubLine, error) {
		target, ok := SeedanceHubLineByName(name)
		if !ok {
			return SeedanceHubLine{}, ppVideoLineRouteInvalid("unknown target line %q", strings.TrimSpace(name))
		}
		if target.Hidden {
			return SeedanceHubLine{}, ppVideoLineRouteInvalid("target line %q is withdrawn from the site", target.Name)
		}
		if target.Version != line.Version {
			return SeedanceHubLine{}, ppVideoLineRouteInvalid("a Seedance %s line cannot be routed to a Seedance %s line", line.Version, target.Version)
		}
		if served[target.Name] == 0 {
			return SeedanceHubLine{}, ppVideoLineRouteInvalid("the group has no schedulable account that serves %q: add an account of that platform to the group and map the model first", target.Name)
		}
		return target, nil
	}
	storedTarget := line.Name // line 1 = the line itself: not switched as a whole
	var target SeedanceHubLine
	if !targetIsSelf {
		if target, err = validTarget(targetLineName); err != nil {
			return err
		}
		storedTarget = target.Name
	}
	var rule PPVideoLineRouteShortRule
	if shortTargetLineName != "" {
		short, err := validTarget(shortTargetLineName)
		if err != nil {
			return err
		}
		if short.Name == line.Name {
			return ppVideoLineRouteInvalid("the short target must be a line other than %q itself", line.Name)
		}
		if !targetIsSelf && short.Name == target.Name {
			return ppVideoLineRouteInvalid("the short target and the target are the same line %q: leave the short target empty", short.Name)
		}
		rule = PPVideoLineRouteShortRule{TargetLineName: short.Name, MaxSeconds: maxSeconds}
	}
	if err := s.storePPVideoLineRoute(ctx, repo, groupID, line.Name, storedTarget, rule); err != nil {
		return err
	}
	for _, legacy := range line.LegacyNames {
		// The new row replaces any row saved under an earlier name of the line.
		if err := repo.DeletePPVideoLineRoute(ctx, groupID, legacy); err != nil {
			return err
		}
	}
	invalidatePPVideoLineRouteCache(groupID)
	logger.L().Info("pp_video.line_route_set",
		zap.Int64("group_id", groupID), zap.String("line", line.Name), zap.String("target", storedTarget),
		zap.String("short_target", rule.TargetLineName), zap.Int("max_duration_seconds", rule.MaxSeconds))
	return nil
}

// storePPVideoLineRoute writes a route with its short rule in one write. A repository that cannot
// store a short rule refuses a route that has one rather than storing it without the rule, which
// would send every request to the target.
func (s *OpenAIGatewayService) storePPVideoLineRoute(ctx context.Context, repo PPVideoLineRouteRepository, groupID int64, lineName, targetName string, rule PPVideoLineRouteShortRule) error {
	if ruleRepo, ok := repo.(PPVideoLineRouteShortRuleRepository); ok {
		return ruleRepo.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineName, targetName, rule)
	}
	if rule.TargetLineName != "" {
		return ppVideoLineRouteInvalid("this deployment cannot store a short rule with a route")
	}
	return repo.SetPPVideoLineRoute(ctx, groupID, lineName, targetName)
}
