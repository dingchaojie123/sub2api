package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	// Upstream ids (the exact spelling, the BD one has a space) and the public names clients see.
	shuikuleTestBD         = "BD Seedance2.5"
	shuikuleTestSK         = "SK-sd2.5-u"
	shuikuleTestBDPublic   = "Seedance2.5-SKL-BD"
	shuikuleTestSKPublic   = "Seedance2.5-SKL-SK"
	shuikuleTestMedia      = "https://example.com/1.png"
	shuikuleTestBDHubLine  = "Seedance2.5--720p--BD--按次--SKL"
	shuikuleTestSKHubLine  = "Seedance2.5--720p--SK--按秒--SKL"
	shuikuleTestExampleURL = "https://shuikule.top/v1/videos/task_1/content"
)

func TestShuikuleSeedanceModelTable(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{shuikuleTestBDPublic, shuikuleTestSKPublic}, shuikuleModelNames())
	require.Len(t, shuikuleSeedanceModels, 2)

	seen := make(map[string]string)
	for _, spec := range shuikuleSeedanceModels {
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
		require.Equal(t, []string{"720p"}, spec.Resolutions, spec.Name)
		require.Equal(t, "720p", spec.defaultResolution(), spec.Name)
		require.Equal(t, 5, spec.MinSeconds, spec.Name)
		require.Equal(t, 30, spec.MaxSeconds, spec.Name)
		require.Equal(t, []int{30, 10, 10}, []int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, spec.Name)
	}

	bd, ok := shuikuleModelSpecFor(strings.ToLower(shuikuleTestBD))
	require.True(t, ok)
	require.Equal(t, shuikuleTestBD, bd.Name)
	sk, ok := shuikuleModelSpecFor(shuikuleTestSKPublic)
	require.True(t, ok)
	require.Equal(t, shuikuleTestSK, sk.Name)
	require.Equal(t, []string{"auto", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}, shuikuleRatiosFor(bd))
	require.Equal(t, []string{"16:9", "9:16"}, shuikuleRatiosFor(sk))
}

func TestShuikuleSeedanceModelListAndRouting(t *testing.T) {
	t.Parallel()

	require.True(t, IsPPVideoPlatform(PlatformShuikuleSeedance))
	require.True(t, IsPPVideoUnifiedPlatform(PlatformShuikuleSeedance))
	require.True(t, IsAllowedQuotaPlatform(PlatformShuikuleSeedance))
	require.True(t, IsSeedanceHubMemberPlatform(PlatformShuikuleSeedance))
	require.True(t, PPVideoGroupServesPlatform(PlatformSeedanceHub, PlatformShuikuleSeedance))

	for _, model := range []string{shuikuleTestBD, shuikuleTestSK, shuikuleTestBDPublic, shuikuleTestSKPublic} {
		require.True(t, ppVideoModelBelongsToPlatform(PlatformShuikuleSeedance, model), model)
		require.False(t, ppVideoModelKnownForeignToPlatform(PlatformShuikuleSeedance, model), model)
		require.Contains(t, ppVideoShuikuleModelAliases(model), model, model)
	}
	require.False(t, ppVideoModelBelongsToPlatform(PlatformShuikuleSeedance, "other"))
	require.False(t, ppVideoModelBelongsToPlatform(PlatformShuikuleSeedance, foxTest25FullPublic))
	require.False(t, ppVideoModelBelongsToPlatform(PlatformFoxSeedance, shuikuleTestBDPublic))
	require.True(t, ppVideoModelKnownForeignToPlatform(PlatformXMSeedance, shuikuleTestBDPublic))

	require.Equal(t, []string{shuikuleTestBDPublic, shuikuleTestSKPublic},
		filterPPVideoPublicModelsForPlatform(PlatformShuikuleSeedance, []string{shuikuleTestBD, shuikuleTestBDPublic, "other", shuikuleTestSK}))
	require.Equal(t, shuikuleTestSKPublic, PPVideoPublicModelName(PlatformShuikuleSeedance, shuikuleTestSK))
	require.Equal(t, "other", PPVideoPublicModelName(PlatformShuikuleSeedance, "other"))
	require.Equal(t, []string{shuikuleTestBDPublic, shuikuleTestBD}, ppVideoPricingModelAliases(PlatformShuikuleSeedance, "bd seedance2.5"))
}

