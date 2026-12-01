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
	// Upstream ids (the exact spelling) and the public names clients see.
	foxTest25Full        = "sd-2.5-满血"
	foxTest20Full        = "sd-2.0-满血"
	foxTest25Flash       = "seedance2.5-flash"
	foxTest25FullPublic  = "Seedance2.5-FOX-full"
	foxTest20FullPublic  = "Seedance2.0-FOX-full"
	foxTest25FlashPublic = "Seedance2.5-FOX-flash"
	foxTest25SecPublic   = FoxSeedance25FullPerSecondPublicModel
	foxTestMedia         = "https://example.com/1.png"
)

func TestFoxSeedanceModelTable(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{foxTest25FullPublic, foxTest20FullPublic, foxTest25FlashPublic, foxTest25SecPublic}, foxModelNames())
	require.Len(t, foxSeedanceModels, 4)

	type limits struct {
		maxSeconds int
		refs       []int
	}
	// The operator's table: 2.5 full 30 / 10 / 10, 2.0 full 9 / 3 / 3, flash 10 / 5 / 5. The 2.0 model
	// takes 15 s at most (the supplier's document), the others 30 s; the minimum is the operator's 5 s.
	wantLimits := map[string]limits{
		foxTest25Full:  {30, []int{30, 10, 10}},
		foxTest20Full:  {15, []int{9, 3, 3}},
		foxTest25Flash: {30, []int{10, 5, 5}},
	}

	seen := make(map[string]string)
	for index, spec := range foxSeedanceModels {
		names := []string{spec.publicName()}
		if !foxIsPerSecondVariant(spec) {
			// The per-second variant shares the upstream id of the per-request model, which must stay the
			// first row of the table so that a lookup by the upstream id finds the per-request model.
			names = append(names, spec.Name)
		} else {
			require.Equal(t, foxSeedance25FullUpstream, spec.Name)
			require.Equal(t, 3, index, "the variant must come after the per-request model")
		}
		for _, name := range names {
			key := strings.ToLower(name)
			owner, dup := seen[key]
			require.False(t, dup, "name %q is used by %q and %q", name, owner, spec.Name)
			seen[key] = spec.Name
		}
		require.Contains(t, strings.ToLower(spec.publicName()), "seedance", spec.Name)
		require.NotEqual(t, spec.Name, spec.publicName(), spec.Name)
		require.True(t, spec.ForwardResolution, spec.Name)
		require.False(t, spec.FirstLastFrame, spec.Name)
		require.Equal(t, []string{"480p", "720p"}, spec.Resolutions, spec.Name)
		require.Equal(t, "720p", spec.defaultResolution(), spec.Name)
		require.Equal(t, "image_urls", spec.imageField(), spec.Name)
		require.Equal(t, "video_urls", spec.videoField(), spec.Name)
		require.Equal(t, "audio_urls", spec.audioField(), spec.Name)
		require.Equal(t, "aspect_ratio", spec.ratioField(), spec.Name)
		require.Equal(t, 5, spec.MinSeconds, spec.Name)
		want, ok := wantLimits[spec.Name]
		require.True(t, ok, "no expected limits for %q", spec.Name)
		require.Equal(t, want.maxSeconds, spec.MaxSeconds, spec.Name)
		require.Equal(t, want.refs, []int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, spec.Name)
	}

	full, ok := foxModelSpecFor(strings.ToUpper(foxTest25Full))
	require.True(t, ok)
	require.Equal(t, foxTest25Full, full.Name)
	flash, ok := foxModelSpecFor(foxTest25FlashPublic)
	require.True(t, ok)
	require.Equal(t, foxTest25Flash, flash.Name)

	// The upstream id finds the per-request model; the per-second variant is found by its public name only.
	require.Equal(t, foxTest25FullPublic, full.publicName())
	variant, ok := foxModelSpecFor(strings.ToUpper(foxTest25SecPublic))
	require.True(t, ok)
	require.Equal(t, foxTest25SecPublic, variant.publicName())
	require.Equal(t, foxTest25Full, variant.Name)
	require.Equal(t, full.MinSeconds, variant.MinSeconds)
	require.Equal(t, full.MaxSeconds, variant.MaxSeconds)
	require.Equal(t, []int{full.MaxImages, full.MaxVideos, full.MaxAudios}, []int{variant.MaxImages, variant.MaxVideos, variant.MaxAudios})

	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "9:21"}, foxRatiosFor(full))
	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}, foxRatiosFor(flash))
}

