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
	// Upstream ids (the exact spelling the supplier's document uses) and the public names clients see.
	// The mini id differs in case only: the operator wrote mini, the document writes Mini.
	dramaTestFast        = "seedance2.0-fast-A"
	dramaTestMini        = "seedance2.0-Mini-A"
	dramaTestMiniPublic  = "seedance2.0-mini-A"
	dramaTestFull        = "seedance2.0-A"
	dramaTestMediaImage  = "https://example.com/1.png"
	dramaTestHubFullLine = "Seedance2.0--480p/720p/1080p/4k--满血--按秒--DR"
	dramaTestHubFastLine = "Seedance2.0--480p/720p--fast--按秒--DR"
	dramaTestHubMiniLine = "Seedance2.0--480p/720p--mini--按秒--DR"
)

// dramaTestPrompt mentions every reference once, the way the upstream requires.
func dramaTestPrompt(images, videos, audios int) string {
	parts := []string{"x"}
	for i := 1; i <= images; i++ {
		parts = append(parts, fmt.Sprintf("@图%d", i))
	}
	for i := 1; i <= videos; i++ {
		parts = append(parts, fmt.Sprintf("@视频%d", i))
	}
	for i := 1; i <= audios; i++ {
		parts = append(parts, fmt.Sprintf("@音频%d", i))
	}
	return strings.Join(parts, " ")
}

func TestDramaSeedanceModelTable(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{dramaTestFast, dramaTestMiniPublic, dramaTestFull}, dramaModelNames())
	require.Len(t, dramaSeedanceModels, 3)

	wantResolutions := map[string][]string{
		dramaTestFast: {"480p", "720p"},
		dramaTestMini: {"480p", "720p"},
		dramaTestFull: {"480p", "720p", "1080p", "4k"},
	}
	seen := make(map[string]string)
	for _, spec := range dramaSeedanceModels {
		for _, name := range []string{spec.Name, spec.publicName()} {
			key := strings.ToLower(name)
			if owner, dup := seen[key]; dup {
				require.Equal(t, spec.Name, owner, "name %q is used by two models", name)
			}
			seen[key] = spec.Name
		}
		require.True(t, spec.ForwardResolution, spec.Name)
		require.False(t, spec.FirstLastFrame, spec.Name)
		require.Equal(t, wantResolutions[spec.Name], spec.Resolutions, spec.Name)
		// The upstream's own default is 480p.
		require.Equal(t, "480p", spec.defaultResolution(), spec.Name)
		require.Equal(t, 5, spec.MinSeconds, spec.Name)
		require.Equal(t, 15, spec.MaxSeconds, spec.Name)
		require.Equal(t, []int{9, 3, 3}, []int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, spec.Name)
		if spec.Name == dramaTestFull {
			require.Equal(t, 12, spec.MaxReferenceTotal, spec.Name)
		} else {
			require.Zero(t, spec.MaxReferenceTotal, spec.Name)
		}
	}

	// Both spellings of the mini id find the model, ignoring case; the name sent is the table's.
	for _, name := range []string{dramaTestMini, dramaTestMiniPublic, strings.ToUpper(dramaTestMini)} {
		spec, ok := dramaModelSpecFor(name)
		require.True(t, ok, name)
		require.Equal(t, dramaTestMini, spec.Name, name)
		require.Equal(t, dramaTestMiniPublic, spec.publicName(), name)
	}
	_, ok := dramaModelSpecFor("seedance2.5-A")
	require.False(t, ok, "2.5 is not offered")

	require.Equal(t, []string{"16:9", "4:3", "1:1", "3:4", "9:16"}, dramaSeedanceRatios)
}

