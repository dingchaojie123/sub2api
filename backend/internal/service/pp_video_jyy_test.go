package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	// Upstream ids (the exact spelling) and the public names clients see.
	jyyTestFast480       = "全能2.0-fast-480p-jyy-v"
	jyyTestFast720       = "全能2.0-fast-720p-jyy-v"
	jyyTestMini480       = "全能2.0-mini-480p-jyy-v"
	jyyTestMini720       = "全能2.0-mini-720p-jyy-v"
	jyyTestFast480Public = "Seedance2.0-JYY-fast-480p"
	jyyTestFast720Public = "Seedance2.0-JYY-fast-720p"
	jyyTestMini480Public = "Seedance2.0-JYY-mini-480p"
	jyyTestMini720Public = "Seedance2.0-JYY-mini-720p"
	jyyTestMedia         = "https://example.com/1.png"
)

func TestJYYSeedanceModelTable(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{jyyTestFast480Public, jyyTestFast720Public, jyyTestMini480Public, jyyTestMini720Public}, jyyModelNames())
	require.Len(t, jyySeedanceModels, 4)

	// Each model has exactly the resolution that is part of its id.
	wantResolution := map[string]string{
		jyyTestFast480: "480p", jyyTestFast720: "720p", jyyTestMini480: "480p", jyyTestMini720: "720p",
	}
	seen := make(map[string]string)
	for _, spec := range jyySeedanceModels {
		for _, name := range []string{spec.Name, spec.publicName()} {
			key := strings.ToLower(name)
			owner, dup := seen[key]
			require.False(t, dup, "name %q is used by %q and %q", name, owner, spec.Name)
			seen[key] = spec.Name
		}
		require.Contains(t, strings.ToLower(spec.publicName()), "seedance", spec.Name)
		require.NotEqual(t, spec.Name, spec.publicName(), spec.Name)
		require.True(t, spec.ForwardResolution, spec.Name)
		require.False(t, spec.FirstLastFrame, spec.Name)
		resolution, ok := wantResolution[spec.Name]
		require.True(t, ok, "no expected resolution for %q", spec.Name)
		require.Equal(t, []string{resolution}, spec.Resolutions, spec.Name)
		require.Equal(t, resolution, spec.defaultResolution(), spec.Name)
		require.Contains(t, spec.Name, resolution, spec.Name)
		require.Equal(t, "images", spec.imageField(), spec.Name)
		require.Equal(t, "videos", spec.videoField(), spec.Name)
		require.Equal(t, "audios", spec.audioField(), spec.Name)
		require.Equal(t, "ratio", spec.ratioField(), spec.Name)
		require.Equal(t, 4, spec.MinSeconds, spec.Name)
		require.Equal(t, 15, spec.MaxSeconds, spec.Name)
		require.Equal(t, []int{9, 3, 3}, []int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, spec.Name)
	}

	mini, ok := jyyModelSpecFor(strings.ToUpper(jyyTestMini480Public))
	require.True(t, ok)
	require.Equal(t, jyyTestMini480, mini.Name)
	fast, ok := jyyModelSpecFor(jyyTestFast720)
	require.True(t, ok)
	require.Equal(t, jyyTestFast720Public, fast.publicName())
}