func TestShuikuleSeedanceModelSyncUsesLocalTable(t *testing.T) {
	t.Parallel()

	models, err := (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformShuikuleSeedance, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"},
	})
	require.NoError(t, err)
	require.Equal(t, shuikuleModelNames(), models)

	_, err = (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformShuikuleSeedance, Type: AccountTypeAPIKey,
	})
	require.Error(t, err)
}

func TestShuikuleSeedanceUpstreamPathsHeadersAndResponses(t *testing.T) {
	t.Parallel()

	createPath, err := PPVideoUpstreamPath(PlatformShuikuleSeedance, PPVideoOperationGeneric, "")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos", createPath)
	statusPath, err := PPVideoStatusUpstreamPath(PlatformShuikuleSeedance, PPVideoOperationGeneric, "task/one")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/task%2Fone", statusPath)

	headers, err := PPVideoRequestHeaders(PlatformShuikuleSeedance, "sk-key")
	require.NoError(t, err)
	require.Equal(t, "Bearer sk-key", headers.Get("Authorization"))
	// The supplier says an unclear result must be reconciled, never re-sent: no key is sent.
	require.Empty(t, headers.Get("Idempotency-Key"))

	require.True(t, ppVideoTaskUsesAuthenticatedContent(PlatformShuikuleSeedance))
	require.True(t, PPVideoTaskCanStreamContent(PlatformShuikuleSeedance))

	for _, tc := range []struct{ body, want string }{
		{`{"id":"task_1","status":"queued"}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"pending"}`, PPVideoTaskStatusProcessing},
		{`{"task_id":"task_1","status":"processing","progress":40}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"in_progress"}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"completed"}`, PPVideoTaskStatusSucceeded},
		{`{"id":"task_1","status":"failed","error":{"code":"invalid_request_error","message":"image cannot be read"}}`, PPVideoTaskStatusFailed},
		{`{"id":"task_1","status":"failed","fail_reason":"upstream failed"}`, PPVideoTaskStatusFailed},
	} {
		parsed, err := ParsePPVideoResponse(PlatformShuikuleSeedance, []byte(tc.body))
		require.NoError(t, err, tc.body)
		require.Equal(t, "task_1", parsed.TaskID, tc.body)
		require.Equal(t, tc.want, parsed.Status, tc.body)
	}
}

func TestShuikuleSeedancePublicResponse(t *testing.T) {
	t.Parallel()

	public := PPVideoPublicRequest{Model: shuikuleTestBD}
	raw := `{"id":"task_1","model":"` + shuikuleTestBD + `","status":"completed","progress":100,` +
		`"video_url":"` + shuikuleTestExampleURL + `","cost":4.29,"final_cost":4.29,"price":5,"usage":{"total_tokens":1}}`
	parsed, err := ParsePPVideoResponse(PlatformShuikuleSeedance, []byte(raw))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformShuikuleSeedance, []byte(raw), public, parsed)
	require.Equal(t, "succeeded", gjson.GetBytes(normalized, "status").String())
	require.Equal(t, shuikuleTestBDPublic, gjson.GetBytes(normalized, "model").String())
	require.Equal(t, "/v1/videos/task_1/content", gjson.GetBytes(normalized, "video_url").String())
	for _, field := range []string{"cost", "final_cost", "price"} {
		require.False(t, gjson.GetBytes(normalized, field).Exists(), field)
	}
	require.NotContains(t, string(normalized), "shuikule")
}

