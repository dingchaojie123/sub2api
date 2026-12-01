package service

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	maiTokenTestImage = "https://example.com/a.png"
	maiTokenTestVideo = "https://example.com/v.mp4"
)

func maiTokenTestURLs(base string, count int) string {
	urls := make([]string, 0, count)
	for i := 0; i < count; i++ {
		urls = append(urls, `"`+base+`?`+strings.Repeat("x", i+1)+`"`)
	}
	return "[" + strings.Join(urls, ",") + "]"
}

// The table is the single source of the seven models added 2026-11-30.
func TestMaiTokenModelTable(t *testing.T) {
	t.Parallel()

	type row struct {
		upstream, public string
		min, max         int
		resolutions      []string
		images, videos   int
		audios           int
	}
	want := []row{
		{MaiTokenSeedanceModel, MaiTokenSeedancePublicModel, 4, 30, []string{"480p"}, 30, 10, 10},
		{"sdj-2.0-fast", "Seedance2.0-fast", 5, 15, []string{"480p", "720p"}, 9, 3, 3},
		{"sdj-2.0-mini", "Seedance2.0-mini", 5, 15, []string{"480p", "720p"}, 9, 3, 3},
		{"sdj-2.0", "Seedance2.0", 5, 15, []string{"480p", "720p", "1080p", "4k"}, 9, 3, 3},
		{"sdj-2.5", "Seedance2.5", 5, 30, []string{"480p", "720p", "1080p", "4k"}, 30, 10, 10},
		{"sdj-2.5-flash", "Seedance2.5-flash-M", 5, 30, []string{"480p", "720p"}, 30, 10, 10},
		{"wan3.0-video", "wan3.0-video", 2, 30, []string{"480p", "720p", "1080p"}, 30, 10, 10},
		{"wan3.0-video-prime", "wan3.0-video-prime", 2, 30, []string{"480p", "720p", "1080p"}, 30, 10, 10},
	}
	require.Len(t, maiTokenModels, len(want))
	names := make([]string, 0, len(want))
	for i, w := range want {
		spec := maiTokenModels[i]
		require.Equal(t, w.upstream, spec.Upstream)
		require.Equal(t, w.public, spec.Public)
		require.Equal(t, w.min, spec.MinSeconds, w.public)
		require.Equal(t, w.max, spec.MaxSeconds, w.public)
		require.Equal(t, w.resolutions, spec.Resolutions, w.public)
		require.Equal(t, "480p", spec.DefaultResolution, w.public)
		require.Equal(t, []int{w.images, w.videos, w.audios}, []int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, w.public)
		names = append(names, w.public)

		// Either name finds the model; the upstream id is never what clients are shown.
		for _, name := range []string{w.upstream, w.public, " " + w.public + " "} {
			found, ok := maiTokenModelSpecFor(name)
			require.True(t, ok, name)
			require.Equal(t, w.public, found.Public, name)
		}
		if w.upstream == w.public {
			require.Equal(t, []string{w.public}, ppVideoMaiTokenModelAliases(w.public))
		} else {
			require.Equal(t, []string{w.public, w.upstream}, ppVideoMaiTokenModelAliases(w.upstream))
			// The Seedance models do not show the sdj id, which downstream filters drop.
			require.False(t, strings.HasPrefix(strings.ToLower(w.public), "sdj"), w.public)
		}
	}
	require.Equal(t, names, maiTokenModelNames())

	for _, name := range []string{"", "SDJ-2.0", "sdj-2.0-pro", "seedance2.0", "wan3.0-video-c3", "Seedance2.5-flash"} {
		_, ok := maiTokenModelSpecFor(name)
		require.False(t, ok, name)
	}

	// Every model shows up in the model list and account sync under its public name only.
	got := filterPPVideoPublicModelsForPlatform(PlatformMaiTokenSeedance, []string{"wan3.0-video-prime", "sdj-2.5", "sdj-2.5", "Seedance2.5", "gpt-image-2"})
	require.Equal(t, []string{"wan3.0-video-prime", "Seedance2.5"}, got)
	all := filterPPVideoPublicModelsForPlatform(PlatformMaiTokenSeedance,
		[]string{"sdtj-2.5-480p", "sdj-2.0-fast", "sdj-2.0-mini", "sdj-2.0", "sdj-2.5", "sdj-2.5-flash", "wan3.0-video", "wan3.0-video-prime", "gpt-image-2"})
	require.Equal(t, names, all)
}