func TestFoxSeedanceModelListAndRouting(t *testing.T) {
	t.Parallel()

	require.True(t, IsPPVideoPlatform(PlatformFoxSeedance))
	require.True(t, IsPPVideoUnifiedPlatform(PlatformFoxSeedance))
	require.True(t, IsAllowedQuotaPlatform(PlatformFoxSeedance))
	require.True(t, IsSeedanceHubMemberPlatform(PlatformFoxSeedance))
	require.True(t, PPVideoGroupServesPlatform(PlatformSeedanceHub, PlatformFoxSeedance))

	for _, model := range []string{
		foxTest25Full, foxTest20Full, foxTest25Flash, foxTest25FullPublic, foxTest20FullPublic, foxTest25FlashPublic,
	} {
		require.True(t, ppVideoModelBelongsToPlatform(PlatformFoxSeedance, model), model)
		require.False(t, ppVideoModelKnownForeignToPlatform(PlatformFoxSeedance, model), model)
		require.Contains(t, ppVideoFoxModelAliases(model), model, model)
	}
	require.True(t, ppVideoModelBelongsToPlatform(PlatformFoxSeedance, foxTest25SecPublic))
	require.False(t, ppVideoModelKnownForeignToPlatform(PlatformFoxSeedance, foxTest25SecPublic))
	// The variant answers only to its own public name; the per-request model keeps both of its names.
	require.Equal(t, []string{foxTest25SecPublic}, ppVideoFoxModelAliases(foxTest25SecPublic))
	require.Equal(t, []string{foxTest25SecPublic}, ppVideoPricingModelAliases(PlatformFoxSeedance, foxTest25SecPublic))
	require.Equal(t, []string{foxTest25FullPublic, foxTest25Full}, ppVideoFoxModelAliases(foxTest25Full))
	require.Equal(t, foxTest25FullPublic, PPVideoPublicModelName(PlatformFoxSeedance, foxTest25Full))
	require.Equal(t, foxTest25SecPublic, PPVideoPublicModelName(PlatformFoxSeedance, foxTest25SecPublic))
	require.False(t, ppVideoModelBelongsToPlatform(PlatformFoxSeedance, "other"))
	require.True(t, ppVideoModelKnownForeignToPlatform(PlatformXMSeedance, foxTest25FullPublic))
	// The other platforms keep their own names: a sibling platform's model is not a fox model.
	require.False(t, ppVideoModelBelongsToPlatform(PlatformFoxSeedance, v6kTestProPublic))
	require.False(t, ppVideoModelBelongsToPlatform(PlatformV6KSeedance, foxTest25FullPublic))

	require.Equal(t, []string{foxTest25FullPublic, foxTest20FullPublic},
		filterPPVideoPublicModelsForPlatform(PlatformFoxSeedance, []string{foxTest25Full, foxTest25FullPublic, "other", foxTest20Full}))
	require.Equal(t, foxTest25FlashPublic, PPVideoPublicModelName(PlatformFoxSeedance, foxTest25Flash))
	require.Equal(t, "other", PPVideoPublicModelName(PlatformFoxSeedance, "other"))
	require.Equal(t, []string{foxTest25FullPublic, foxTest25Full}, ppVideoPricingModelAliases(PlatformFoxSeedance, "SD-2.5-满血"))
}

func TestFoxSeedanceModelSyncUsesLocalTable(t *testing.T) {
	t.Parallel()

	models, err := (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformFoxSeedance, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"},
	})
	require.NoError(t, err)
	require.Equal(t, foxModelNames(), models)

	_, err = (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &Account{
		Platform: PlatformFoxSeedance, Type: AccountTypeAPIKey,
	})
	require.Error(t, err)
}

func TestFoxSeedanceUpstreamPathsHeadersAndResponses(t *testing.T) {
	t.Parallel()

	createPath, err := PPVideoUpstreamPath(PlatformFoxSeedance, PPVideoOperationGeneric, "")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos", createPath)
	statusPath, err := PPVideoStatusUpstreamPath(PlatformFoxSeedance, PPVideoOperationGeneric, "task/one")
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/task%2Fone", statusPath)

	headers, err := PPVideoRequestHeaders(PlatformFoxSeedance, "fox-key")
	require.NoError(t, err)
	require.Equal(t, "Bearer fox-key", headers.Get("Authorization"))
	// The supplier says a lost answer must be reconciled, never re-sent: no key is sent.
	require.Empty(t, headers.Get("Idempotency-Key"))

	require.True(t, ppVideoTaskUsesAuthenticatedContent(PlatformFoxSeedance))
	require.True(t, PPVideoTaskCanStreamContent(PlatformFoxSeedance))

	for _, tc := range []struct{ body, want string }{
		{`{"id":"task_1","status":"queued"}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"in_progress","progress":40}`, PPVideoTaskStatusProcessing},
		{`{"id":"task_1","status":"completed"}`, PPVideoTaskStatusSucceeded},
		{`{"id":"task_1","status":"failed","error":{"code":"invalid_asset_media","message":"image cannot be decoded"}}`, PPVideoTaskStatusFailed},
	} {
		parsed, err := ParsePPVideoResponse(PlatformFoxSeedance, []byte(tc.body))
		require.NoError(t, err, tc.body)
		require.Equal(t, "task_1", parsed.TaskID, tc.body)
		require.Equal(t, tc.want, parsed.Status, tc.body)
	}
}