// The upstream reads the ratio, the resolution and the reference media only from metadata; at the
// top level they "may be dropped", so the prepared body must hold none of them there.
func TestShuikuleSeedanceNestsTheUpstreamFields(t *testing.T) {
	t.Parallel()

	const (
		a  = "https://example.com/a.png"
		v  = "https://example.com/v.mp4"
		au = "https://example.com/au.mp3"
	)
	for _, tc := range []struct{ name, body, want string }{
		{
			name: "the resolution may be left out: 720p is sent, and no ratio is invented",
			body: `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":6}`,
			want: `{"model":"` + shuikuleTestBD + `","prompt":"x","seconds":6,"metadata":{"__workbench_passthrough":{"resolution":"720p"}}}`,
		},
		{
			name: "the upstream id is accepted; seconds as a string; ratio goes to aspect_ratio",
			body: `{"model":"` + shuikuleTestSK + `","prompt":"x","seconds":"6","ratio":"9:16","resolution":"720p"}`,
			want: `{"model":"` + shuikuleTestSK + `","prompt":"x","seconds":6,"metadata":{"__workbench_passthrough":{"aspect_ratio":"9:16","resolution":"720p"}}}`,
		},
		{
			name: "auto is accepted on BD; equal aliases agree",
			body: `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"ratio":"auto","aspect_ratio":"auto"}`,
			want: `{"model":"` + shuikuleTestBD + `","prompt":"x","seconds":5,"metadata":{"__workbench_passthrough":{"aspect_ratio":"auto","resolution":"720p"}}}`,
		},
		{
			name: "references go to __workbench_refs in the upstream's names, in order",
			body: `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"ratio":"21:9","images":["` + a + `","` + a + `?2"],"videos":["` + v + `"],"audio_urls":["` + au + `"]}`,
			want: `{"model":"` + shuikuleTestBD + `","prompt":"x","seconds":5,"metadata":{` +
				`"__workbench_passthrough":{"aspect_ratio":"21:9","resolution":"720p"},` +
				`"__workbench_refs":{"reference_image_urls":["` + a + `","` + a + `?2"],"reference_video_urls":["` + v + `"],"reference_audio_urls":["` + au + `"]}}}`,
		},
		{
			name: "a reference audio alone is passed on",
			body: `{"model":"` + shuikuleTestSKPublic + `","prompt":"x","duration":5,"audios":["` + au + `"]}`,
			want: `{"model":"` + shuikuleTestSK + `","prompt":"x","seconds":5,"metadata":{"__workbench_passthrough":{"resolution":"720p"},"__workbench_refs":{"reference_audio_urls":["` + au + `"]}}}`,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, _, err := PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
			for _, field := range []string{"aspect_ratio", "ratio", "resolution", "images", "videos", "audios", "image_urls", "size", "duration"} {
				require.False(t, gjson.GetBytes(prepared, field).Exists(), "top-level %s", field)
			}
		})
	}
}

func TestShuikuleSeedancePublicRequestAndBillingMetadata(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ model, upstream string }{
		{shuikuleTestBDPublic, shuikuleTestBD},
		{shuikuleTestSK, shuikuleTestSK},
	} {
		prepared, public, err := PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, []byte(
			`{"model":"`+tc.model+`","prompt":"x","duration":12,"images":["`+shuikuleTestMedia+`"]}`))
		require.NoError(t, err, tc.model)
		name, ok := ppVideoShuikulePublicModel(tc.upstream)
		require.True(t, ok, tc.upstream)
		require.Equal(t, name, public.Model)
		require.Equal(t, tc.upstream, public.UpstreamModel)
		require.Equal(t, tc.upstream, gjson.GetBytes(prepared, "model").String())
		require.Equal(t, int64(12000), public.DurationMilliseconds)
		require.Equal(t, 1, public.VideoCount)
		require.Equal(t, "720p", public.Resolution)
		require.True(t, public.HasImage)

		meta := PPVideoBillingMetadataFromRequest(PlatformShuikuleSeedance, prepared)
		require.Equal(t, PlatformShuikuleSeedance, meta.Platform)
		require.Equal(t, tc.upstream, meta.Model)
		require.Equal(t, 12, meta.RequestedDurationSeconds)
		require.Equal(t, "720p", meta.VideoResolution)
	}
}

func TestShuikuleSeedanceRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	const ref = `"` + shuikuleTestMedia + `"`
	bd := `{"model":"` + shuikuleTestBDPublic + `","prompt":"x",`
	sk := `{"model":"` + shuikuleTestSKPublic + `","prompt":"x",`
	for _, tc := range []struct{ name, body, want string }{
		{"missing model", `{"prompt":"x","duration":5}`, "model is required"},
		{"unknown model", `{"model":"nope","prompt":"x","duration":5}`, "is not available"},
		{"missing prompt", `{"model":"` + shuikuleTestBDPublic + `","duration":5}`, "prompt is required"},
		{"missing duration", bd + `"resolution":"720p"}`, "duration is required"},
		{"below 5 s", bd + `"duration":4}`, "from 5 to 30 seconds"},
		{"above 30 s", sk + `"duration":31}`, "from 5 to 30 seconds"},
		{"automatic duration", bd + `"duration":-1}`, "from 5 to 30 seconds"},
		{"fractional duration", bd + `"duration":5.5}`, "integer"},
		{"720p only: 480p", bd + `"duration":5,"resolution":"480p"}`, "resolution must be 720p"},
		{"720p only: 1080p on SK", sk + `"duration":5,"resolution":"1080p"}`, "resolution must be 720p"},
		{"ratio outside the set", bd + `"duration":5,"ratio":"5:4"}`, "ratio must be one of"},
		{"SK has only two ratios", sk + `"duration":5,"ratio":"1:1"}`, "ratio must be one of 16:9, 9:16"},
		{"SK has no auto", sk + `"duration":5,"ratio":"auto"}`, "ratio must be one of 16:9, 9:16"},
		{"ratio that is not a string", bd + `"duration":5,"ratio":1}`, "must be a string"},
		{"ratio aliases disagree", bd + `"duration":5,"ratio":"16:9","aspect_ratio":"9:16"}`, "must have the same value"},
		{"size is not offered", bd + `"duration":5,"size":"1280x720"}`, "does not support size"},
		{"omni_reference_task_type is not offered", bd + `"duration":5,"omni_reference_task_type":"edit"}`, "omni_reference_task_type"},
		{"too many images", bd + `"duration":5,"images":[` + repeatedJijiuItems(ref, 31) + `]}`, "at most 30 reference images"},
		{"too many videos", sk + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 11) + `]}`, "at most 10 reference videos"},
		{"too many audios", bd + `"duration":5,"audios":[` + repeatedJijiuItems(ref, 11) + `]}`, "at most 10 reference audios"},
		{"first frame", bd + `"duration":5,"first_frame":` + ref + `}`, "does not support first or last frames"},
		{"seed", bd + `"duration":5,"seed":1}`, "does not support seed"},
		{"generate_audio", bd + `"duration":5,"generate_audio":true}`, "does not support generate_audio"},
		{"assets on v1", bd + `"duration":5,"assets":[{"type":"image","url":` + ref + `}]}`, "unified v2 endpoint"},
		{"plain http media", bd + `"duration":5,"images":["http://example.com/1.png"]}`, "must be a public HTTPS URL"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.ErrorContains(t, err, tc.want)
		})
	}

	// The documented upper limits are accepted.
	for _, head := range []string{bd, sk} {
		body := fmt.Sprintf(`%s"duration":30,"resolution":"720p","images":[%s],"videos":[%s],"audios":[%s]}`,
			head, repeatedJijiuItems(ref, 30), repeatedJijiuItems(ref, 10), repeatedJijiuItems(ref, 10))
		prepared, _, err := PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, []byte(body))
		require.NoError(t, err, head)
		require.Len(t, gjson.GetBytes(prepared, "metadata.__workbench_refs.reference_image_urls").Array(), 30)
		require.Len(t, gjson.GetBytes(prepared, "metadata.__workbench_refs.reference_video_urls").Array(), 10)
		require.Len(t, gjson.GetBytes(prepared, "metadata.__workbench_refs.reference_audio_urls").Array(), 10)
	}
}