func TestMaiTokenNewModelsNormalizeNativeRequests(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, body string
		want       string
		public     string
	}{
		{
			name:   "the upstream id is accepted, the length defaults to the model's minimum and the resolution to 480p",
			body:   `{"model":"sdj-2.0-fast","prompt":"x"}`,
			want:   `{"model":"sdj-2.0-fast","prompt":"x","duration":5,"resolution":"480p"}`,
			public: "Seedance2.0-fast",
		},
		{
			name:   "the public name is accepted and the upstream id is the only name sent",
			body:   `{"model":"Seedance2.0-mini","prompt":"x","duration":15,"resolution":"720P","ratio":"9:16"}`,
			want:   `{"model":"sdj-2.0-mini","prompt":"x","duration":15,"resolution":"720p","ratio":"9:16"}`,
			public: "Seedance2.0-mini",
		},
		{
			name:   "4k is sent in lower case",
			body:   `{"model":"Seedance2.0","prompt":"x","duration":10,"resolution":"4k","aspect_ratio":"1:1"}`,
			want:   `{"model":"sdj-2.0","prompt":"x","duration":10,"resolution":"4k","ratio":"1:1"}`,
			public: "Seedance2.0",
		},
		{
			name:   "2.5 takes up to 30 seconds",
			body:   `{"model":"Seedance2.5","prompt":"x","duration":30,"resolution":"1080p"}`,
			want:   `{"model":"sdj-2.5","prompt":"x","duration":30,"resolution":"1080p"}`,
			public: "Seedance2.5",
		},
		{
			name:   "2.5 flash has its own public name",
			body:   `{"model":"sdj-2.5-flash","prompt":"x","duration":6,"resolution":"720p","generate_audio":false}`,
			want:   `{"model":"sdj-2.5-flash","prompt":"x","duration":6,"resolution":"720p","generate_audio":false}`,
			public: "Seedance2.5-flash-M",
		},
		{
			name:   "wan starts at 2 seconds and keeps its own id",
			body:   `{"model":"wan3.0-video","prompt":"x"}`,
			want:   `{"model":"wan3.0-video","prompt":"x","duration":2,"resolution":"480p"}`,
			public: "wan3.0-video",
		},
		{
			name:   "wan prime at 1080p, the ratio is not checked for wan",
			body:   `{"model":"wan3.0-video-prime","prompt":"x","duration":30,"resolution":"1080p","ratio":"21:9"}`,
			want:   `{"model":"wan3.0-video-prime","prompt":"x","duration":30,"resolution":"1080p","ratio":"21:9"}`,
			public: "wan3.0-video-prime",
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, public, err := PreparePPVideoRequestBody(PlatformMaiTokenSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
			require.Equal(t, tc.public, public.Model)
			require.Equal(t, gjson.GetBytes(prepared, "model").String(), public.UpstreamModel)
			require.Equal(t, int64(gjson.GetBytes(prepared, "duration").Int())*1000, public.DurationMilliseconds)
			require.Equal(t, gjson.GetBytes(prepared, "resolution").String(), public.Resolution)

			// Billing reads the prepared body: the tier is the lower-case resolution.
			meta := PPVideoBillingMetadataFromRequest(PlatformMaiTokenSeedance, prepared)
			require.Equal(t, gjson.GetBytes(prepared, "resolution").String(), meta.VideoResolution)
			require.Equal(t, int(gjson.GetBytes(prepared, "duration").Int()), meta.RequestedDurationSeconds)
		})
	}
}

