package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// Line routes with two targets: line 1 serves every request except the short ones, and a short rule
// (a length limit and a second target) takes the requests of at most that many seconds. Typical use:
// a per-request line (up to 30 s) whose short requests go to a per-second line of another upstream.

const lineRouteWFlash = "Seedance2.5--480p/720p--flash--按次--W"

// lineRouteRuleStoreStub is the route storage of a repository that can store a short rule.
type lineRouteRuleStoreStub struct {
	lineRouteStoreStub

	rules       map[string]PPVideoLineRouteShortRule
	ruleListErr error
}

func (r *lineRouteRuleStoreStub) ListPPVideoLineRouteShortRules(_ context.Context, _ int64) (map[string]PPVideoLineRouteShortRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ruleListErr != nil {
		return nil, r.ruleListErr
	}
	out := make(map[string]PPVideoLineRouteShortRule, len(r.routes))
	for line := range r.routes {
		out[line] = r.rules[line] // every route is listed, the zero rule = none
	}
	return out, nil
}

func (r *lineRouteRuleStoreStub) SetPPVideoLineRouteWithShortRule(_ context.Context, _ int64, line, target string, rule PPVideoLineRouteShortRule) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routes == nil {
		r.routes = map[string]string{}
	}
	if r.rules == nil {
		r.rules = map[string]PPVideoLineRouteShortRule{}
	}
	r.routes[line] = target
	r.rules[line] = rule
	return nil
}

// lineRouteRuleService is the service of a group with a 喵呜 account (W pro, W flash, W doubao-fast)
// and a 花火 account (HH 满参稳定 按次): the lines a two-target route can use.
func lineRouteRuleService(store *lineRouteRuleStoreStub) *OpenAIGatewayService {
	return &OpenAIGatewayService{
		usageBillingRepo: store,
		accountRepo: lineRouteAccountRepoStub{accounts: []Account{
			lineRouteAccount(1, PlatformMiaowuSeedance, "seedance-2.5-pro", "seedance-2.5-flash", "doubao-seedance-2.0-fast"),
			lineRouteAccount(2, PlatformHuahuoSeedance, "Seedance2.5-mancan-anci"),
		}},
	}
}

func newLineRouteRuleStore() *lineRouteRuleStoreStub {
	return &lineRouteRuleStoreStub{lineRouteStoreStub: lineRouteStoreStub{platform: PlatformSeedanceHub}}
}

func lineNames(lines []SeedanceHubLine) []string {
	var names []string // nil when there are no lines, so it compares equal to an expected nil
	for _, line := range lines {
		names = append(names, line.Name)
	}
	return names
}

func TestLineRouteFixturesForShortRules(t *testing.T) {
	t.Parallel()

	require.False(t, mustHubLine(t, lineRouteWFlash).Hidden)
	require.Equal(t, mustHubLine(t, lineRouteW).Version, mustHubLine(t, lineRouteWFlash).Version)
}

func TestPPVideoLineRouteWithinLimit(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		durationMs int64
		limit      int
		want       bool
	}{
		{"not stated", 0, 15, false},
		{"unreadable (negative)", -1, 15, false},
		{"well below", 5000, 15, true},
		{"one below the limit", 14000, 15, true},
		{"exactly the limit", 15000, 15, true},
		{"one millisecond over", 15001, 15, false},
		{"fractional over", 15500, 15, false},
		{"one above the limit", 16000, 15, false},
		{"far above", 30000, 15, false},
	} {
		require.Equal(t, tc.want, ppVideoLineRouteWithinLimit(tc.durationMs, tc.limit), tc.name)
	}
}