func TestJYYSeedanceModelListAndRouting(t *testing.T) {
	t.Parallel()

	require.True(t, IsPPVideoPlatform(PlatformJYYSeedance))
	require.True(t, IsPPVideoUnifiedPlatform(PlatformJYYSeedance))
	require.True(t, IsAllowedQuotaPlatform(PlatformJYYSeedance))
	require.True(t, IsSeedanceHubMemberPlatform(PlatformJYYSeedance))
	require.True(t, PPVideoGroupServesPlatform(PlatformSeedanceHub, PlatformJYYSeedance))

	for _, model := range []string{
		jyyTestFast480, jyyTestFast720, jyyTestMini480, jyyTestMini720,
		jyyTestFast480Public, jyyTestFast720Public, jyyTestMini480Public, jyyTestMini720Public,
	} {
		require.True(t, ppVideoModelBelongsToPlatform(PlatformJYYSeedance, model), model)
		require.False(t, ppVideoModelKnownForeignToPlatform(PlatformJYYSeedance, model), model)
	}
	require.False(t, ppVideoModelBelongsToPlatform(PlatformJYYSeedance, "other"))
	require.True(t, ppVideoModelKnownForeignToPlatform(PlatformXMSeedance, jyyTestFast480Public))
	require.True(t, ppVideoModelKnownForeignToPlatform(PlatformV6KSeedance, jyyTestMini720Public))

	require.Equal(t, []string{jyyTestFast480Public, jyyTestMini720Public},
		filterPPVideoPublicModelsForPlatform(PlatformJYYSeedance, []string{jyyTestFast480, jyyTestFast480Public, "other", jyyTestMini720}))
	require.Equal(t, jyyTestMini480Public, PPVideoPublicModelName(PlatformJYYSeedance, jyyTestMini480))
	require.Equal(t, "other", PPVideoPublicModelName(PlatformJYYSeedance, "other"))
}

func TestJYYSeedanceModelSyncUsesLocalTable(t *testing.T) {
	t.Parallel()

	models, err := (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformJYYSeedance, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"},
	})
	require.NoError(t, err)
	require.Equal(t, jyyModelNames(), models)

	_, err = (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformJYYSeedance, Type: AccountTypeAPIKey,
	})
	require.Error(t, err)
}

func TestJYYSeedanceUpstreamPathsHeadersAndResponses(t *testing.T) {
	t.Parallel()

	createPath, err := PPVideoUpstreamPath(PlatformJYYSeedance, PPVideoOperationGeneric, "")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos", createPath)
	statusPath, err := PPVideoStatusUpstreamPath(PlatformJYYSeedance, PPVideoOperationGeneric, "task/one")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/task%2Fone", statusPath)

	headers, err := PPVideoRequestHeaders(PlatformJYYSeedance, "jyy-key")
	require.NoError(t, err)
	require.Equal(t, "Bearer jyy-key", headers.Get("Authorization"))
	require.Empty(t, headers.Get("Idempotency-Key"))

	// The document gives the result as a direct address and no /content endpoint, so the platform is
	// delivered like the direct-link platforms.
	require.False(t, ppVideoTaskUsesAuthenticatedContent(PlatformJYYSeedance))
	require.True(t, PPVideoTaskCanStreamContent(PlatformJYYSeedance))

	for _, tc := range []struct{ body, want string }{
		{`{"id":"task_1","status":"pending"}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"processing","progress":40}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"completed","progress":100,"video_url":"https://example.com/result.mp4"}`, PPVideoTaskStatusSucceeded},
		{`{"id":"task_1","status":"failed","error":{"code":"generation_failed","message":"generation failed"}}`, PPVideoTaskStatusFailed},
	} {
		parsed, err := ParsePPVideoResponse(PlatformJYYSeedance, []byte(tc.body))
		require.NoError(t, err, tc.body)
		require.Equal(t, "task_1", parsed.TaskID, tc.body)
		require.Equal(t, tc.want, parsed.Status, tc.body)
	}
}