func TestMaiTokenNewModelsRejectInvalidRequests(t *testing.T) {
	t.Parallel()

	head := func(model string) string { return `{"model":"` + model + `","prompt":"x",` }
	for _, tc := range []struct{ name, body, want string }{
		{"fast has no 1080p", head("sdj-2.0-fast") + `"resolution":"1080p"}`, "resolution must be one of 480p, 720p"},
		{"mini has no 4k", head("Seedance2.0-mini") + `"resolution":"4k"}`, "resolution must be one of 480p, 720p"},
		{"flash has no 1080p", head("sdj-2.5-flash") + `"resolution":"1080p"}`, "resolution must be one of 480p, 720p"},
		{"wan has no 4k", head("wan3.0-video") + `"resolution":"4k"}`, "resolution must be one of 480p, 720p, 1080p"},
		{"the older model stays 480p only", head(MaiTokenSeedanceModel) + `"resolution":"720p"}`, "resolution must be 480p"},
		{"2.0 is not longer than 15 seconds", head("sdj-2.0") + `"duration":16}`, "duration must be an integer from 5 to 15 seconds"},
		{"2.0 is not shorter than 5 seconds", head("sdj-2.0-fast") + `"duration":4}`, "duration must be an integer from 5 to 15 seconds"},
		{"2.5 is not shorter than 5 seconds", head("sdj-2.5") + `"duration":4}`, "duration must be an integer from 5 to 30 seconds"},
		{"2.5 is not longer than 30 seconds", head("sdj-2.5") + `"duration":31}`, "duration must be an integer from 5 to 30 seconds"},
		{"wan is not shorter than 2 seconds", head("wan3.0-video") + `"duration":1}`, "duration must be an integer from 2 to 30 seconds"},
		{"wan is not longer than 30 seconds", head("wan3.0-video-prime") + `"duration":31}`, "duration must be an integer from 2 to 30 seconds"},
		{"ratio outside the opened five", head("sdj-2.0") + `"ratio":"21:9"}`, "ratio must be one of 16:9, 4:3, 1:1, 3:4, 9:16"},
		{"2.0 takes 9 images", head("sdj-2.0-fast") + `"referenceImages":` + maiTokenTestURLs(maiTokenTestImage, 10) + `}`, "at most 9 reference images"},
		{"2.0 takes 3 videos", head("sdj-2.0-mini") + `"referenceVideos":` + maiTokenTestURLs(maiTokenTestVideo, 4) + `}`, "at most 3 reference videos"},
		{"2.0 takes 3 audios", head("sdj-2.0") + `"referenceAudios":` + maiTokenTestURLs("https://example.com/a.mp3", 4) + `}`, "at most 3 reference audios"},
		{"2.5 takes 30 images", head("sdj-2.5") + `"referenceImages":` + maiTokenTestURLs(maiTokenTestImage, 31) + `}`, "at most 30 reference images"},
		{"wan takes 10 videos", head("wan3.0-video") + `"referenceVideos":` + maiTokenTestURLs(maiTokenTestVideo, 11) + `}`, "at most 10 reference videos"},
		{"the new models offer no frames", head("sdj-2.0") + `"first_image":"` + maiTokenTestImage + `"}`, "does not support first/last frames"},
		{"wan offers no frames", head("wan3.0-video") + `"references":[{"type":"image","role":"first_frame","source":"` + maiTokenTestImage + `"}]}`, "does not support first/last frames"},
		{"another model", head("sdj-2.0-pro") + `"duration":5}`, "model must be one of"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformMaiTokenSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.Error(t, err)
			require.ErrorContains(t, err, tc.want)
		})
	}

	// The older model keeps its frames.
	prepared, _, err := PreparePPVideoRequestBody(PlatformMaiTokenSeedance, PPVideoOperationGeneric,
		[]byte(head(MaiTokenSeedanceModel)+`"first_image":"`+maiTokenTestImage+`"}`))
	require.NoError(t, err)
	require.Equal(t, maiTokenTestImage, gjson.GetBytes(prepared, "first_image").String())
}