func TestFoxSeedancePublicResponse(t *testing.T) {
	t.Parallel()

	public := PPVideoPublicRequest{Model: foxTest25Full}
	raw := `{"id":"task_1","model":"` + foxTest25Full + `","status":"completed","progress":100,` +
		`"video_url":"https://newapi.foxfoxiiix.xyz/v1/videos/task_1/content","cost":4.29,"final_cost":4.29,"price":5,"usage":{"total_tokens":1}}`
	parsed, err := ParsePPVideoResponse(PlatformFoxSeedance, []byte(raw))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformFoxSeedance, []byte(raw), public, parsed)
	require.Equal(t, "succeeded", gjson.GetBytes(normalized, "status").String())
	require.Equal(t, foxTest25FullPublic, gjson.GetBytes(normalized, "model").String())
	require.Equal(t, "/v1/videos/task_1/content", gjson.GetBytes(normalized, "video_url").String())
	for _, field := range []string{"cost", "final_cost", "price"} {
		require.False(t, gjson.GetBytes(normalized, field).Exists(), field)
	}
	require.NotContains(t, string(normalized), "foxfoxiiix")
	require.NotContains(t, string(normalized), "满血")
}

func TestFoxSeedanceNormalizesNativeRequest(t *testing.T) {
	t.Parallel()

	const (
		a  = "https://example.com/a.png"
		v  = "https://example.com/v.mp4"
		au = "https://example.com/au.mp3"
	)
	for _, tc := range []struct{ name, body, want string }{
		{
			name: "the resolution may be left out: 720p is sent (the supplier's own default is 480p)",
			body: `{"model":"` + foxTest25FullPublic + `","prompt":"x","duration":6}`,
			want: `{"model":"` + foxTest25Full + `","prompt":"x","seconds":6,"resolution":"720p"}`,
		},
		{
			name: "the upstream id is accepted; seconds as a string; ratio is sent as aspect_ratio",
			body: `{"model":"` + foxTest20Full + `","prompt":"x","seconds":"6","ratio":"9:21","resolution":"720p"}`,
			want: `{"model":"` + foxTest20Full + `","prompt":"x","seconds":6,"resolution":"720p","aspect_ratio":"9:21"}`,
		},
		{
			name: "equal ratio aliases agree",
			body: `{"model":"` + foxTest25FlashPublic + `","prompt":"x","duration":5,"ratio":"1:1","aspect_ratio":"1:1"}`,
			want: `{"model":"` + foxTest25Flash + `","prompt":"x","seconds":5,"resolution":"720p","aspect_ratio":"1:1"}`,
		},
		{
			name: "omni_reference_task_type reference is accepted and not forwarded",
			body: `{"model":"` + foxTest25FlashPublic + `","prompt":"x","duration":5,"omni_reference_task_type":"reference"}`,
			want: `{"model":"` + foxTest25Flash + `","prompt":"x","seconds":5,"resolution":"720p"}`,
		},
		{
			name: "references are sent under the upstream's array names, in order",
			body: `{"model":"` + foxTest25FullPublic + `","prompt":"x","duration":5,"images":["` + a + `","` + a + `?2"],"videos":["` + v + `"],"audio_urls":["` + au + `"]}`,
			want: `{"model":"` + foxTest25Full + `","prompt":"x","seconds":5,"resolution":"720p","image_urls":["` + a + `","` + a + `?2"],"video_urls":["` + v + `"],"audio_urls":["` + au + `"]}`,
		},
		{
			name: "a reference audio next to a reference image is fine on the 2.0 model",
			body: `{"model":"` + foxTest20FullPublic + `","prompt":"x","duration":15,"image_urls":["` + a + `"],"audio_urls":["` + au + `"]}`,
			want: `{"model":"` + foxTest20Full + `","prompt":"x","seconds":15,"resolution":"720p","image_urls":["` + a + `"],"audio_urls":["` + au + `"]}`,
		},
		{
			name: "a reference audio alone is fine on the 2.5 models",
			body: `{"model":"` + foxTest25FlashPublic + `","prompt":"x","duration":5,"audios":["` + au + `"]}`,
			want: `{"model":"` + foxTest25Flash + `","prompt":"x","seconds":5,"resolution":"720p","audio_urls":["` + au + `"]}`,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, _, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
		})
	}
}

func TestFoxSeedancePublicRequestAndBillingMetadata(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ model, upstream string }{
		{foxTest25FullPublic, foxTest25Full},
		{foxTest20Full, foxTest20Full},
		{foxTest25FlashPublic, foxTest25Flash},
	} {
		prepared, public, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(
			`{"model":"`+tc.model+`","prompt":"x","duration":12,"images":["`+foxTestMedia+`"]}`))
		require.NoError(t, err, tc.model)
		name, ok := ppVideoFoxPublicModel(tc.upstream)
		require.True(t, ok, tc.upstream)
		require.Equal(t, name, public.Model)
		require.Equal(t, tc.upstream, public.UpstreamModel)
		require.Equal(t, tc.upstream, gjson.GetBytes(prepared, "model").String())
		require.Equal(t, int64(12000), public.DurationMilliseconds)
		require.Equal(t, 1, public.VideoCount)
		require.Equal(t, "720p", public.Resolution)
		require.True(t, public.HasImage)

		meta := PPVideoBillingMetadataFromRequest(PlatformFoxSeedance, prepared)
		require.Equal(t, PlatformFoxSeedance, meta.Platform)
		require.Equal(t, tc.upstream, meta.Model)
		require.Equal(t, 12, meta.RequestedDurationSeconds)
		require.Equal(t, "720p", meta.VideoResolution)
	}
}

func TestFoxSeedanceRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	const ref = `"` + foxTestMedia + `"`
	full25 := `{"model":"` + foxTest25FullPublic + `","prompt":"x",`
	full20 := `{"model":"` + foxTest20FullPublic + `","prompt":"x",`
	flash := `{"model":"` + foxTest25FlashPublic + `","prompt":"x",`
	for _, tc := range []struct{ name, body, want string }{
		{"missing model", `{"prompt":"x","duration":5}`, "model is required"},
		{"unknown model", `{"model":"nope","prompt":"x","duration":5}`, "is not available"},
		{"missing prompt", `{"model":"` + foxTest25FullPublic + `","duration":5}`, "prompt is required"},
		{"missing duration", full25 + `"resolution":"720p"}`, "duration is required"},
		{"2.5 below 5 s", full25 + `"duration":4}`, "from 5 to 30 seconds"},
		{"2.5 above 30 s", full25 + `"duration":31}`, "from 5 to 30 seconds"},
		{"2.0 below 5 s", full20 + `"duration":4}`, "from 5 to 15 seconds"},
		{"2.0 above 15 s", full20 + `"duration":16}`, "from 5 to 15 seconds"},
		{"flash above 30 s", flash + `"duration":31}`, "from 5 to 30 seconds"},
		{"automatic duration", full25 + `"duration":-1}`, "from 5 to 30 seconds"},
		{"fractional duration", full25 + `"duration":5.5}`, "integer"},
		{"1080p is not opened", full25 + `"duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"4k is not opened on 2.0", full20 + `"duration":5,"resolution":"4k"}`, "resolution must be 480p, 720p"},
		{"flash refuses 1080p", flash + `"duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"unknown resolution", full25 + `"duration":5,"resolution":"2k"}`, "resolution must be 480p, 720p"},
		{"the per-second variant refuses 1080p too", `{"model":"` + foxTest25SecPublic + `","prompt":"x","duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"ratio outside the set", full25 + `"duration":5,"ratio":"5:4"}`, "ratio must be one of"},
		{"flash has no 9:21", flash + `"duration":5,"ratio":"9:21"}`, "ratio must be one of 16:9, 9:16, 1:1, 4:3, 3:4, 21:9"},
		{"adaptive is not offered", flash + `"duration":5,"ratio":"adaptive"}`, "ratio must be one of"},
		{"ratio that is not a string", full25 + `"duration":5,"ratio":1}`, "must be a string"},
		{"ratio aliases disagree", full25 + `"duration":5,"ratio":"16:9","aspect_ratio":"9:16"}`, "must have the same value"},
		{"size is not offered", full25 + `"duration":5,"size":"1280x720"}`, "does not support size"},
		{"mode is not offered", full25 + `"duration":5,"mode":"reference"}`, "does not support mode"},
		{"edit is not offered", flash + `"duration":5,"omni_reference_task_type":"edit"}`, "omni_reference_task_type"},
		{"extend is not offered", flash + `"duration":5,"omni_reference_task_type":"extend"}`, "omni_reference_task_type"},
		{"2.5 too many images", full25 + `"duration":5,"images":[` + repeatedJijiuItems(ref, 31) + `]}`, "at most 30 reference images"},
		{"2.5 too many videos", full25 + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 11) + `]}`, "at most 10 reference videos"},
		{"2.5 too many audios", full25 + `"duration":5,"audios":[` + repeatedJijiuItems(ref, 11) + `]}`, "at most 10 reference audios"},
		{"2.0 too many images", full20 + `"duration":5,"images":[` + repeatedJijiuItems(ref, 10) + `]}`, "at most 9 reference images"},
		{"2.0 too many videos", full20 + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference videos"},
		{"2.0 too many audios", full20 + `"duration":5,"images":[` + ref + `],"audios":[` + repeatedJijiuItems(ref, 4) + `]}`, "at most 3 reference audios"},
		{"flash too many images", flash + `"duration":5,"images":[` + repeatedJijiuItems(ref, 11) + `]}`, "at most 10 reference images"},
		{"flash too many videos", flash + `"duration":5,"videos":[` + repeatedJijiuItems(ref, 6) + `]}`, "at most 5 reference videos"},
		{"flash too many audios", flash + `"duration":5,"audios":[` + repeatedJijiuItems(ref, 6) + `]}`, "at most 5 reference audios"},
		{"2.0 reference audio alone", full20 + `"duration":5,"audios":[` + ref + `]}`, "needs at least one reference image or video"},
		{"first frame", full25 + `"duration":5,"first_frame":` + ref + `}`, "does not support first or last frames"},
		{"input_reference is a frame", full25 + `"duration":5,"input_reference":` + ref + `}`, "does not support first or last frames"},
		{"seed", full25 + `"duration":5,"seed":1}`, "does not support seed"},
		{"generate_audio", full25 + `"duration":5,"generate_audio":true}`, "does not support generate_audio"},
		{"assets on v1", full25 + `"duration":5,"assets":[{"type":"image","url":` + ref + `}]}`, "unified v2 endpoint"},
		{"plain http media", full25 + `"duration":5,"images":["http://example.com/1.png"]}`, "must be a public HTTPS URL"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.ErrorContains(t, err, tc.want)
		})
	}

	// The documented upper limits are accepted.
	for _, tc := range []struct {
		head          string
		seconds       int
		img, vid, aud int
	}{
		{full25, 30, 30, 10, 10},
		{full20, 15, 9, 3, 3},
		{flash, 30, 10, 5, 5},
	} {
		body := fmt.Sprintf(`%s"duration":%d,"resolution":"720p","images":[%s],"videos":[%s],"audios":[%s]}`,
			tc.head, tc.seconds, repeatedJijiuItems(ref, tc.img), repeatedJijiuItems(ref, tc.vid), repeatedJijiuItems(ref, tc.aud))
		prepared, _, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(body))
		require.NoError(t, err, tc.head)
		require.Len(t, gjson.GetBytes(prepared, "image_urls").Array(), tc.img)
		require.Len(t, gjson.GetBytes(prepared, "video_urls").Array(), tc.vid)
		require.Len(t, gjson.GetBytes(prepared, "audio_urls").Array(), tc.aud)
	}
}

func TestTranslatePPVideoUnifiedRequestToFox(t *testing.T) {
	t.Parallel()

	translated, err := TranslatePPVideoUnifiedRequest(PlatformFoxSeedance, []byte(`{
		"model": "`+foxTest25FullPublic+`",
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
	prepared, _, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, translated)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model": "`+foxTest25Full+`",
		"prompt": "@image1 在街道上与@image2 对话",
		"seconds": 5,
		"resolution": "720p",
		"aspect_ratio": "16:9",
		"image_urls": ["https://cdn.example.com/person.jpg", "https://cdn.example.com/other.jpg"],
		"video_urls": ["https://cdn.example.com/ref.mp4"],
		"audio_urls": ["https://cdn.example.com/voice.mp3"]
	}`, string(prepared))

	for _, tc := range []struct{ name, body, want string }{
		{"no frames", `{"model":"` + foxTest25FullPublic + `","prompt":"x","duration":5,"assets":[{"type":"image","role":"first_frame","url":"https://cdn.example.com/a.png"}]}`, "first_frame"},
		{"no audio switch", `{"model":"` + foxTest25FullPublic + `","prompt":"x","duration":5,"generate_audio":true}`, "generate_audio"},
		{"no seed", `{"model":"` + foxTest25FullPublic + `","prompt":"x","duration":5,"seed":7}`, "seed"},
		{"prompt is required", `{"model":"` + foxTest25FullPublic + `","duration":5}`, "prompt"},
		{"duration is required", `{"model":"` + foxTest25FullPublic + `","prompt":"x"}`, "duration"},
		{"model is required", `{"prompt":"x","duration":5}`, "model"},
	} {
		_, err := TranslatePPVideoUnifiedRequest(PlatformFoxSeedance, []byte(tc.body))
		require.ErrorContains(t, err, tc.want, tc.name)
	}

	// Rules that live in the native normalizer apply to v2 requests as well.
	for _, tc := range []struct{ name, body, want string }{
		{"2.0 duration out of range", `{"model":"` + foxTest20FullPublic + `","prompt":"x","duration":16}`, "from 5 to 15 seconds"},
		{"resolution outside the model", `{"model":"` + foxTest25FlashPublic + `","prompt":"x","duration":5,"resolution":"1080p"}`, "resolution must be 480p, 720p"},
		{"too many reference videos on 2.0", `{"model":"` + foxTest20FullPublic + `","prompt":"x","duration":5,"assets":[` +
			`{"type":"image","url":"https://cdn.example.com/a.png"},{"type":"video","url":"https://cdn.example.com/1.mp4"},{"type":"video","url":"https://cdn.example.com/2.mp4"},` +
			`{"type":"video","url":"https://cdn.example.com/3.mp4"},{"type":"video","url":"https://cdn.example.com/4.mp4"}]}`, "at most 3 reference videos"},
	} {
		translated, err := TranslatePPVideoUnifiedRequest(PlatformFoxSeedance, []byte(tc.body))
		require.NoError(t, err, tc.name)
		_, _, err = PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, translated)
		require.ErrorContains(t, err, tc.want, tc.name)
	}
}

func TestUnifiedFoxRequestMatchesNativeRequest(t *testing.T) {
	t.Parallel()

	requireUnifiedMatchesNative(t, PlatformFoxSeedance,
		`{
			"model": "`+foxTest25FlashPublic+`",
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
			"model": "`+foxTest25FlashPublic+`",
			"prompt": "夕阳下的海边，一只猫沿沙滩奔跑",
			"duration": 8,
			"resolution": "720p",
			"ratio": "9:16",
			"images": ["https://cdn.example.com/cat.png"],
			"audios": ["https://cdn.example.com/voice.mp3"]
		}`,
	)
}

func TestFoxSeedanceCapabilitiesQuoteAndHubLines(t *testing.T) {
	t.Parallel()

	full25 := PPVideoCapabilitiesForModel(PlatformFoxSeedance, foxTest25FullPublic)
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 30}, full25.Duration)
	require.Equal(t, []string{"480p", "720p"}, full25.Resolutions)
	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "9:21"}, full25.Ratios)
	require.Equal(t, []int{30, 10, 10}, []int{*full25.Assets.ReferenceImages, *full25.Assets.ReferenceVideos, *full25.Assets.ReferenceAudios})
	require.False(t, *full25.Assets.FirstLastFrame)
	require.False(t, *full25.GenerateAudio)

	full20 := PPVideoCapabilitiesForModel(PlatformFoxSeedance, foxTest20Full)
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 15}, full20.Duration)
	require.Equal(t, []int{9, 3, 3}, []int{*full20.Assets.ReferenceImages, *full20.Assets.ReferenceVideos, *full20.Assets.ReferenceAudios})

	flash := PPVideoCapabilitiesForModel(PlatformFoxSeedance, foxTest25FlashPublic)
	require.Equal(t, &PPVideoDurationRange{Min: 5, Max: 30}, flash.Duration)
	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}, flash.Ratios)
	require.Equal(t, []int{10, 5, 5}, []int{*flash.Assets.ReferenceImages, *flash.Assets.ReferenceVideos, *flash.Assets.ReferenceAudios})
	require.Nil(t, PPVideoCapabilitiesForModel(PlatformFoxSeedance, "other").Duration)

	// The price estimate enforces the same limits as the submission.
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformFoxSeedance, foxTest25FullPublic, "", 10)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformFoxSeedance, foxTest20Full, "720p", 15)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)
	for _, tc := range []struct {
		model, resolution string
		seconds           int
	}{
		{foxTest25FullPublic, "1080p", 10},
		{foxTest25FlashPublic, "1080p", 10},
		{foxTest25SecPublic, "1080p", 10},
		{foxTest25FullPublic, "720p", 4},
		{foxTest20FullPublic, "720p", 16},
		{"other", "720p", 10},
	} {
		_, ok = normalizeMediaQuoteVideoSpec(PlatformFoxSeedance, tc.model, tc.resolution, tc.seconds)
		require.False(t, ok, "%+v", tc)
	}
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformSeedanceHub, "Seedance2.5--480p/720p--满血--按次--FOX", "480p", 10)
	require.True(t, ok)
	require.Equal(t, "480p", resolution)
	// An earlier line name still resolves to the line.
	resolution, ok = normalizeMediaQuoteVideoSpec(PlatformSeedanceHub, "Seedance2.5--720p--满血--按次--FOX", "720p", 10)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)

	// Every model of the table is one visible per-request line of the aggregate group, tag FOX.
	wantNames := map[string]string{
		foxTest25FullPublic:  "Seedance2.5--480p/720p--满血--按次--FOX",
		foxTest20FullPublic:  "Seedance2.0--480p/720p--满血--按次--FOX",
		foxTest25FlashPublic: "Seedance2.5--480p/720p--flash--按次--FOX",
		foxTest25SecPublic:   "Seedance2.5--480p/720p--满血--按秒--FOX",
	}
	count := 0
	for _, line := range SeedanceHubLines() {
		if line.Platform != PlatformFoxSeedance {
			continue
		}
		count++
		spec, found := foxModelSpecFor(line.Model)
		require.True(t, found, line.Name)
		require.Equal(t, spec.publicName(), line.Model, line.Name)
		require.Equal(t, wantNames[line.Model], line.Name)
		wantBilling := BillingModePerRequest
		if foxIsPerSecondVariant(spec) {
			wantBilling = BillingModeVideo
		}
		require.Equal(t, wantBilling, line.Billing, line.Name)
		require.False(t, line.Hidden, line.Name)
		names := []string{line.Name, line.Model}
		if !foxIsPerSecondVariant(spec) {
			// The upstream id belongs to the per-request line, not to the per-second variant.
			names = append(names, spec.Name)
		}
		for _, name := range names {
			byName, found := SeedanceHubLineByName(name)
			require.True(t, found, name)
			require.Equal(t, line.Name, byName.Name)
		}
		_, found = SeedanceHubLineFor(PlatformXMSeedance, line.Model)
		require.False(t, found, line.Name)
		require.Equal(t, PPVideoCapabilitiesForModel(PlatformFoxSeedance, spec.Name).Duration,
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
	require.Equal(t, len(foxSeedanceModels), count)
}

func foxTestAccount() *Account {
	return &Account{ID: 11, Platform: PlatformFoxSeedance, Type: AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "fox-key"}}
}

// The result is the file itself (or a redirect the HTTP client follows): it is streamed as is, with
// the Range header forwarded and the key sent to the supplier's own site only.
func TestFoxContentIsStreamedFromTheDefaultSite(t *testing.T) {
	t.Parallel()

	upstream := &oponeUpstreamRecorder{responses: []*http.Response{xmTestResponse(http.StatusPartialContent, "video/mp4", "video")}}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	resp, err := svc.ForwardPPVideoContent(context.Background(), foxTestAccount(), "task_1", "bytes=0-4", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "video", string(body))
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "https://newapi.foxfoxiiix.xyz/v1/videos/task_1/content", upstream.requests[0].URL.String())
	require.Equal(t, "Bearer fox-key", upstream.requests[0].Header.Get("Authorization"))
	require.Equal(t, "bytes=0-4", upstream.requests[0].Header.Get("Range"))
}

// The per-second variant of sd-2.5-满血 (2026-11-24): the same upstream model and request as the
// per-request model, told apart by its public name, so each can have its own channel price.
func TestFoxSeedancePerSecondVariant(t *testing.T) {
	t.Parallel()

	const body = `"prompt":"x","duration":12,"ratio":"9:16","images":["` + foxTestMedia + `"]}`
	basePrepared, basePublic, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+foxTest25FullPublic+`",`+body))
	require.NoError(t, err)
	variantPrepared, variantPublic, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+foxTest25SecPublic+`",`+body))
	require.NoError(t, err)

	// Upstream sees the same request, with the real upstream id.
	require.JSONEq(t, string(basePrepared), string(variantPrepared))
	require.Equal(t, foxTest25Full, gjson.GetBytes(variantPrepared, "model").String())

	// The public request keeps the name the client asked for, which is what the price is read under.
	require.Equal(t, foxTest25FullPublic, basePublic.Model)
	require.Equal(t, foxTest25SecPublic, variantPublic.Model)
	require.Equal(t, foxTest25Full, variantPublic.UpstreamModel)
	require.Equal(t, int64(12000), variantPublic.DurationMilliseconds)
	require.Equal(t, "720p", variantPublic.Resolution)

	// The upstream id still means the per-request model.
	_, byUpstream, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+foxTest25Full+`",`+body))
	require.NoError(t, err)
	require.Equal(t, foxTest25FullPublic, byUpstream.Model)

	// The variant has the limits of its model.
	_, _, err = PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+foxTest25SecPublic+`","prompt":"x","duration":31}`))
	require.ErrorContains(t, err, "from 5 to 30 seconds")
	_, _, err = PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+foxTest25SecPublic+`","prompt":"x","duration":5,"resolution":"1080p"}`))
	require.ErrorContains(t, err, "resolution must be 480p, 720p")

	// The response and the model list show the variant under its own name.
	raw := `{"id":"task_1","model":"` + foxTest25Full + `","status":"completed","video_url":"https://newapi.foxfoxiiix.xyz/v1/videos/task_1/content"}`
	parsed, err := ParsePPVideoResponse(PlatformFoxSeedance, []byte(raw))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformFoxSeedance, []byte(raw), variantPublic, parsed)
	require.Equal(t, foxTest25SecPublic, gjson.GetBytes(normalized, "model").String())
	require.Equal(t, []string{foxTest25FullPublic, foxTest25SecPublic},
		filterPPVideoPublicModelsForPlatform(PlatformFoxSeedance, []string{foxTest25Full, foxTest25SecPublic}))

	// Resolutions, length, references and ratios are the same as for the per-request model.
	baseCaps := PPVideoCapabilitiesForModel(PlatformFoxSeedance, foxTest25FullPublic)
	variantCaps := PPVideoCapabilitiesForModel(PlatformFoxSeedance, foxTest25SecPublic)
	require.Equal(t, baseCaps.Duration, variantCaps.Duration)
	require.Equal(t, baseCaps.Ratios, variantCaps.Ratios)
	require.Equal(t, baseCaps.Assets, variantCaps.Assets)
	require.Equal(t, []string{"480p", "720p"}, baseCaps.Resolutions)
	require.Equal(t, baseCaps.Resolutions, variantCaps.Resolutions)
	resolution, ok := normalizeMediaQuoteVideoSpec(PlatformFoxSeedance, foxTest25SecPublic, "", 10)
	require.True(t, ok)
	require.Equal(t, "720p", resolution)

	// Aggregate group: two separate lines (their prices are configured under the line names), the
	// upstream id belongs to the per-request line, and both run the same upstream model.
	const baseLine, secLine = "Seedance2.5--480p/720p--满血--按次--FOX", "Seedance2.5--480p/720p--满血--按秒--FOX"
	lineByUpstream, ok := SeedanceHubLineByName(foxTest25Full)
	require.True(t, ok)
	require.Equal(t, baseLine, lineByUpstream.Name)
	for _, tc := range []struct {
		line    string
		billing BillingMode
	}{{baseLine, BillingModePerRequest}, {secLine, BillingModeVideo}} {
		resolved, rewritten, err := ResolveSeedanceHubRequest([]byte(`{"model":"` + tc.line + `","prompt":"x","duration":5}`))
		require.NoError(t, err, tc.line)
		require.Equal(t, tc.line, resolved.Name)
		require.Equal(t, tc.billing, resolved.Billing, tc.line)
		prepared, _, err := PreparePPVideoRequestBody(resolved.Platform, PPVideoOperationGeneric, rewritten)
		require.NoError(t, err, tc.line)
		require.Equal(t, foxTest25Full, gjson.GetBytes(prepared, "model").String(), tc.line)
	}
}