func TestJYYSeedancePublicResponse(t *testing.T) {
	t.Parallel()

	public := PPVideoPublicRequest{Model: jyyTestFast720}
	raw := `{"id":"task_1","object":"video","model":"` + jyyTestFast720 + `","status":"completed","progress":100,` +
		`"video_url":"https://example.com/result.mp4","result":{"video_url":"https://example.com/result.mp4"},` +
		`"completed_at":1776843803,"processing_time":300,"cost":4.29,"final_cost":4.29,"price":5,"usage":{"total_tokens":1}}`
	parsed, err := ParsePPVideoResponse(PlatformJYYSeedance, []byte(raw))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformJYYSeedance, []byte(raw), public, parsed)
	require.Equal(t, "succeeded", gjson.GetBytes(normalized, "status").String())
	require.Equal(t, jyyTestFast720Public, gjson.GetBytes(normalized, "model").String())
	// Direct-link platform: the finished video's address is the one the upstream reported.
	require.Equal(t, "https://example.com/result.mp4", gjson.GetBytes(normalized, "video_url").String())
	for _, field := range []string{"cost", "final_cost", "price"} {
		require.False(t, gjson.GetBytes(normalized, field).Exists(), field)
	}
	require.NotContains(t, string(normalized), "全能")

	// An address reported while the task is still running is not exposed.
	running := `{"id":"task_1","model":"` + jyyTestFast720 + `","status":"processing","progress":40,"video_url":"https://example.com/early.mp4"}`
	parsed, err = ParsePPVideoResponse(PlatformJYYSeedance, []byte(running))
	require.NoError(t, err)
	normalized = NormalizePPVideoPublicResponse(PlatformJYYSeedance, []byte(running), public, parsed)
	require.False(t, gjson.GetBytes(normalized, "video_url").Exists())
	require.NotContains(t, string(normalized), "early.mp4")
}

func TestJYYSeedanceNormalizesNativeRequest(t *testing.T) {
	t.Parallel()

	const (
		a  = "https://example.com/a.png"
		v  = "https://example.com/v.mp4"
		au = "https://example.com/au.mp3"
	)
	for _, tc := range []struct{ name, body, want string }{
		{
			name: "the resolution may be left out: the model's own resolution is sent",
			body: `{"model":"` + jyyTestFast480Public + `","prompt":"x","duration":6}`,
			want: `{"model":"` + jyyTestFast480 + `","prompt":"x","seconds":6,"resolution":"480p"}`,
		},
		{
			name: "the upstream id is accepted; seconds as a string; the ratio is sent under both documented names",
			body: `{"model":"` + jyyTestMini720 + `","prompt":"x","seconds":"6","aspect_ratio":"9:16","resolution":"720p"}`,
			want: `{"model":"` + jyyTestMini720 + `","prompt":"x","seconds":6,"resolution":"720p","ratio":"9:16","aspect_ratio":"9:16"}`,
		},
		{
			name: "equal ratio aliases agree",
			body: `{"model":"` + jyyTestMini480Public + `","prompt":"x","duration":4,"ratio":"21:9","aspect_ratio":"21:9"}`,
			want: `{"model":"` + jyyTestMini480 + `","prompt":"x","seconds":4,"resolution":"480p","ratio":"21:9","aspect_ratio":"21:9"}`,
		},
		{
			name: "references are sent under the upstream's array names, in order",
			body: `{"model":"` + jyyTestFast720Public + `","prompt":"x","duration":15,"images":["` + a + `","` + a + `?2"],"videos":["` + v + `"],"audio_urls":["` + au + `"]}`,
			want: `{"model":"` + jyyTestFast720 + `","prompt":"x","seconds":15,"resolution":"720p","images":["` + a + `","` + a + `?2"],"videos":["` + v + `"],"audios":["` + au + `"]}`,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, _, err := PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
		})
	}
}

func TestJYYSeedancePublicRequestAndBillingMetadata(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ model, upstream, resolution string }{
		{jyyTestFast480Public, jyyTestFast480, "480p"},
		{jyyTestFast720, jyyTestFast720, "720p"},
		{jyyTestMini480Public, jyyTestMini480, "480p"},
		{jyyTestMini720Public, jyyTestMini720, "720p"},
	} {
		prepared, public, err := PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, []byte(
			`{"model":"`+tc.model+`","prompt":"x","duration":12,"resolution":"`+tc.resolution+`","images":["`+jyyTestMedia+`"]}`))
		require.NoError(t, err, tc.model)
		name, ok := ppVideoJYYPublicModel(tc.upstream)
		require.True(t, ok, tc.upstream)
		require.Equal(t, name, public.Model)
		require.Equal(t, tc.upstream, public.UpstreamModel)
		require.Equal(t, tc.upstream, gjson.GetBytes(prepared, "model").String())
		require.Equal(t, int64(12000), public.DurationMilliseconds)
		require.Equal(t, 1, public.VideoCount)
		require.Equal(t, tc.resolution, public.Resolution)
		require.True(t, public.HasImage)

		meta := PPVideoBillingMetadataFromRequest(PlatformJYYSeedance, prepared)
		require.Equal(t, PlatformJYYSeedance, meta.Platform)
		require.Equal(t, tc.upstream, meta.Model)
		require.Equal(t, 12, meta.RequestedDurationSeconds)
		require.Equal(t, tc.resolution, meta.VideoResolution)
	}
}

func TestJYYSeedanceRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	const ref = `"` + jyyTestMedia + `"`
	fast480 := `{"model":"` + jyyTestFast480Public + `","prompt":"x",`
	mini720 := `{"model":"` + jyyTestMini720Public + `","prompt":"x",`
	for _, tc := range []struct{ name, body, want string }{
		{"missing model", `{"prompt":"x","duration":5}`, "model is required"},
		{"unknown model", `{"model":"nope","prompt":"x","duration":5}`, "is not available"},
		{"missing prompt", `{"model":"` + jyyTestFast480Public + `","duration":5}`, "prompt is required"},
		{"missing duration", fast480 + `"resolution":"480p"}`, "duration is required"},
		{"below 4 s", fast480 + `"duration":3}`, "from 4 to 15 seconds"},
		{"above 15 s", fast480 + `"duration":16}`, "from 4 to 15 seconds"},
		{"automatic duration", fast480 + `"duration":-1}`, "from 4 to 15 seconds"},
		{"fractional duration", fast480 + `"duration":5.5}`, "integer"},
		{"ratio outside the set", fast480 + `"duration":5,"ratio":"5:4"}`, "ratio must be one of"},
		{"ratio that is not a string", fast480 + `"duration":5,"ratio":1}`, "must be a string"},
		{"ratio aliases disagree", fast480 + `"duration":5,"ratio":"16:9","aspect_ratio":"9:16"}`, "must have the same value"},
		{"480p model refuses 720p", fast480 + `"duration":5,"resolution":"720p"}`, "resolution must be 480p"},
		{"720p model refuses 480p", mini720 + `"duration":5,"resolution":"480p"}`, "resolution must be 720p"},
		{"720p model refuses 1080p", mini720 + `"duration":5,"resolution":"1080p"}`, "resolution must be 720p"},
		{"size is not offered", fast480 + `"duration":5,"size":"1280x720"}`, "does not support size"},
		{"omni_reference_task_type is not offered", fast480 + `"duration":5,"omni_reference_task_type":"reference"}`, "omni_reference_task_type"},
		{"too many images", fast480 + `"duration":5,"images":[` + repeatedJijiuItems(ref, 10) + `]}`, "at most 9 reference images"},
		{"too many videos", fast480 + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference videos"},
		{"too many audios", fast480 + `"duration":5,"audios":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference audios"},
		{"first frame", fast480 + `"duration":5,"first_frame":` + ref + `}`, "does not support first or last frames"},
		{"seed", fast480 + `"duration":5,"seed":1}`, "does not support seed"},
		{"generate_audio", fast480 + `"duration":5,"generate_audio":true}`, "does not support generate_audio"},
		{"assets on v1", fast480 + `"duration":5,"assets":[{"type":"image","url":` + ref + `}]}`, "unified v2 endpoint"},
		{"plain http media", fast480 + `"duration":5,"images":["http://example.com/1.png"]}`, "must be a public HTTPS URL"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.ErrorContains(t, err, tc.want)
		})
	}

	// The documented upper limits are accepted.
	body := fast480 + `"duration":15,"resolution":"480p","images":[` + repeatedJijiuItems(ref, 9) + `],"videos":[` + repeatedJijiuItems(ref, 3) +
		`],"audios":[` + repeatedJijiuItems(ref, 3) + `]}`
	_, _, err := PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, []byte(body))
	require.NoError(t, err)
}

func TestTranslatePPVideoUnifiedRequestToJYY(t *testing.T) {
	t.Parallel()

	translated, err := TranslatePPVideoUnifiedRequest(PlatformJYYSeedance, []byte(`{
		"model": "`+jyyTestFast720Public+`",
		"prompt": "@image1 在街道上与@image2 对话",
		"duration": 5,
		"resolution": "720p",
		"ratio": "16:9",
		"assets": [
			{"type": "image", "name": "person.jpg", "url": "https://cdn.example.com/person.jpg"},
			{"type": "image", "url": "https://cdn.example.com/other.jpg"},
			{"type": "video", "url": "https://cdn.example.com/clip.mp4"},
			{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
		]
	}`))
	require.NoError(t, err)
	prepared, _, err := PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, translated)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model": "`+jyyTestFast720+`",
		"prompt": "@image1 在街道上与@image2 对话",
		"seconds": 5,
		"resolution": "720p",
		"ratio": "16:9",
		"aspect_ratio": "16:9",
		"images": ["https://cdn.example.com/person.jpg", "https://cdn.example.com/other.jpg"],
		"videos": ["https://cdn.example.com/clip.mp4"],
		"audios": ["https://cdn.example.com/voice.mp3"]
	}`, string(prepared))

	for _, tc := range []struct{ name, body, want string }{
		{"no frames", `{"model":"` + jyyTestFast720Public + `","prompt":"x","duration":5,"assets":[{"type":"image","role":"first_frame","url":"https://cdn.example.com/a.png"}]}`, "first_frame"},
		{"no audio switch", `{"model":"` + jyyTestFast720Public + `","prompt":"x","duration":5,"generate_audio":true}`, "generate_audio"},
		{"no seed", `{"model":"` + jyyTestFast720Public + `","prompt":"x","duration":5,"seed":7}`, "seed"},
		{"prompt is required", `{"model":"` + jyyTestFast720Public + `","duration":5}`, "prompt"},
		{"duration is required", `{"model":"` + jyyTestFast720Public + `","prompt":"x"}`, "duration"},
		{"model is required", `{"prompt":"x","duration":5}`, "model"},
	} {
		_, err := TranslatePPVideoUnifiedRequest(PlatformJYYSeedance, []byte(tc.body))
		require.ErrorContains(t, err, tc.want, tc.name)
	}

	// Rules that live in the native normalizer apply to v2 requests as well.
	for _, tc := range []struct{ name, body, want string }{
		{"duration out of range", `{"model":"` + jyyTestFast480Public + `","prompt":"x","duration":16}`, "from 4 to 15 seconds"},
		{"resolution outside the model", `{"model":"` + jyyTestMini480Public + `","prompt":"x","duration":5,"resolution":"720p"}`, "resolution must be 480p"},
	} {
		translated, err := TranslatePPVideoUnifiedRequest(PlatformJYYSeedance, []byte(tc.body))
		require.NoError(t, err, tc.name)
		_, _, err = PreparePPVideoRequestBody(PlatformJYYSeedance, PPVideoOperationGeneric, translated)
		require.ErrorContains(t, err, tc.want, tc.name)
	}
}