func TestMaiTokenNewModelsAcceptTheirReferenceLimits(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		model                  string
		images, videos, audios int
	}{
		{"sdj-2.0-fast", 9, 3, 3},
		{"sdj-2.0-mini", 9, 3, 3},
		{"sdj-2.0", 9, 3, 3},
		{"sdj-2.5", 30, 10, 10},
		{"sdj-2.5-flash", 30, 10, 10},
		{"wan3.0-video", 30, 10, 10},
		{"wan3.0-video-prime", 30, 10, 10},
	} {
		body := `{"model":"` + tc.model + `","prompt":"x","referenceImages":` + maiTokenTestURLs(maiTokenTestImage, tc.images) +
			`,"referenceVideos":` + maiTokenTestURLs(maiTokenTestVideo, tc.videos) +
			`,"referenceAudios":` + maiTokenTestURLs("https://example.com/a.mp3", tc.audios) + `}`
		prepared, public, err := PreparePPVideoRequestBody(PlatformMaiTokenSeedance, PPVideoOperationGeneric, []byte(body))
		require.NoError(t, err, tc.model)
		require.True(t, public.HasImage, tc.model)
		require.Len(t, gjson.GetBytes(prepared, "referenceImages").Array(), tc.images, tc.model)
	}
}

func TestMaiTokenNewModelsCapabilitiesAndQuote(t *testing.T) {
	t.Parallel()

	fast := PPVideoCapabilitiesForModel(PlatformMaiTokenSeedance, "Seedance2.0-fast")
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 15}, fast.Duration)
	require.Equal(t, []string{"480p", "720p"}, fast.Resolutions)
	require.Equal(t, []string{"16:9", "4:3", "1:1", "3:4", "9:16"}, fast.Ratios)
	require.Equal(t, []int{9, 3, 3}, []int{*fast.Assets.ReferenceImages, *fast.Assets.ReferenceVideos, *fast.Assets.ReferenceAudios})
	require.False(t, *fast.Assets.FirstLastFrame)

	full := PPVideoCapabilitiesForModel(PlatformMaiTokenSeedance, "sdj-2.5")
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 30}, full.Duration)
	require.Equal(t, []string{"480p", "720p", "1080p", "4k"}, full.Resolutions)

	wan := PPVideoCapabilitiesForModel(PlatformMaiTokenSeedance, "wan3.0-video")
	require.Equal(t, &PPVideoDurationRange{Min: 2, Max: 30}, wan.Duration)
	require.Equal(t, []string{"480p", "720p", "1080p"}, wan.Resolutions)
	require.Empty(t, wan.Ratios)

	// The older model is unchanged.
	old := PPVideoCapabilitiesForModel(PlatformMaiTokenSeedance, MaiTokenSeedancePublicModel)
	require.Equal(t, &PPVideoDurationRange{Min: 4, Max: 30}, old.Duration)
	require.Equal(t, []string{"480p"}, old.Resolutions)
	require.Empty(t, old.Ratios)
	require.True(t, *old.Assets.FirstLastFrame)

	require.Nil(t, PPVideoCapabilitiesForModel(PlatformMaiTokenSeedance, "other").Duration)

	// The price estimate enforces the same limits as the submission.
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformMaiTokenSeedance, "Seedance2.0", "", 10)
	require.True(t, ok)
	require.Equal(t, "480p", resolution)
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformMaiTokenSeedance, "sdj-2.5", "4k", 30)
	require.True(t, ok)
	require.Equal(t, "4k", resolution)
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformMaiTokenSeedance, "wan3.0-video-prime", "1080p", 2)
	require.True(t, ok)
	require.Equal(t, "1080p", resolution)
	for _, tc := range []struct {
		model, resolution string
		seconds           int
	}{
		{"Seedance2.0-fast", "1080p", 10},
		{"Seedance2.0", "720p", 4},
		{"Seedance2.0", "720p", 16},
		{"wan3.0-video", "4k", 10},
		{"wan3.0-video", "720p", 1},
		{MaiTokenSeedancePublicModel, "720p", 10},
		{"other", "720p", 10},
	} {
		_, ok = normalizeMediaQuoteVideoSpec(PlatformMaiTokenSeedance, tc.model, tc.resolution, tc.seconds)
		require.False(t, ok, "%+v", tc)
	}
}