func TestDramaSeedanceModelListAndRouting(t *testing.T) {
	t.Parallel()

	require.True(t, IsPPVideoPlatform(PlatformDramaSeedance))
	require.True(t, IsPPVideoUnifiedPlatform(PlatformDramaSeedance))
	require.True(t, IsAllowedQuotaPlatform(PlatformDramaSeedance))
	require.True(t, IsSeedanceHubMemberPlatform(PlatformDramaSeedance))
	require.True(t, PPVideoGroupServesPlatform(PlatformSeedanceHub, PlatformDramaSeedance))

	for _, model := range []string{dramaTestFast, dramaTestMini, dramaTestMiniPublic, dramaTestFull} {
		require.True(t, ppVideoModelBelongsToPlatform(PlatformDramaSeedance, model), model)
		require.False(t, ppVideoModelKnownForeignToPlatform(PlatformDramaSeedance, model), model)
		require.Contains(t, ppVideoDramaModelAliases(model), model, model)
	}
	require.False(t, ppVideoModelBelongsToPlatform(PlatformDramaSeedance, "other"))
	require.False(t, ppVideoModelBelongsToPlatform(PlatformDramaSeedance, "seedance2.5-A"))
	require.True(t, ppVideoModelKnownForeignToPlatform(PlatformFoxSeedance, dramaTestFull))

	require.Equal(t, []string{dramaTestMiniPublic, dramaTestMini}, ppVideoDramaModelAliases(dramaTestMini))
	require.Equal(t, []string{dramaTestFull}, ppVideoDramaModelAliases(dramaTestFull))
	require.Equal(t, dramaTestMiniPublic, PPVideoPublicModelName(PlatformDramaSeedance, dramaTestMini))
	require.Equal(t, "other", PPVideoPublicModelName(PlatformDramaSeedance, "other"))
	require.Equal(t, []string{dramaTestMiniPublic, dramaTestFull},
		filterPPVideoPublicModelsForPlatform(PlatformDramaSeedance, []string{dramaTestMini, dramaTestMiniPublic, "other", dramaTestFull}))
	require.Equal(t, []string{dramaTestMiniPublic, dramaTestMini}, ppVideoPricingModelAliases(PlatformDramaSeedance, "SEEDANCE2.0-MINI-A"))
}

func TestDramaSeedanceModelSyncUsesLocalTable(t *testing.T) {
	t.Parallel()

	models, err := (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformDramaSeedance, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"},
	})
	require.NoError(t, err)
	require.Equal(t, dramaModelNames(), models)

	_, err = (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformDramaSeedance, Type: AccountTypeAPIKey,
	})
	require.Error(t, err)
}

func TestDramaSeedanceUpstreamPathsHeadersAndResponses(t *testing.T) {
	t.Parallel()

	createPath, err := PPVideoUpstreamPath(PlatformDramaSeedance, PPVideoOperationGeneric, "")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos", createPath)
	statusPath, err := PPVideoStatusUpstreamPath(PlatformDramaSeedance, PPVideoOperationGeneric, "task/one")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/task%2Fone", statusPath)

	headers, err := PPVideoRequestHeaders(PlatformDramaSeedance, "drama-key")
	require.NoError(t, err)
	require.Equal(t, "Bearer drama-key", headers.Get("Authorization"))
	// A lost answer must be reconciled, never re-sent: no key is sent.
	require.Empty(t, headers.Get("Idempotency-Key"))

	// The file is served through the authenticated /content endpoint.
	require.True(t, ppVideoTaskUsesAuthenticatedContent(PlatformDramaSeedance))
	require.True(t, PPVideoTaskCanStreamContent(PlatformDramaSeedance))

	for _, tc := range []struct{ body, want string }{
		{`{"id":"task_1","task_id":"task_1","object":"video","status":"queued","progress":0}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"in_progress","progress":40}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"completed"}`, PPVideoTaskStatusSucceeded},
		{`{"id":"task_1","status":"failed","error":{"code":"invalid_reference","message":"reference cannot be read"}}`, PPVideoTaskStatusFailed},
	} {
		parsed, err := ParsePPVideoResponse(PlatformDramaSeedance, []byte(tc.body))
		require.NoError(t, err, tc.body)
		require.Equal(t, "task_1", parsed.TaskID, tc.body)
		require.Equal(t, tc.want, parsed.Status, tc.body)
	}
}