func TestUnifiedJYYRequestMatchesNativeRequest(t *testing.T) {
	t.Parallel()

	requireUnifiedMatchesNative(t, PlatformJYYSeedance,
		`{
			"model": "`+jyyTestMini480Public+`",
			"prompt": "夕阳下的海边，一只猫沿沙滩奔跑",
			"duration": 8,
			"resolution": "480p",
			"ratio": "9:16",
			"assets": [
				{"type": "image", "name": "cat.png", "url": "https://cdn.example.com/cat.png"},
				{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
			]
		}`,
		`{
			"model": "`+jyyTestMini480Public+`",
			"prompt": "夕阳下的海边，一只猫沿沙滩奔跑",
			"duration": 8,
			"resolution": "480p",
			"ratio": "9:16",
			"images": ["https://cdn.example.com/cat.png"],
			"audios": ["https://cdn.example.com/voice.mp3"]
		}`,
	)
}

func TestJYYSeedanceCapabilitiesQuoteAndHubLines(t *testing.T) {
	t.Parallel()

	fast := PPVideoCapabilitiesForModel(PlatformJYYSeedance, jyyTestFast480Public)
	require.Equal(t, &PPVideoDurationRange{Min: 4, Max: 15}, fast.Duration)
	require.Equal(t, []string{"480p"}, fast.Resolutions)
	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}, fast.Ratios)
	require.Equal(t, []int{9, 3, 3}, []int{*fast.Assets.ReferenceImages, *fast.Assets.ReferenceVideos, *fast.Assets.ReferenceAudios})
	require.False(t, *fast.Assets.FirstLastFrame)
	require.False(t, *fast.GenerateAudio)

	mini := PPVideoCapabilitiesForModel(PlatformJYYSeedance, jyyTestMini720)
	require.Equal(t, []string{"720p"}, mini.Resolutions)
	require.Nil(t, PPVideoCapabilitiesForModel(PlatformJYYSeedance, "other").Duration)

	// The price estimate enforces the same limits as the submission.
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformJYYSeedance, jyyTestFast480Public, "", 10)
	require.True(t, ok)
	require.Equal(t, "480p", resolution)
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformJYYSeedance, jyyTestMini720, "720p", 15)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)
	for _, tc := range []struct {
		model, resolution string
		seconds           int
	}{
		{jyyTestFast480Public, "720p", 10},
		{jyyTestMini720Public, "480p", 10},
		{jyyTestFast720Public, "720p", 3},
		{jyyTestFast720Public, "720p", 16},
		{"other", "720p", 10},
	} {
		_, ok = normalizeMediaQuoteVideoSpec(PlatformJYYSeedance, tc.model, tc.resolution, tc.seconds)
		require.False(t, ok, "%+v", tc)
	}
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformSeedanceHub, "Seedance2.0--720p--全能fast--按次--JYY", "720p", 10)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)

	// Every model of the table is one visible per-request line of the aggregate group, tag JYY.
	wantNames := map[string]string{
		jyyTestFast480: "Seedance2.0--480p--全能fast--按次--JYY",
		jyyTestFast720: "Seedance2.0--720p--全能fast--按次--JYY",
		jyyTestMini480: "Seedance2.0--480p--全能mini--按次--JYY",
		jyyTestMini720: "Seedance2.0--720p--全能mini--按次--JYY",
	}
	count := 0
	for _, line := range SeedanceHubLines() {
		if line.Platform != PlatformJYYSeedance {
			continue
		}
		count++
		spec, found := jyyModelSpecFor(line.Model)
		require.True(t, found, line.Name)
		require.Equal(t, spec.publicName(), line.Model, line.Name)
		require.Equal(t, wantNames[spec.Name], line.Name)
		require.Equal(t, BillingModePerRequest, line.Billing, line.Name)
		require.False(t, line.Hidden, line.Name)
		for _, name := range []string{line.Name, line.Model, spec.Name} {
			byName, found := SeedanceHubLineByName(name)
			require.True(t, found, name)
			require.Equal(t, line.Name, byName.Name)
		}
		_, found = SeedanceHubLineFor(PlatformXMSeedance, line.Model)
		require.False(t, found, line.Name)
		require.Equal(t, PPVideoCapabilitiesForModel(PlatformJYYSeedance, spec.Name).Duration,
			PPVideoCapabilitiesForModel(PlatformSeedanceHub, line.Name).Duration)

		quoted := fmt.Sprintf("%q", line.Name)
		resolved, body, err := ResolveSeedanceHubRequest([]byte(`{"model":` + quoted + `,"prompt":"x","duration":5}`))
		require.NoError(t, err)
		require.Equal(t, line.Name, resolved.Name)
		require.Equal(t, line.Model, gjson.GetBytes(body, "model").String())
		prepared, _, err := PreparePPVideoRequestBody(resolved.Platform, PPVideoOperationGeneric, body)
		require.NoError(t, err)
		require.Equal(t, spec.Name, gjson.GetBytes(prepared, "model").String())
	}
	require.Equal(t, len(jyySeedanceModels), count)
}