func TestMaiTokenNewModelsHubLines(t *testing.T) {
	t.Parallel()

	wantLines := map[string]string{
		"Seedance2.0-fast":    "Seedance2.0--480p/720p--fast--按秒--M",
		"Seedance2.0-mini":    "Seedance2.0--480p/720p--mini--按秒--M",
		"Seedance2.0":         "Seedance2.0--480p/720p/1080p/4k--按秒--M",
		"Seedance2.5":         "Seedance2.5--480p/720p/1080p/4k--按秒--M",
		"Seedance2.5-flash-M": "Seedance2.5--480p/720p--flash--按秒--M",
	}
	for model, name := range wantLines {
		line, ok := SeedanceHubLineByName(name)
		require.True(t, ok, name)
		require.Equal(t, PlatformMaiTokenSeedance, line.Platform, name)
		require.Equal(t, model, line.Model, name)
		require.Equal(t, BillingModeVideo, line.Billing, name)
		require.False(t, line.Hidden, name)

		// The platform's own names still find the line inside the hub group.
		spec, ok := maiTokenModelSpecFor(model)
		require.True(t, ok)
		byUpstream, ok := SeedanceHubLineFor(PlatformMaiTokenSeedance, spec.Upstream)
		require.True(t, ok, spec.Upstream)
		require.Equal(t, name, byUpstream.Name)

		resolved, rewritten, err := ResolveSeedanceHubRequest([]byte(`{"model":"` + name + `","prompt":"p"}`))
		require.NoError(t, err)
		require.Equal(t, PlatformMaiTokenSeedance, resolved.Platform)
		require.Equal(t, model, gjson.GetBytes(rewritten, "model").String())

		// The hub reports the model's own limits.
		capabilities := PPVideoCapabilitiesForModel(PlatformSeedanceHub, name)
		require.Equal(t, &PPVideoDurationRange{Min: spec.MinSeconds, Max: spec.MaxSeconds}, capabilities.Duration, name)
		require.Equal(t, spec.Resolutions, capabilities.Resolutions, name)
	}

	// The wan models are not Seedance models and have no hub line.
	for _, name := range []string{"wan3.0-video", "wan3.0-video-prime"} {
		_, ok := SeedanceHubLineByName(name)
		require.False(t, ok, name)
	}
}

// Prices are one tier per resolution; a channel price saved under the upstream id is found as well.
func TestCalculatePPVideoCostPricesMaiTokenModelsPerResolution(t *testing.T) {
	t.Parallel()

	price := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name       string
		configured string
		model      string // as the prepared body carries it: the upstream id
		resolution string
		seconds    int64
		unit       float64
	}{
		{"fast 720p under the public name", "Seedance2.0-fast", "sdj-2.0-fast", "720p", 10, 0.5},
		{"fast 480p under the upstream id", "sdj-2.0-fast", "sdj-2.0-fast", "480p", 5, 0.4},
		{"2.0 4k", "Seedance2.0", "sdj-2.0", "4k", 5, 4},
		{"2.5 1080p", "Seedance2.5", "sdj-2.5", "1080p", 8, 3},
		{"flash 720p", "Seedance2.5-flash-M", "sdj-2.5-flash", "720p", 6, 0.7},
		{"wan 1080p", "wan3.0-video", "wan3.0-video", "1080p", 5, 1.2},
		{"wan prime 720p", "wan3.0-video-prime", "wan3.0-video-prime", "720p", 5, 1.2},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			groupID := int64(105)
			apiKey := &APIKey{
				GroupID: &groupID,
				Group:   &Group{ID: groupID, Platform: PlatformMaiTokenSeedance, RateMultiplier: 1},
			}
			svc := &OpenAIGatewayService{
				billingService: newTestBillingService(),
				resolver: newPPVideoResolverWithChannel(t, groupID, PlatformMaiTokenSeedance, []ChannelModelPricing{{
					Platform:    PlatformMaiTokenSeedance,
					Models:      []string{tc.configured},
					BillingMode: BillingModeVideo,
					Intervals: []PricingInterval{
						{TierLabel: "480p", PerRequestPrice: price(0.4)},
						{TierLabel: "720p", PerRequestPrice: price(0.5)},
						{TierLabel: "1080p", PerRequestPrice: price(3)},
						{TierLabel: "4k", PerRequestPrice: price(4)},
					},
				}}),
			}
			// The tiers above are shared by every case; the expectation picks the one of the resolution.
			wantUnit := map[string]float64{"480p": 0.4, "720p": 0.5, "1080p": 3, "4k": 4}[tc.resolution]

			cost, err := svc.CalculatePPVideoCost(context.Background(), apiKey, nil, &Account{}, PPVideoBillingMetadata{
				Platform:                      PlatformMaiTokenSeedance,
				Model:                         tc.model,
				RequestedDurationMilliseconds: tc.seconds * 1000,
				VideoResolution:               tc.resolution,
				VideoCount:                    1,
			})

			require.NoError(t, err)
			require.InDelta(t, wantUnit, cost.BillingUnitPrice, 1e-12)
			require.InDelta(t, wantUnit*float64(tc.seconds), cost.TotalCost, 1e-9)
		})
	}
}