func TestDramaSeedancePublicResponse(t *testing.T) {
	t.Parallel()

	public := PPVideoPublicRequest{Model: dramaTestMini}
	raw := `{"id":"task_1","model":"` + dramaTestMini + `","status":"completed","progress":100,` +
		`"video_url":"https://drama.dafeiyangapi.top/v1/videos/task_1/content","cost":1.2,"final_cost":1.2,"price":2,"usage":{"total_tokens":1}}`
	parsed, err := ParsePPVideoResponse(PlatformDramaSeedance, []byte(raw))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformDramaSeedance, []byte(raw), public, parsed)
	require.Equal(t, "succeeded", gjson.GetBytes(normalized, "status").String())
	require.Equal(t, dramaTestMiniPublic, gjson.GetBytes(normalized, "model").String())
	require.Equal(t, "/v1/videos/task_1/content", gjson.GetBytes(normalized, "video_url").String())
	for _, field := range []string{"cost", "final_cost", "price"} {
		require.False(t, gjson.GetBytes(normalized, field).Exists(), field)
	}
	require.NotContains(t, string(normalized), "dafeiyangapi")
}

func TestDramaSeedanceNormalizesNativeRequest(t *testing.T) {
	t.Parallel()

	const (
		a  = "https://example.com/a.png"
		v  = "https://example.com/v.mp4"
		au = "https://example.com/au.mp3"
	)
	for _, tc := range []struct{ name, body, want string }{
		{
			name: "the resolution may be left out: the upstream's own default 480p is sent explicitly",
			body: `{"model":"` + dramaTestFast + `","prompt":"x","duration":6}`,
			want: `{"model":"` + dramaTestFast + `","prompt":"x","seconds":6,"resolution":"480p"}`,
		},
		{
			name: "the operator's spelling of mini is accepted; the document's spelling is sent; ratio becomes aspect_ratio",
			body: `{"model":"` + dramaTestMiniPublic + `","prompt":"x","seconds":"7","ratio":"9:16","resolution":"720p"}`,
			want: `{"model":"` + dramaTestMini + `","prompt":"x","seconds":7,"resolution":"720p","aspect_ratio":"9:16"}`,
		},
		{
			name: "4k is written with a capital K, as the document spells it",
			body: `{"model":"` + dramaTestFull + `","prompt":"x","duration":5,"resolution":"4k"}`,
			want: `{"model":"` + dramaTestFull + `","prompt":"x","seconds":5,"resolution":"4K"}`,
		},
		{
			name: "4K in capitals is accepted as well",
			body: `{"model":"` + dramaTestFull + `","prompt":"x","duration":15,"resolution":"4K","aspect_ratio":"1:1"}`,
			want: `{"model":"` + dramaTestFull + `","prompt":"x","seconds":15,"resolution":"4K","aspect_ratio":"1:1"}`,
		},
		{
			name: "equal ratio aliases agree",
			body: `{"model":"` + dramaTestFast + `","prompt":"x","duration":5,"ratio":"4:3","aspect_ratio":"4:3"}`,
			want: `{"model":"` + dramaTestFast + `","prompt":"x","seconds":5,"resolution":"480p","aspect_ratio":"4:3"}`,
		},
		{
			name: "every kind of reference goes into ONE references array, images then videos then audios; @图片N is @图N",
			body: `{"model":"` + dramaTestFull + `","prompt":"@图1 and @图片2 move like @视频1 with @音频1","duration":5,"images":["` + a + `","` + a + `?2"],"videos":["` + v + `"],"audios":["` + au + `"]}`,
			want: `{"model":"` + dramaTestFull + `","prompt":"@图1 and @图片2 move like @视频1 with @音频1","seconds":5,"resolution":"480p","references":[` +
				`{"type":"image","role":"reference","source":"` + a + `"},` +
				`{"type":"image","role":"reference","source":"` + a + `?2"},` +
				`{"type":"video","role":"reference","source":"` + v + `"},` +
				`{"type":"audio","role":"reference","source":"` + au + `"}]}`,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, _, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
		})
	}
}