func TestResolvePPVideoLineRouteCandidates(t *testing.T) {
	const groupID = int64(910020)
	t.Cleanup(func() { resetLineRouteCaches(groupID) })
	ctx := context.Background()
	gid := groupID
	line := mustHubLine(t, lineRouteW)

	t.Run("a short rule alone: only short requests are switched, the rest stay on the line", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		// Line 1 is the line itself (the stored target equals the line).
		store.routes = map[string]string{lineRouteW: lineRouteW}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
		svc := lineRouteRuleService(store)

		for _, tc := range []struct {
			name       string
			durationMs int64
			want       []string
		}{
			{"4 s", 4000, []string{lineRouteHH}},
			{"15 s", 15000, []string{lineRouteHH}},
			{"16 s", 16000, nil},
			{"30 s", 30000, nil},
			{"15.5 s", 15500, nil},
			{"length not stated (auto / missing)", 0, nil},
			{"length unreadable", -1, nil},
		} {
			require.Equal(t, tc.want, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, tc.durationMs)), tc.name)
		}

		// The caller that does not know the length never gets a short rule.
		_, ok := svc.ResolvePPVideoLineRoute(ctx, &gid, line)
		require.False(t, ok)
		target, ok := svc.ResolvePPVideoLineRouteForDuration(ctx, &gid, line, 10000)
		require.True(t, ok)
		require.Equal(t, lineRouteHH, target.Name)
	})

	t.Run("two targets: a short request tries the short target first, then line 1; the rest go to line 1", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.routes = map[string]string{lineRouteW: lineRouteWFlash}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
		svc := lineRouteRuleService(store)

		require.Equal(t, []string{lineRouteHH, lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 10000)))
		require.Equal(t, []string{lineRouteHH, lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 15000)))
		require.Equal(t, []string{lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 16000)))
		require.Equal(t, []string{lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 30000)))
		// A request without a stated length is not short: line 1 takes it.
		require.Equal(t, []string{lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 0)))
	})

	t.Run("a route without a short rule serves every request, whatever its length", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.routes = map[string]string{lineRouteW: lineRouteHH}
		svc := lineRouteRuleService(store)

		for _, durationMs := range []int64{-1, 0, 4000, 30000} {
			require.Equal(t, []string{lineRouteHH}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, durationMs)), "duration %d", durationMs)
		}
	})

	t.Run("a repository that cannot store short rules keeps routing every request", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := &lineRouteStoreStub{platform: PlatformSeedanceHub, routes: map[string]string{lineRouteW: lineRouteHH}}
		_, ok := lineRouteService(store).ResolvePPVideoLineRouteForDuration(ctx, &gid, line, 30000)
		require.True(t, ok)
	})

	t.Run("a short rule that cannot be read never turns into a route for every request", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.routes = map[string]string{lineRouteW: lineRouteW}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
		store.ruleListErr = errors.New("db down")
		require.Empty(t, lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000))

		// The same with a line 1: it is not applied either, rather than guessing what the rule was.
		resetLineRouteCaches(groupID)
		store.routes = map[string]string{lineRouteW: lineRouteWFlash}
		require.Empty(t, lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 30000))
	})

	t.Run("a target that is unknown, the line itself or of another version is left out", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.routes = map[string]string{lineRouteW: lineRouteWFlash}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteW20, MaxSeconds: 15}}
		require.Equal(t, []string{lineRouteWFlash}, lineNames(lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000)))

		resetLineRouteCaches(groupID)
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: "no such line", MaxSeconds: 15}}
		require.Equal(t, []string{lineRouteWFlash}, lineNames(lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000)))
	})

	t.Run("the short target is not offered twice when it is also line 1", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.routes = map[string]string{lineRouteW: lineRouteHH}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
		require.Equal(t, []string{lineRouteHH}, lineNames(lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000)))
	})

	t.Run("the global switch still decides first", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		store.switchOff = true
		store.routes = map[string]string{lineRouteW: lineRouteW}
		store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
		require.Empty(t, lineRouteRuleService(store).ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000))
	})
}

func TestSetPPVideoLineRouteWithShortRule(t *testing.T) {
	const groupID = int64(910021)
	t.Cleanup(func() { resetLineRouteCaches(groupID) })
	ctx := context.Background()
	gid := groupID
	line := mustHubLine(t, lineRouteW)

	t.Run("a short rule with no target for the other requests", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)

		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", lineRouteHH, 15))
		// Line 1 is stored as the line itself; the rule carries the short target and its limit.
		require.Equal(t, map[string]string{lineRouteW: lineRouteW}, store.routes)
		require.Equal(t, PPVideoLineRouteShortRule{TargetLineName: lineRouteHH, MaxSeconds: 15}, store.rules[lineRouteW])

		require.Equal(t, []string{lineRouteHH}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 15000)))
		require.Empty(t, svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 16000))

		// Naming the line itself as line 1 means the same.
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteW, lineRouteHH, 15))
		require.Equal(t, map[string]string{lineRouteW: lineRouteW}, store.routes)
	})

	t.Run("two targets", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)

		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteWFlash, lineRouteHH, 15))
		require.Equal(t, map[string]string{lineRouteW: lineRouteWFlash}, store.routes)
		require.Equal(t, PPVideoLineRouteShortRule{TargetLineName: lineRouteHH, MaxSeconds: 15}, store.rules[lineRouteW])
		require.Equal(t, []string{lineRouteWFlash}, lineNames(svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 30000)))
	})

	t.Run("the plain setter saves a route without a short rule, replacing one that had it", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteWFlash, lineRouteHH, 15))
		require.NoError(t, svc.SetPPVideoLineRoute(ctx, groupID, lineRouteW, lineRouteHH))
		require.Equal(t, map[string]string{lineRouteW: lineRouteHH}, store.routes)
		require.Equal(t, PPVideoLineRouteShortRule{}, store.rules[lineRouteW])
	})

	t.Run("without a short target the seconds are ignored", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteHH, "", 15))
		require.Equal(t, map[string]string{lineRouteW: lineRouteHH}, store.routes)
		require.Equal(t, PPVideoLineRouteShortRule{}, store.rules[lineRouteW])
	})

	t.Run("a short target needs its seconds, between 1 and 600", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)
		require.ErrorContains(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", lineRouteHH, 0), "max_duration_seconds is required")
		for _, bad := range []int{-1, 601, 100000} {
			require.ErrorContains(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", lineRouteHH, bad), "max_duration_seconds", "limit %d", bad)
		}
		require.Empty(t, store.routes)
	})

	t.Run("a short target is validated like any target", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)
		for name, tc := range map[string]struct{ short, wantErr string }{
			"another version":   {lineRouteW20, "cannot be routed"},
			"withdrawn line":    {lineRouteHidden, "withdrawn"},
			"unknown line":      {"no such line", "unknown target"},
			"no group accounts": {lineRouteXM, "no schedulable account"},
			"the line itself":   {lineRouteW, "other than"},
		} {
			err := svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", tc.short, 15)
			require.ErrorContains(t, err, tc.wantErr, name)
		}
		// The short target and line 1 must differ.
		err := svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteHH, lineRouteHH, 15)
		require.ErrorContains(t, err, "the same line")
		require.Empty(t, store.routes)
	})

	t.Run("a repository that cannot store a short rule refuses it instead of routing every request", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := &lineRouteStoreStub{platform: PlatformSeedanceHub}
		svc := lineRouteService(store)
		err := svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", lineRouteHH, 15)
		require.ErrorContains(t, err, "cannot store a short rule")
		require.Empty(t, store.routes)

		// Without a short rule the same repository works as before.
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, lineRouteHH, "", 0))
		require.Equal(t, map[string]string{lineRouteW: lineRouteHH}, store.routes)
	})

	t.Run("both targets empty removes the route", func(t *testing.T) {
		resetLineRouteCaches(groupID)
		store := newLineRouteRuleStore()
		svc := lineRouteRuleService(store)
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", lineRouteHH, 15))
		require.NoError(t, svc.SetPPVideoLineRouteWithShortRule(ctx, groupID, lineRouteW, "", "", 15))
		require.Empty(t, store.routes)
		require.Empty(t, svc.ResolvePPVideoLineRouteCandidates(ctx, &gid, line, 4000))
	})
}