// 480p was opened on 2026-11-25 and the three per-request lines and the per-second line were renamed from "--720p--" to
// "--480p/720p--". The earlier names stay accepted, and the channel price and the line routes saved
// under them keep applying.
func TestFoxSeedance480pAndRenamedLines(t *testing.T) {
	t.Parallel()

	renamed := []struct{ current, legacy, model, upstream string }{
		{"Seedance2.5--480p/720p--满血--按次--FOX", "Seedance2.5--720p--满血--按次--FOX", foxTest25FullPublic, foxTest25Full},
		{"Seedance2.0--480p/720p--满血--按次--FOX", "Seedance2.0--720p--满血--按次--FOX", foxTest20FullPublic, foxTest20Full},
		{"Seedance2.5--480p/720p--flash--按次--FOX", "Seedance2.5--720p--flash--按次--FOX", foxTest25FlashPublic, foxTest25Flash},
		{"Seedance2.5--480p/720p--满血--按秒--FOX", "Seedance2.5--720p--满血--按秒--FOX", foxTest25SecPublic, foxTest25Full},
	}
	for _, tc := range renamed {
		for _, name := range []string{tc.current, tc.legacy} {
			line, ok := SeedanceHubLineByName(name)
			require.True(t, ok, name)
			require.Equal(t, tc.current, line.Name, name)
			require.Equal(t, []string{tc.legacy}, line.LegacyNames, name)
			require.False(t, line.Hidden, name)

			// 480p and 720p both reach the upstream as such through either line name; nothing else does.
			for _, resolution := range []string{"480p", "720p"} {
				resolved, body, err := ResolveSeedanceHubRequest([]byte(`{"model":"` + name + `","prompt":"x","duration":5,"resolution":"` + resolution + `"}`))
				require.NoError(t, err, name)
				prepared, _, err := PreparePPVideoRequestBody(resolved.Platform, PPVideoOperationGeneric, body)
				require.NoError(t, err, name+" "+resolution)
				require.Equal(t, tc.upstream, gjson.GetBytes(prepared, "model").String())
				require.Equal(t, resolution, gjson.GetBytes(prepared, "resolution").String())
				require.Equal(t, resolution, PPVideoBillingMetadataFromRequest(PlatformFoxSeedance, prepared).VideoResolution)
			}
		}
		// Without a resolution the default stays 720p.
		prepared, _, err := PreparePPVideoRequestBody(PlatformFoxSeedance, PPVideoOperationGeneric, []byte(`{"model":"`+tc.model+`","prompt":"x","duration":5}`))
		require.NoError(t, err)
		require.Equal(t, "720p", gjson.GetBytes(prepared, "resolution").String())
		// The names are unique across the whole table (each name answers to one line).
		require.Equal(t, 1, countHubLinesAnsweringTo(tc.legacy), tc.legacy)
		require.Equal(t, 1, countHubLinesAnsweringTo(tc.current), tc.current)
	}

	// A route saved under an earlier line name still applies to the renamed line; a row under the
	// current name wins when both exist; names of other lines are untouched.
	const target = "Seedance2.5--720p--pro--按次--W"
	routes := ppVideoLineRoutesFromStored(map[string]string{
		"Seedance2.5--720p--满血--按次--FOX": target,
	})
	require.Equal(t, target, routes[seedanceHubKey("Seedance2.5--480p/720p--满血--按次--FOX")])
	routes = ppVideoLineRoutesFromStored(map[string]string{
		"Seedance2.5--720p--满血--按次--FOX":      "old-target",
		"Seedance2.5--480p/720p--满血--按次--FOX": "new-target",
		"Seedance2.5--720p--pro--按次--W":       "other",
	})
	require.Equal(t, "new-target", routes[seedanceHubKey("Seedance2.5--480p/720p--满血--按次--FOX")])
	require.Equal(t, "other", routes[seedanceHubKey("Seedance2.5--720p--pro--按次--W")])
	require.Len(t, routes, 2)
}

func countHubLinesAnsweringTo(name string) int {
	count := 0
	for _, line := range SeedanceHubLines() {
		for _, candidate := range line.allNames() {
			if seedanceHubKey(candidate) == seedanceHubKey(name) {
				count++
				break
			}
		}
	}
	return count
}