func TestDramaSeedancePublicRequestAndBillingMetadata(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		model, upstream, public, resolution, wantPrepared, wantTier string
	}{
		{dramaTestFast, dramaTestFast, dramaTestFast, "", "480p", "480p"},
		{dramaTestMiniPublic, dramaTestMini, dramaTestMiniPublic, "720p", "720p", "720p"},
		{dramaTestMini, dramaTestMini, dramaTestMiniPublic, "480p", "480p", "480p"},
		{dramaTestFull, dramaTestFull, dramaTestFull, "1080p", "1080p", "1080p"},
		{dramaTestFull, dramaTestFull, dramaTestFull, "4k", "4K", "4k"},
	} {
		resolution := ""
		if tc.resolution != "" {
			resolution = `,"resolution":"` + tc.resolution + `"`
		}
		prepared, public, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, []byte(
			`{"model":"`+tc.model+`","prompt":"x @图1","duration":12,"images":["`+dramaTestMediaImage+`"]`+resolution+`}`))
		require.NoError(t, err, tc.model)
		require.Equal(t, tc.public, public.Model)
		require.Equal(t, tc.upstream, public.UpstreamModel)
		require.Equal(t, tc.upstream, gjson.GetBytes(prepared, "model").String())
		require.Equal(t, tc.wantPrepared, gjson.GetBytes(prepared, "resolution").String())
		require.Equal(t, int64(12000), public.DurationMilliseconds)
		require.Equal(t, 1, public.VideoCount)
		require.True(t, public.HasImage)

		// Billing reads the prepared body: the price tier is the lower-case label whatever the upstream spelling.
		meta := PPVideoBillingMetadataFromRequest(PlatformDramaSeedance, prepared)
		require.Equal(t, PlatformDramaSeedance, meta.Platform)
		require.Equal(t, tc.upstream, meta.Model)
		require.Equal(t, 12, meta.RequestedDurationSeconds)
		require.Equal(t, tc.wantTier, meta.VideoResolution)
	}
}

func TestDramaSeedanceRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	const ref = `"` + dramaTestMediaImage + `"`
	fast := `{"model":"` + dramaTestFast + `","prompt":"x",`
	mini := `{"model":"` + dramaTestMiniPublic + `","prompt":"x",`
	full := `{"model":"` + dramaTestFull + `","prompt":"x",`
	for _, tc := range []struct{ name, body, want string }{
		{"missing model", `{"prompt":"x","duration":5}`, "model is required"},
		{"unknown model", `{"model":"nope","prompt":"x","duration":5}`, "is not available"},
		// Not in the table, and a name that starts with "seedance" is claimed by the generic platform, so the
		// gateway's foreign-model check answers before the table does.
		{"2.5 is not offered", `{"model":"seedance2.5-A","prompt":"x","duration":5}`, "is not supported by platform"},
		{"missing prompt", `{"model":"` + dramaTestFull + `","duration":5}`, "prompt is required"},
		{"missing duration", full + `"resolution":"720p"}`, "duration is required"},
		{"below 5 s", fast + `"duration":4}`, "from 5 to 15 seconds"},
		{"above 15 s", full + `"duration":16}`, "from 5 to 15 seconds"},
		{"mini above 15 s", mini + `"duration":30}`, "from 5 to 15 seconds"},
		{"fractional duration", full + `"duration":5.5}`, "integer"},
		{"fast has no 1080p", fast + `"duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"mini has no 4k", mini + `"duration":5,"resolution":"4k"}`, "resolution must be 480p, 720p"},
		{"unknown resolution", full + `"duration":5,"resolution":"2k"}`, "resolution must be 480p, 720p, 1080p, 4k"},
		{"21:9 is not opened", full + `"duration":5,"ratio":"21:9"}`, "ratio must be one of 16:9, 4:3, 1:1, 3:4, 9:16"},
		{"auto is not opened", full + `"duration":5,"ratio":"Auto"}`, "ratio must be one of"},
		{"ratio that is not a string", full + `"duration":5,"ratio":1}`, "must be a string"},
		{"ratio aliases disagree", full + `"duration":5,"ratio":"16:9","aspect_ratio":"9:16"}`, "must have the same value"},
		{"size is not offered", full + `"duration":5,"size":"1280x720"}`, "does not support size"},
		{"task_mode (extend / edit) is not offered", full + `"duration":5,"task_mode":"extend"}`, "does not support task_mode"},
		{"omni_reference_task_type is not offered", full + `"duration":5,"omni_reference_task_type":"reference"}`, "omni_reference_task_type"},
		{"too many images", full + `"duration":5,"images":[` + repeatedJijiuItems(ref, 10) + `]}`, "at most 9 reference images"},
		{"too many videos", full + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference videos"},
		{"too many audios", full + `"duration":5,"audios":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference audios"},
		{"2.0-A: 15 references exceed the combined limit of 12",
			`{"model":"` + dramaTestFull + `","prompt":"` + dramaTestPrompt(9, 3, 3) + `","duration":5,"images":[` + repeatedJijiuItems(ref, 9) + `],"videos":[` + repeatedJijiuItems(ref, 3) + `],"audios":[` + repeatedJijiuItems(ref, 3) + `]}`,
			"at most 12 reference items in total"},
		{"first frame", full + `"duration":5,"first_frame":` + ref + `}`, "does not support first or last frames"},
		{"seed", full + `"duration":5,"seed":1}`, "does not support seed"},
		{"generate_audio", full + `"duration":5,"generate_audio":true}`, "does not support generate_audio"},
		{"assets on v1", full + `"duration":5,"assets":[{"type":"image","url":` + ref + `}]}`, "unified v2 endpoint"},
		{"plain http media", `{"model":"` + dramaTestFull + `","prompt":"x @图1","duration":5,"images":["http://example.com/1.png"]}`, "must be a public HTTPS URL"},
		// The upstream's prompt rules (document 3.6), checked here so the client gets a clear message.
		{"a reference nobody mentions", full + `"duration":5,"images":[` + ref + `]}`, "write @图1 for reference image 1"},
		{"a second image nobody mentions", `{"model":"` + dramaTestFull + `","prompt":"x @图1","duration":5,"images":[` + ref + `,` + ref + `]}`, "write @图2 for reference image 2"},
		{"an unmentioned video", `{"model":"` + dramaTestFull + `","prompt":"x @图1","duration":5,"images":[` + ref + `],"videos":[` + ref + `]}`, "write @视频1 for reference video 1"},
		{"an unmentioned audio", `{"model":"` + dramaTestFull + `","prompt":"x @图1","duration":5,"images":[` + ref + `],"audios":[` + ref + `]}`, "write @音频1 for reference audio 1"},
		{"a number beyond the array", `{"model":"` + dramaTestFull + `","prompt":"x @图1 @图2","duration":5,"images":[` + ref + `]}`, "refers to @图2"},
		{"a number with a leading zero", `{"model":"` + dramaTestFull + `","prompt":"x @图01","duration":5,"images":[` + ref + `]}`, "refers to @图01"},
		{"zero", `{"model":"` + dramaTestFull + `","prompt":"x @图0 @图1","duration":5,"images":[` + ref + `]}`, "refers to @图0"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.ErrorContains(t, err, tc.want)
		})
	}

	// A mention that points at a kind the request does not carry is refused too.
	_, _, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric,
		[]byte(`{"model":"`+dramaTestFull+`","prompt":"follow @视频1","duration":5}`))
	require.ErrorContains(t, err, "refers to @视频1")

	// The documented upper limits are accepted (the 2.0-A limit of 12 in total applies to that model only).
	for _, tc := range []struct {
		model         string
		img, vid, aud int
	}{
		{dramaTestFull, 9, 3, 0},
		{dramaTestFull, 6, 3, 3},
		{dramaTestFast, 9, 3, 3},
		{dramaTestMiniPublic, 9, 3, 3},
	} {
		body := fmt.Sprintf(`{"model":"%s","prompt":"%s","duration":15,"resolution":"720p","images":[%s],"videos":[%s],"audios":[%s]}`,
			tc.model, dramaTestPrompt(tc.img, tc.vid, tc.aud),
			repeatedJijiuItems(ref, tc.img), repeatedJijiuItems(ref, tc.vid), repeatedJijiuItems(ref, tc.aud))
		prepared, _, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, []byte(body))
		require.NoError(t, err, "%+v", tc)
		require.Len(t, gjson.GetBytes(prepared, "references").Array(), tc.img+tc.vid+tc.aud, "%+v", tc)
	}
}