func TestTranslatePPVideoUnifiedRequestToShuikule(t *testing.T) {
	t.Parallel()

	translated, err := TranslatePPVideoUnifiedRequest(PlatformShuikuleSeedance, []byte(`{
		"model": "`+shuikuleTestBDPublic+`",
		"prompt": "@image1 在街道上与@image2 对话",
		"duration": 5,
		"resolution": "720p",
		"ratio": "16:9",
		"assets": [
			{"type": "image", "name": "person.jpg", "url": "https://cdn.example.com/person.jpg"},
			{"type": "image", "url": "https://cdn.example.com/other.jpg"},
			{"type": "video", "url": "https://cdn.example.com/ref.mp4"},
			{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
		]
	}`))
	require.NoError(t, err)
	prepared, _, err := PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, translated)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model": "`+shuikuleTestBD+`",
		"prompt": "@image1 在街道上与@image2 对话",
		"seconds": 5,
		"metadata": {
			"__workbench_passthrough": {"aspect_ratio": "16:9", "resolution": "720p"},
			"__workbench_refs": {
				"reference_image_urls": ["https://cdn.example.com/person.jpg", "https://cdn.example.com/other.jpg"],
				"reference_video_urls": ["https://cdn.example.com/ref.mp4"],
				"reference_audio_urls": ["https://cdn.example.com/voice.mp3"]
			}
		}
	}`, string(prepared))

	for _, tc := range []struct{ name, body, want string }{
		{"no frames", `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"assets":[{"type":"image","role":"first_frame","url":"https://cdn.example.com/a.png"}]}`, "first_frame"},
		{"no audio switch", `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"generate_audio":true}`, "generate_audio"},
		{"no seed", `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"seed":7}`, "seed"},
		{"prompt is required", `{"model":"` + shuikuleTestBDPublic + `","duration":5}`, "prompt"},
		{"duration is required", `{"model":"` + shuikuleTestBDPublic + `","prompt":"x"}`, "duration"},
		{"model is required", `{"prompt":"x","duration":5}`, "model"},
	} {
		_, err := TranslatePPVideoUnifiedRequest(PlatformShuikuleSeedance, []byte(tc.body))
		require.ErrorContains(t, err, tc.want, tc.name)
	}

	// Rules that live in the native normalizer apply to v2 requests as well.
	for _, tc := range []struct{ name, body, want string }{
		{"duration out of range", `{"model":"` + shuikuleTestSKPublic + `","prompt":"x","duration":31}`, "from 5 to 30 seconds"},
		{"resolution outside the model", `{"model":"` + shuikuleTestBDPublic + `","prompt":"x","duration":5,"resolution":"1080p"}`, "resolution must be 720p"},
		{"ratio outside the model", `{"model":"` + shuikuleTestSKPublic + `","prompt":"x","duration":5,"ratio":"1:1"}`, "ratio must be one of"},
	} {
		translated, err := TranslatePPVideoUnifiedRequest(PlatformShuikuleSeedance, []byte(tc.body))
		require.NoError(t, err, tc.name)
		_, _, err = PreparePPVideoRequestBody(PlatformShuikuleSeedance, PPVideoOperationGeneric, translated)
		require.ErrorContains(t, err, tc.want, tc.name)
	}
}

func TestUnifiedShuikuleRequestMatchesNativeRequest(t *testing.T) {
	t.Parallel()

	requireUnifiedMatchesNative(t, PlatformShuikuleSeedance,
		`{
			"model": "`+shuikuleTestSKPublic+`",
			"prompt": "夕阳下的海边，一只猫沿沙滩奔跑",
			"duration": 8,
			"resolution": "720p",
			"ratio": "9:16",
			"assets": [
				{"type": "image", "name": "cat.png", "url": "https://cdn.example.com/cat.png"},
				{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
			]
		}`,
		`{
			"model": "`+shuikuleTestSKPublic+`",
			"prompt": "夕阳下的海边，一只猫沿沙滩奔跑",
			"duration": 8,
			"resolution": "720p",
			"ratio": "9:16",
			"images": ["https://cdn.example.com/cat.png"],
			"audios": ["https://cdn.example.com/voice.mp3"]
		}`,
	)
}

func TestShuikuleSeedanceCapabilitiesQuoteAndHubLines(t *testing.T) {
	t.Parallel()

	bd := PPVideoCapabilitiesForModel(PlatformShuikuleSeedance, shuikuleTestBDPublic)
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 30}, bd.Duration)
	require.Equal(t, []string{"720p"}, bd.Resolutions)
	require.Equal(t, []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}, bd.Ratios)
	require.Equal(t, []int{30, 10, 10}, []int{*bd.Assets.ReferenceImages, *bd.Assets.ReferenceVideos, *bd.Assets.ReferenceAudios})
	require.False(t, *bd.Assets.FirstLastFrame)
	require.False(t, *bd.GenerateAudio)

	sk := PPVideoCapabilitiesForModel(PlatformShuikuleSeedance, shuikuleTestSK)
	require.Equal(t, []string{"16:9", "9:16"}, sk.Ratios)
	require.Nil(t, PPVideoCapabilitiesForModel(PlatformShuikuleSeedance, "other").Duration)

	// The price estimate enforces the same limits as the submission.
	for _, model := range []string{shuikuleTestBDPublic, shuikuleTestSK} {
		resolution, ok := normalizeMediaQuoteVideoSpec(PlatformShuikuleSeedance, model, "", 10)
		require.True(t, ok, model)
		require.Equal(t, "720p", resolution)
	}
	for _, tc := range []struct {
		model, resolution string
		seconds           int
	}{
		{shuikuleTestBDPublic, "480p", 10},
		{shuikuleTestSKPublic, "1080p", 10},
		{shuikuleTestBDPublic, "720p", 4},
		{shuikuleTestSKPublic, "720p", 31},
		{"other", "720p", 10},
	} {
		_, ok := normalizeMediaQuoteVideoSpec(PlatformShuikuleSeedance, tc.model, tc.resolution, tc.seconds)
		require.False(t, ok, "%+v", tc)
	}
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformSeedanceHub, shuikuleTestSKHubLine, "720p", 10)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)

	// Every model of the table is one visible line of the aggregate group, tag SKL: BD per request,
	// SK per second.
	wantNames := map[string]string{shuikuleTestBD: shuikuleTestBDHubLine, shuikuleTestSK: shuikuleTestSKHubLine}
	wantBilling := map[string]BillingMode{shuikuleTestBD: BillingModePerRequest, shuikuleTestSK: BillingModeVideo}
	count := 0
	for _, line := range SeedanceHubLines() {
		if line.Platform != PlatformShuikuleSeedance {
			continue
		}
		count++
		spec, found := shuikuleModelSpecFor(line.Model)
		require.True(t, found, line.Name)
		require.Equal(t, spec.publicName(), line.Model, line.Name)
		require.Equal(t, wantNames[spec.Name], line.Name)
		require.Equal(t, wantBilling[spec.Name], line.Billing, line.Name)
		require.False(t, line.Hidden, line.Name)
		for _, name := range []string{line.Name, line.Model, spec.Name} {
			byName, found := SeedanceHubLineByName(name)
			require.True(t, found, name)
			require.Equal(t, line.Name, byName.Name)
		}
		_, found = SeedanceHubLineFor(PlatformXMSeedance, line.Model)
		require.False(t, found, line.Name)
		require.Equal(t, PPVideoCapabilitiesForModel(PlatformShuikuleSeedance, spec.Name).Duration,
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
	require.Equal(t, len(shuikuleSeedanceModels), count)
}

func shuikuleTestAccount() *Account {
	return &Account{ID: 12, Platform: PlatformShuikuleSeedance, Type: AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "sk-key"}}
}

// The result is the file itself (or a redirect the HTTP client follows): it is streamed as is, with
// the Range header forwarded and the key sent to the supplier's own site only.
func TestShuikuleContentIsStreamedFromTheDefaultSite(t *testing.T) {
	t.Parallel()

	upstream := &oponeUpstreamRecorder{responses: []*http.Response{xmTestResponse(http.StatusPartialContent, "video/mp4", "video")}}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	resp, err := svc.ForwardPPVideoContent(context.Background(), shuikuleTestAccount(), "task_1", "bytes=0-4", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "video", string(body))
	require.Len(t, upstream.requests, 1)
	require.Equal(t, shuikuleTestExampleURL, upstream.requests[0].URL.String())
	require.Equal(t, "Bearer sk-key", upstream.requests[0].Header.Get("Authorization"))
	require.Equal(t, "bytes=0-4", upstream.requests[0].Header.Get("Range"))
}