func TestGetPPVideoLineRoutesForAdminShowsBothTargets(t *testing.T) {
	const groupID = int64(910022)
	t.Cleanup(func() { resetLineRouteCaches(groupID) })
	resetLineRouteCaches(groupID)

	store := newLineRouteRuleStore()
	store.routes = map[string]string{lineRouteW: lineRouteW, lineRouteWFlash: lineRouteHH}
	store.rules = map[string]PPVideoLineRouteShortRule{lineRouteW: {TargetLineName: lineRouteHH, MaxSeconds: 15}}
	lines, err := lineRouteRuleService(store).GetPPVideoLineRoutesForAdmin(context.Background(), groupID)
	require.NoError(t, err)

	seen := map[string]PPVideoLineRouteLine{}
	for _, line := range lines {
		seen[line.LineName] = line
	}

	// A short rule alone: line 1 shows as "not switched" (empty), the rule shows its target and limit.
	short := seen[lineRouteW]
	require.Empty(t, short.TargetLineName)
	require.Equal(t, lineRouteHH, short.ShortTargetLineName)
	require.Equal(t, 15, short.MaxDurationSeconds)
	require.Equal(t, 1, short.ShortTargetAccounts)

	// An ordinary route has no short rule.
	plain := seen[lineRouteWFlash]
	require.Equal(t, lineRouteHH, plain.TargetLineName)
	require.Empty(t, plain.ShortTargetLineName)
	require.Zero(t, plain.MaxDurationSeconds)
}

// The target and the short rule of a line come from the same stored row, also when a line was renamed.
func TestLineRouteKeyedByCurrentNameKeepsTargetAndRuleTogether(t *testing.T) {
	t.Parallel()

	var renamed SeedanceHubLine
	for _, line := range SeedanceHubLines() {
		if len(line.LegacyNames) > 0 {
			renamed = line
			break
		}
	}
	require.NotEmpty(t, renamed.Name, "the line table has no renamed line to test with")
	legacy := renamed.LegacyNames[0]
	current := seedanceHubKey(renamed.Name)
	rule := PPVideoLineRouteShortRule{TargetLineName: lineRouteHH, MaxSeconds: 15}

	// Only the row saved under the earlier name: it applies to the line, rule included.
	require.Equal(t,
		map[string]PPVideoLineRouteShortRule{current: rule},
		ppVideoLineRouteKeyedByCurrentName(map[string]PPVideoLineRouteShortRule{legacy: rule}))

	// Both rows: the current one wins for the rule as well, even when it has none. The earlier row's
	// rule must not leak into the current row.
	require.Equal(t,
		map[string]PPVideoLineRouteShortRule{current: {}},
		ppVideoLineRouteKeyedByCurrentName(map[string]PPVideoLineRouteShortRule{legacy: rule, renamed.Name: {}}))
	require.Equal(t,
		map[string]string{current: "current target"},
		ppVideoLineRoutesFromStored(map[string]string{legacy: "old target", renamed.Name: "current target"}))
}