func TestDramaCheckPromptReferences(t *testing.T) {
	t.Parallel()

	require.NoError(t, dramaCheckPromptReferences("a plain prompt", 0, 0, 0))
	require.NoError(t, dramaCheckPromptReferences("@图1 @图片2 @视频1 @音频1 and @图1 again", 2, 1, 1))
	// Positive numbers only, no leading zero, not beyond the array of that kind.
	require.Error(t, dramaCheckPromptReferences("@图3", 2, 0, 0))
	require.Error(t, dramaCheckPromptReferences("@图1 @图02", 2, 0, 0))
	require.Error(t, dramaCheckPromptReferences("@视频1", 1, 0, 0))
	require.Error(t, dramaCheckPromptReferences("@图1", 2, 0, 0))
	require.Error(t, dramaCheckPromptReferences("@图1 @视频1", 1, 2, 0))
	// A bare @ or the old "image1" style is not a placeholder of this upstream.
	require.Error(t, dramaCheckPromptReferences("@image1", 1, 0, 0))
}

func TestTranslatePPVideoUnifiedRequestToDrama(t *testing.T) {
	t.Parallel()

	translated, err := TranslatePPVideoUnifiedRequest(PlatformDramaSeedance, []byte(`{
		"model": "`+dramaTestFull+`",
		"prompt": "@图1 点头，@图2 站在一旁，动作参考@视频1，音色参考@音频1",
		"duration": 5,
		"resolution": "1080p",
		"ratio": "16:9",
		"assets": [
			{"type": "image", "name": "person.jpg", "url": "https://cdn.example.com/person.jpg"},
			{"type": "image", "url": "https://cdn.example.com/other.jpg"},
			{"type": "video", "url": "https://cdn.example.com/ref.mp4"},
			{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
		]
	}`))
	require.NoError(t, err)
	prepared, _, err := PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, translated)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model": "`+dramaTestFull+`",
		"prompt": "@图1 点头，@图2 站在一旁，动作参考@视频1，音色参考@音频1",
		"seconds": 5,
		"resolution": "1080p",
		"aspect_ratio": "16:9",
		"references": [
			{"type": "image", "role": "reference", "source": "https://cdn.example.com/person.jpg"},
			{"type": "image", "role": "reference", "source": "https://cdn.example.com/other.jpg"},
			{"type": "video", "role": "reference", "source": "https://cdn.example.com/ref.mp4"},
			{"type": "audio", "role": "reference", "source": "https://cdn.example.com/voice.mp3"}
		]
	}`, string(prepared))

	for _, tc := range []struct{ name, body, want string }{
		{"no frames", `{"model":"` + dramaTestFull + `","prompt":"x","duration":5,"assets":[{"type":"image","role":"first_frame","url":"https://cdn.example.com/a.png"}]}`, "first_frame"},
		{"no audio switch", `{"model":"` + dramaTestFull + `","prompt":"x","duration":5,"generate_audio":true}`, "generate_audio"},
		{"no seed", `{"model":"` + dramaTestFull + `","prompt":"x","duration":5,"seed":7}`, "seed"},
		{"prompt is required", `{"model":"` + dramaTestFull + `","duration":5}`, "prompt"},
		{"duration is required", `{"model":"` + dramaTestFull + `","prompt":"x"}`, "duration"},
		{"model is required", `{"prompt":"x","duration":5}`, "model"},
	} {
		_, err := TranslatePPVideoUnifiedRequest(PlatformDramaSeedance, []byte(tc.body))
		require.ErrorContains(t, err, tc.want, tc.name)
	}

	// Rules that live in the native normalizer apply to v2 requests as well: the limits, and the prompt
	// placeholders (an asset name such as @person.jpg is not a placeholder of this upstream).
	for _, tc := range []struct{ name, body, want string }{
		{"duration out of range", `{"model":"` + dramaTestFast + `","prompt":"x","duration":16}`, "from 5 to 15 seconds"},
		{"resolution outside the model", `{"model":"` + dramaTestFast + `","prompt":"x","duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"an asset mentioned by name only", `{"model":"` + dramaTestFull + `","prompt":"@person.jpg waves","duration":5,"assets":[{"type":"image","name":"person.jpg","url":"https://cdn.example.com/p.jpg"}]}`, "write @图1"},
	} {
		translated, err := TranslatePPVideoUnifiedRequest(PlatformDramaSeedance, []byte(tc.body))
		require.NoError(t, err, tc.name)
		_, _, err = PreparePPVideoRequestBody(PlatformDramaSeedance, PPVideoOperationGeneric, translated)
		require.ErrorContains(t, err, tc.want, tc.name)
	}
}