// Wan bills the reference video seconds as well. The hold covers the output only; when the task
// completes, the upstream's billing_seconds (reference + output, each rounded up) is settled, the
// part beyond the hold being taken from the balance as an extra cost.
func TestMaiTokenWanSettlesReferenceVideoSecondsBeyondTheHold(t *testing.T) {
	t.Parallel()

	task := &PPVideoTask{
		Platform:               PlatformMaiTokenSeedance,
		Model:                  "wan3.0-video",
		VideoCount:             1,
		BillingFormula:         PPVideoBillingFormulaPerSecond,
		BillingUnitPrice:       0.6,
		EstimatedTotalCost:     3, // 5 output seconds x 0.6, held at submission
		HoldAmount:             3,
		ProviderBillingSeconds: 12, // 5 output + 7 reference seconds
	}

	actual := ppVideoActualSettlementCost(task)
	require.InDelta(t, 7.2, actual, 1e-9)
	// The capture of the hold is capped at the hold; the rest is the extra balance cost.
	captured := ppVideoBalanceCaptureAmount(task, actual)
	require.InDelta(t, 3, captured, 1e-9)
	require.InDelta(t, 4.2, actual-captured, 1e-9)

	// Without reference videos the settlement is exactly the hold.
	task.ProviderBillingSeconds = 5
	actual = ppVideoActualSettlementCost(task)
	require.InDelta(t, 3, actual, 1e-9)
	require.InDelta(t, 0, actual-ppVideoBalanceCaptureAmount(task, actual), 1e-9)

	// The task is not settled until the upstream reports the billing seconds.
	require.Error(t, validatePPVideoSuccessfulSettlement(&PPVideoSettlementInput{
		Task:    &PPVideoTask{Platform: PlatformMaiTokenSeedance, TaskID: "t1"},
		APIKey:  &APIKey{},
		Account: &Account{},
	}))
}

// The limits of the uploaded files are the model's own; the canonical body names the upstream id.
func TestMaiTokenMultipartLimitsFollowTheModel(t *testing.T) {
	t.Parallel()

	uploads := func(field string, count int) *MaiTokenMultipartSubmission {
		result := &MaiTokenMultipartSubmission{}
		for i := 0; i < count; i++ {
			result.Uploads = append(result.Uploads, MaiTokenUpload{FieldName: field})
		}
		return result
	}
	for _, tc := range []struct {
		name    string
		json    string
		field   string
		count   int
		wantErr string
	}{
		{"2.0 takes 9 files", `{"model":"sdj-2.0-fast","prompt":"x"}`, "referenceImages", 9, ""},
		{"2.0 refuses a 10th file", `{"model":"sdj-2.0-fast","prompt":"x"}`, "referenceImages", 10, "at most 9 reference images"},
		{"2.5 takes 30 files", `{"model":"sdj-2.5","prompt":"x"}`, "referenceImages", 30, ""},
		{"2.5 refuses a 31st file", `{"model":"sdj-2.5","prompt":"x"}`, "referenceImages", 31, "at most 30 reference images"},
		{"the new models take no first frame file", `{"model":"sdj-2.0","prompt":"x"}`, "first_image", 1, "does not support first/last frames"},
		{"the older model takes a first frame file", `{"model":"` + MaiTokenSeedanceModel + `","prompt":"x"}`, "first_image", 1, ""},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateMaiTokenMultipartUploads(&PPVideoSubmissionBody{JSON: []byte(tc.json), Multipart: uploads(tc.field, tc.count)})
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