func TestUnifiedDramaRequestMatchesNativeRequest(t *testing.T) {
	t.Parallel()

	requireUnifiedMatchesNative(t, PlatformDramaSeedance,
		`{
			"model": "`+dramaTestFast+`",
			"prompt": "夕阳下的海边，@图1 沿沙滩奔跑，配音@音频1",
			"duration": 8,
			"resolution": "720p",
			"ratio": "9:16",
			"assets": [
				{"type": "image", "name": "cat.png", "url": "https://cdn.example.com/cat.png"},
				{"type": "audio", "url": "https://cdn.example.com/voice.mp3"}
			]
		}`,
		`{
			"model": "`+dramaTestFast+`",
			"prompt": "夕阳下的海边，@图1 沿沙滩奔跑，配音@音频1",
			"duration": 8,
			"resolution": "720p",
			"ratio": "9:16",
			"images": ["https://cdn.example.com/cat.png"],
			"audios": ["https://cdn.example.com/voice.mp3"]
		}`,
	)
}

func TestDramaSeedanceCapabilitiesAndHubLines(t *testing.T) {
	t.Parallel()

	full := PPVideoCapabilitiesForModel(PlatformDramaSeedance, dramaTestFull)
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 15}, full.Duration)
	require.Equal(t, []string{"480p", "720p", "1080p", "4k"}, full.Resolutions)
	require.Equal(t, []string{"16:9", "4:3", "1:1", "3:4", "9:16"}, full.Ratios)
	require.Equal(t, []int{9, 3, 3}, []int{*full.Assets.ReferenceImages, *full.Assets.ReferenceVideos, *full.Assets.ReferenceAudios})
	require.False(t, *full.Assets.FirstLastFrame)
	require.False(t, *full.GenerateAudio)

	mini := PPVideoCapabilitiesForModel(PlatformDramaSeedance, dramaTestMiniPublic)
	require.Equal(t, []string{"480p", "720p"}, mini.Resolutions)
	require.Nil(t, PPVideoCapabilitiesForModel(PlatformDramaSeedance, "other").Duration)

	// The price estimate enforces the same limits as the submission.
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformDramaSeedance, dramaTestFull, "", 10)
	require.True(t, ok)
	require.Equal(t, "480p", resolution)
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformDramaSeedance, dramaTestMiniPublic, "720p", 15)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)
	for _, tc := range []struct {
		model, resolution string
		seconds           int
	}{
		{dramaTestFast, "1080p", 10},
		{dramaTestMiniPublic, "1080p", 10},
		{dramaTestFull, "720p", 4},
		{dramaTestFull, "720p", 16},
		{"other", "720p", 10},
	} {
		_, ok = normalizeMediaQuoteVideoSpec(PlatformDramaSeedance, tc.model, tc.resolution, tc.seconds)
		require.False(t, ok, "%+v", tc)
	}

	// Every model of the table is one visible per-second line of the aggregate group, tag DR.
	wantLines := map[string]string{
		dramaTestFull:       dramaTestHubFullLine,
		dramaTestFast:       dramaTestHubFastLine,
		dramaTestMiniPublic: dramaTestHubMiniLine,
	}
	for model, name := range wantLines {
		line, ok := SeedanceHubLineByName(name)
		require.True(t, ok, name)
		require.Equal(t, PlatformDramaSeedance, line.Platform, name)
		require.Equal(t, model, line.Model, name)
		require.Equal(t, BillingModeVideo, line.Billing, name)
		require.False(t, line.Hidden, name)
		require.Equal(t, seedanceHubVersion20, line.Version, name)
	}
	count := 0
	for _, line := range SeedanceHubLines() {
		if line.Platform == PlatformDramaSeedance {
			count++
		}
	}
	require.Equal(t, len(wantLines), count)

	// A hub request that names a line is rewritten to the platform and the model of the line.
	resolved, rewritten, err := ResolveSeedanceHubRequest([]byte(`{"model":"` + dramaTestHubMiniLine + `","prompt":"p"}`))
	require.NoError(t, err)
	require.Equal(t, PlatformDramaSeedance, resolved.Platform)
	require.Equal(t, dramaTestMiniPublic, gjson.GetBytes(rewritten, "model").String())
}
