package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	evenTestFlat    = "even-sd2.5-A"
	evenTestDoubao  = "doubao-seedance-2-0-fast-260128"
	evenTestFast    = "sd-2-E6"
	evenTestFast25  = "even-sd-2.5-30s"
	evenTestPlain   = "video-ultra-720p"
	evenTestMedia   = "https://example.com/1.png"
	evenTestVideo   = "https://example.com/v.mp4"
	evenTestAudio   = "https://example.com/a.mp3"
	evenTestTaskID  = "task_385412"
	evenTestRowID   = "883"
	evenTestContent = "/v1/videos/" + evenTestTaskID + "/content"
)

func TestEvenSeedanceOpenModelSet(t *testing.T) {
	t.Parallel()

	// The table only holds the four announced models; every other non-empty name is accepted too
	// (the account whitelist and the channel price decide) and is shown under its own name.
	for _, model := range []string{evenTestFlat, evenTestFast, evenTestFast25, evenTestPlain, "even--seedance-2.0-4k", "brand-new-model"} {
		require.True(t, ppVideoModelBelongsToPlatform(PlatformEvenSeedance, model), model)
		require.False(t, ppVideoModelKnownForeignToPlatform(PlatformEvenSeedance, model), model)
		publicModel, ok := ppVideoEvenPublicModel(model)
		require.True(t, ok, model)
		require.Equal(t, model, publicModel)
		require.Equal(t, model, PPVideoPublicModelName(PlatformEvenSeedance, model))
		require.Nil(t, ppVideoEvenModelAliases(model), model)
	}
	require.False(t, ppVideoModelBelongsToPlatform(PlatformEvenSeedance, "  "))
	require.False(t, ppVideoIsEvenSeedanceModel(""))

	// This platform claims every name, so it must not make a name foreign to any other platform
	// (a name of another platform is still foreign to it).
	require.False(t, ppVideoModelKnownForeignToPlatform(PlatformXMSeedance, "brand-new-model"))
	require.False(t, ppVideoModelKnownForeignToPlatform(PlatformJYYSeedance, "brand-new-model"))

	// Model sync keeps every upstream name (open discovery).
	require.Equal(t, []string{"a", "b"}, filterUpstreamModelsForPlatform(PlatformEvenSeedance, []string{"a", "b"}))
	require.Equal(t, []string{evenTestFlat, evenTestFast},
		filterPPVideoPublicModelsForPlatform(PlatformEvenSeedance, []string{evenTestFlat, evenTestFlat, "", evenTestFast}))
}

func TestEvenSeedancePlatformRegistration(t *testing.T) {
	t.Parallel()

	require.True(t, IsPPVideoPlatform(PlatformEvenSeedance))
	require.True(t, IsPPVideoUnifiedPlatform(PlatformEvenSeedance))
	require.True(t, IsAllowedQuotaPlatform(PlatformEvenSeedance))
	require.True(t, IsSeedanceHubMemberPlatform(PlatformEvenSeedance))
	require.True(t, PPVideoGroupServesPlatform(PlatformSeedanceHub, PlatformEvenSeedance))
	require.True(t, ppVideoTaskUsesAuthenticatedContent(PlatformEvenSeedance))
	require.True(t, PPVideoTaskCanStreamContent(PlatformEvenSeedance))
	require.Equal(t, "even-seedance", PlatformEvenSeedance)
}

func TestEvenSeedanceUpstreamPathsAndHeaders(t *testing.T) {
	t.Parallel()

	createPath, err := PPVideoUpstreamPath(PlatformEvenSeedance, PPVideoOperationGeneric, "")
	require.NoError(t, err)
	require.Equal(t, "/v1/video/generations", createPath)
	statusPath, err := PPVideoStatusUpstreamPath(PlatformEvenSeedance, PPVideoOperationGeneric, "task/one")
	require.NoError(t, err)
	require.Equal(t, "/v1/video/generations/task%2Fone", statusPath)
	_, err = PPVideoStatusUpstreamPath(PlatformEvenSeedance, PPVideoOperationGeneric, "")
	require.Error(t, err)
	_, err = PPVideoUpstreamPath(PlatformEvenSeedance, PPVideoOperationCancel, "x")
	require.Error(t, err)

	headers, err := PPVideoRequestHeaders(PlatformEvenSeedance, "even-key")
	require.NoError(t, err)
	require.Equal(t, "Bearer even-key", headers.Get("Authorization"))
	require.Empty(t, headers.Get("Idempotency-Key"))
}

func TestEvenSeedanceParsesTheTaskEnvelope(t *testing.T) {
	t.Parallel()

	// The submit answer.
	parsed, err := ParsePPVideoResponse(PlatformEvenSeedance, []byte(`{"id":"`+evenTestTaskID+`","task_id":"`+evenTestTaskID+`","object":"video","status":"queued","created_at":1790224802}`))
	require.NoError(t, err)
	require.Equal(t, evenTestTaskID, parsed.TaskID)
	require.Equal(t, PPVideoTaskStatusProcessing, parsed.Status)

	envelope := func(status, failReason, resultURL string) []byte {
		return []byte(`{"code":"success","message":"","data":{"id":` + evenTestRowID + `,"task_id":"` + evenTestTaskID +
			`","status":"` + status + `","progress":"100%","fail_reason":"` + failReason + `","result_url":"` + resultURL +
			`","created_at":1790224802,"finish_time":1790227431}}`)
	}

	// Only data.status decides; the numeric row id in data.id is never taken for the task id.
	for _, status := range []string{"NOT_START", "SUBMITTED", "QUEUED", "IN_PROGRESS", "UNKNOWN"} {
		parsed, err := ParsePPVideoResponse(PlatformEvenSeedance, envelope(status, "", ""))
		require.NoError(t, err, status)
		require.Equal(t, evenTestTaskID, parsed.TaskID, status)
		require.Equal(t, PPVideoTaskStatusProcessing, parsed.Status, status)
	}

	parsed, err = ParsePPVideoResponse(PlatformEvenSeedance, envelope("SUCCESS", "", "https://newapi.nskeven.uk"+evenTestContent))
	require.NoError(t, err)
	require.Equal(t, evenTestTaskID, parsed.TaskID)
	require.Equal(t, PPVideoTaskStatusSucceeded, parsed.Status)
	require.Empty(t, parsed.ErrorMessage)

	// A non-empty fail_reason on a successful task is not an error: the status is the only authority.
	parsed, err = ParsePPVideoResponse(PlatformEvenSeedance, envelope("SUCCESS", "proxy debug note", "https://newapi.nskeven.uk"+evenTestContent))
	require.NoError(t, err)
	require.Equal(t, PPVideoTaskStatusSucceeded, parsed.Status)

	// A failed task is HTTP 200 with FAILURE; its reason is data.fail_reason.
	parsed, err = ParsePPVideoResponse(PlatformEvenSeedance, envelope("FAILURE", "生成被拒绝，内容安全审核未通过", ""))
	require.NoError(t, err)
	require.Equal(t, PPVideoTaskStatusFailed, parsed.Status)
	require.Equal(t, "生成被拒绝，内容安全审核未通过", parsed.ErrorMessage)

	// Billing uses the requested seconds, never anything echoed by the answer.
	require.Zero(t, parsed.GeneratedDurationMilliseconds)
}

func TestEvenSeedancePublicResponse(t *testing.T) {
	t.Parallel()

	public := PPVideoPublicRequest{Model: evenTestFlat}
	done := `{"code":"success","message":"","data":{"id":883,"task_id":"` + evenTestTaskID + `","status":"SUCCESS","progress":"100%","fail_reason":"",` +
		`"result_url":"https://newapi.nskeven.uk` + evenTestContent + `","created_at":1790224802,"finish_time":1790227431,` +
		`"data":{"status":"SUCCEEDED","proxy":"10.0.0.1:8080"}}}`
	parsed, err := ParsePPVideoResponse(PlatformEvenSeedance, []byte(done))
	require.NoError(t, err)
	normalized := NormalizePPVideoPublicResponse(PlatformEvenSeedance, []byte(done), public, parsed)
	require.Equal(t, "succeeded", gjson.GetBytes(normalized, "status").String())
	require.Equal(t, evenTestTaskID, gjson.GetBytes(normalized, "id").String())
	require.Equal(t, evenTestTaskID, gjson.GetBytes(normalized, "task_id").String())
	require.Equal(t, evenTestFlat, gjson.GetBytes(normalized, "model").String())
	// The upstream's address is replaced by this gateway's content endpoint.
	require.Equal(t, evenTestContent, gjson.GetBytes(normalized, "video_url").String())
	require.Equal(t, evenTestContent, gjson.GetBytes(normalized, "data.result_url").String())
	require.NotContains(t, string(normalized), "nskeven")
	// The numeric row id and the raw receipt are not passed on.
	require.False(t, gjson.GetBytes(normalized, "data.id").Exists())
	require.False(t, gjson.GetBytes(normalized, "data.data").Exists())
	require.NotContains(t, string(normalized), "10.0.0.1")

	// An address reported while the task is still running is not exposed.
	running := `{"code":"success","data":{"id":883,"task_id":"` + evenTestTaskID + `","status":"IN_PROGRESS","progress":"45%","result_url":"https://newapi.nskeven.uk/early.mp4"}}`
	parsed, err = ParsePPVideoResponse(PlatformEvenSeedance, []byte(running))
	require.NoError(t, err)
	normalized = NormalizePPVideoPublicResponse(PlatformEvenSeedance, []byte(running), public, parsed)
	require.Equal(t, "processing", gjson.GetBytes(normalized, "status").String())
	require.False(t, gjson.GetBytes(normalized, "video_url").Exists())
	require.NotContains(t, string(normalized), "early.mp4")
}

func TestEvenSeedanceNormalizesTheThreeRequestShapes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, body, want string }{
		{
			name: "flat shape: seconds becomes a string, the ratio is aspect_ratio, references stay at the top level",
			body: `{"model":"` + evenTestFlat + `","prompt":"@图1 跑","duration":8,"resolution":"720p","ratio":"9:16","images":["` + evenTestMedia + `"],"videos":["` + evenTestVideo + `"],"audios":["` + evenTestAudio + `"]}`,
			want: `{"model":"` + evenTestFlat + `","prompt":"@图1 跑","seconds":"8","resolution":"720p","aspect_ratio":"9:16","images":["` + evenTestMedia + `"],"videos":["` + evenTestVideo + `"],"audios":["` + evenTestAudio + `"]}`,
		},
		{
			name: "flat shape without references or ratio",
			body: `{"model":"` + evenTestPlain + `","prompt":"x","seconds":"5","resolution":"720p"}`,
			want: `{"model":"` + evenTestPlain + `","prompt":"x","seconds":"5","resolution":"720p"}`,
		},
		{
			name: "fast line: images at the top level, videos and audios in metadata",
			body: `{"model":"` + evenTestFast + `","prompt":"x","duration":8,"resolution":"720p","aspect_ratio":"16:9","images":["` + evenTestMedia + `"],"videos":["` + evenTestVideo + `"],"audios":["` + evenTestAudio + `"]}`,
			want: `{"model":"` + evenTestFast + `","prompt":"x","seconds":"8","resolution":"720p","aspect_ratio":"16:9","images":["` + evenTestMedia + `"],"metadata":{"videos":["` + evenTestVideo + `"],"audios":["` + evenTestAudio + `"]}}`,
		},
		{
			name: "fast line without videos and audios has no metadata",
			body: `{"model":"` + evenTestFast25 + `","prompt":"x","duration":30,"resolution":"720p","images":["` + evenTestMedia + `"]}`,
			want: `{"model":"` + evenTestFast25 + `","prompt":"x","seconds":"30","resolution":"720p","images":["` + evenTestMedia + `"]}`,
		},
		{
			name: "doubao shape: resolution, ratio and every reference inside metadata",
			body: `{"model":"` + evenTestDoubao + `","prompt":"x","duration":8,"resolution":"720p","ratio":"21:9","images":["` + evenTestMedia + `"],"videos":["` + evenTestVideo + `"],"audios":["` + evenTestAudio + `"]}`,
			want: `{"model":"` + evenTestDoubao + `","prompt":"x","seconds":"8","metadata":{"resolution":"720p","ratio":"21:9","content":[` +
				`{"type":"image_url","image_url":{"url":"` + evenTestMedia + `"},"role":"reference_image"},` +
				`{"type":"video_url","video_url":{"url":"` + evenTestVideo + `"},"role":"reference_video"},` +
				`{"type":"audio_url","audio_url":{"url":"` + evenTestAudio + `"},"role":"reference_audio"}]}}`,
		},
		{
			name: "doubao shape without references",
			body: `{"model":"` + evenTestDoubao + `","prompt":"x","seconds":"4","resolution":"480p"}`,
			want: `{"model":"` + evenTestDoubao + `","prompt":"x","seconds":"4","metadata":{"resolution":"480p"}}`,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prepared, public, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(prepared))
			// seconds is a string in every shape (a bare number is refused upstream).
			require.Equal(t, gjson.String, gjson.GetBytes(prepared, "seconds").Type)
			require.Equal(t, 1, public.VideoCount)
		})
	}
}

func TestEvenSeedanceShapeFollowsTheModelName(t *testing.T) {
	t.Parallel()

	for model, want := range map[string]string{
		"doubao-seedance-2-5-260628": evenShapeDoubao,
		"DOUBAO-SEEDANCE-2-0":        evenShapeDoubao,
		"sd-2-E4":                    evenShapeFastLine,
		"sd-2.5-E1":                  evenShapeFastLine,
		"wan-3.0-1080":               evenShapeFastLine,
		"even-sd-2.5-30s":            evenShapeFastLine,
		"even-sd2.5-A":               evenShapeFlat,
		"even-sd2.0-A":               evenShapeFlat,
		"even--seedance-2.0-720p":    evenShapeFlat,
		"video-ultra2.5-720p":        evenShapeFlat,
		"anything-else":              evenShapeFlat,
	} {
		require.Equal(t, want, evenShapeFor(model), model)
	}
}

func TestEvenSeedanceBillingMetadataReadsNestedResolution(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ model, body, resolution string }{
		{evenTestFlat, `{"model":"` + evenTestFlat + `","prompt":"x","duration":12,"resolution":"1080p"}`, "1080p"},
		{evenTestDoubao, `{"model":"` + evenTestDoubao + `","prompt":"x","duration":12,"resolution":"720p"}`, "720p"},
		{evenTestFast, `{"model":"` + evenTestFast + `","prompt":"x","duration":12,"resolution":"480p"}`, "480p"},
	} {
		prepared, public, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric, []byte(tc.body))
		require.NoError(t, err, tc.model)
		require.Equal(t, int64(12000), public.DurationMilliseconds)
		require.Equal(t, tc.resolution, public.Resolution)
		meta := PPVideoBillingMetadataFromRequest(PlatformEvenSeedance, prepared)
		require.Equal(t, PlatformEvenSeedance, meta.Platform)
		require.Equal(t, tc.model, meta.Model)
		require.Equal(t, 12, meta.RequestedDurationSeconds, tc.model)
		require.Equal(t, tc.resolution, meta.VideoResolution, tc.model)
	}
}

func TestEvenSeedanceRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	const ref = `"` + evenTestMedia + `"`
	flat := `{"model":"` + evenTestFlat + `","prompt":"x",`
	doubao := `{"model":"` + evenTestDoubao + `","prompt":"x",`
	fast := `{"model":"` + evenTestFast + `","prompt":"x",`
	for _, tc := range []struct{ name, body, want string }{
		{"missing model", `{"prompt":"x","duration":5,"resolution":"720p"}`, "model is required"},
		{"missing prompt", `{"model":"` + evenTestFlat + `","duration":5,"resolution":"720p"}`, "prompt is required"},
		{"missing duration", flat + `"resolution":"720p"}`, "duration is required"},
		{"missing resolution (the upstream default differs per model)", flat + `"duration":5}`, "resolution is required"},
		{"empty resolution", flat + `"duration":5,"resolution":" "}`, "resolution is required"},
		{"unknown resolution", flat + `"duration":5,"resolution":"8k"}`, "resolution must be"},
		{"below 4 s", flat + `"duration":3,"resolution":"720p"}`, "from 4 to 30 seconds"},
		{"above 30 s", flat + `"duration":31,"resolution":"720p"}`, "from 4 to 30 seconds"},
		{"fractional duration", flat + `"duration":5.5,"resolution":"720p"}`, "integer"},
		{"ratio outside the set", flat + `"duration":5,"resolution":"720p","ratio":"5:4"}`, "ratio must be one of"},
		{"21:9 is for the doubao models only", flat + `"duration":5,"resolution":"720p","ratio":"21:9"}`, "ratio must be one of"},
		{"fast line takes 16:9 / 9:16 / 1:1 only", fast + `"duration":5,"resolution":"720p","ratio":"4:3"}`, "ratio must be one of"},
		{"doubao takes 21:9", doubao + `"duration":5,"resolution":"720p","ratio":"5:4"}`, "ratio must be one of"},
		{"ratio aliases disagree", flat + `"duration":5,"resolution":"720p","ratio":"16:9","aspect_ratio":"9:16"}`, "must have the same value"},
		{"ratio that is not a string", flat + `"duration":5,"resolution":"720p","ratio":1}`, "must be a string"},
		{"size is not offered", flat + `"duration":5,"resolution":"720p","size":"1280x720"}`, "does not support size"},
		{"first frame is not offered yet", flat + `"duration":5,"resolution":"720p","first_frame_url":` + ref + `}`, "first or last frames"},
		{"last frame is not offered yet", flat + `"duration":5,"resolution":"720p","last_frame_url":` + ref + `}`, "first or last frames"},
		{"audio switch is not offered yet", flat + `"duration":5,"resolution":"720p","generate_audio":true}`, "does not support generate_audio"},
		{"seed", flat + `"duration":5,"resolution":"720p","seed":1}`, "does not support seed"},
		{"watermark", doubao + `"duration":5,"resolution":"720p","watermark":true}`, "does not support watermark"},
		{"assets on the native endpoint", flat + `"duration":5,"resolution":"720p","assets":[]}`, "assets"},
		{"too many images", flat + `"duration":5,"resolution":"720p","images":[` + repeatedJijiuItems(ref, 31) + `]}`, "at most 30 reference images"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric, []byte(tc.body))
			require.ErrorContains(t, err, tc.want)
		})
	}

	// Only the generic operation exists.
	_, _, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationCancel, []byte(flat+`"duration":5,"resolution":"720p"}`))
	require.Error(t, err)
}

func TestEvenSeedanceTableRowOverridesTheDefaults(t *testing.T) {
	// Not parallel: the test swaps the package-level table.
	saved := evenSeedanceModels
	t.Cleanup(func() { evenSeedanceModels = saved })
	evenSeedanceModels = []jijiuModelSpec{{
		Name: "video-ultra-720p-fast", PublicName: "Seedance2.0-EV-fast-720p", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 0, MaxAudios: 3,
	}}

	// Either name resolves; the public name is shown, the upstream id is sent.
	for _, model := range []string{"video-ultra-720p-fast", "SEEDANCE2.0-EV-FAST-720P"} {
		prepared, public, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
			[]byte(`{"model":"`+model+`","prompt":"x","duration":6}`))
		require.NoError(t, err, model)
		require.Equal(t, "video-ultra-720p-fast", gjson.GetBytes(prepared, "model").String())
		require.Equal(t, "720p", gjson.GetBytes(prepared, "resolution").String(), "a table model may leave the resolution out")
		require.Equal(t, "Seedance2.0-EV-fast-720p", public.Model)
	}
	require.Equal(t, "Seedance2.0-EV-fast-720p", PPVideoPublicModelName(PlatformEvenSeedance, "video-ultra-720p-fast"))
	require.Equal(t, []string{"Seedance2.0-EV-fast-720p", "video-ultra-720p-fast"}, ppVideoEvenModelAliases("video-ultra-720p-fast"))

	// The row's own limits apply.
	for _, tc := range []struct{ body, want string }{
		{`{"model":"video-ultra-720p-fast","prompt":"x","duration":16}`, "from 4 to 15 seconds"},
		{`{"model":"video-ultra-720p-fast","prompt":"x","duration":5,"resolution":"480p"}`, "resolution must be 720p"},
		{`{"model":"video-ultra-720p-fast","prompt":"x","duration":5,"videos":["` + evenTestVideo + `"]}`, "does not support reference videos"},
	} {
		_, _, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric, []byte(tc.body))
		require.ErrorContains(t, err, tc.want)
	}

	// Capabilities exist for a table model only.
	caps := PPVideoCapabilitiesForModel(PlatformEvenSeedance, "video-ultra-720p-fast")
	require.NotNil(t, caps.Duration)
	require.Equal(t, 15, caps.Duration.Max)
	require.Equal(t, []string{"720p"}, caps.Resolutions)
}

func TestUnifiedEvenRequestMatchesNativeRequest(t *testing.T) {
	t.Parallel()

	for _, model := range []string{evenTestFlat, evenTestDoubao, evenTestFast} {
		requireUnifiedMatchesNative(t, PlatformEvenSeedance,
			`{
				"model": "`+model+`",
				"prompt": "x",
				"duration": 8,
				"resolution": "720p",
				"ratio": "16:9",
				"assets": [
					{"type": "image", "url": "`+evenTestMedia+`"},
					{"type": "video", "url": "`+evenTestVideo+`"},
					{"type": "audio", "url": "`+evenTestAudio+`"}
				]
			}`,
			`{"model":"`+model+`","prompt":"x","duration":8,"resolution":"720p","ratio":"16:9",`+
				`"images":["`+evenTestMedia+`"],"videos":["`+evenTestVideo+`"],"audios":["`+evenTestAudio+`"]}`)
	}

	// The native rules apply to v2: the resolution must be sent, frames are not offered.
	translated, err := TranslatePPVideoUnifiedRequest(PlatformEvenSeedance, []byte(`{"model":"`+evenTestFlat+`","prompt":"x","duration":5}`))
	require.NoError(t, err)
	_, _, err = PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric, translated)
	require.ErrorContains(t, err, "resolution is required")
	_, err = TranslatePPVideoUnifiedRequest(PlatformEvenSeedance, []byte(`{"model":"`+evenTestFlat+`","prompt":"x","duration":5,"assets":[{"type":"image","role":"first_frame","url":"`+evenTestMedia+`"}]}`))
	require.Error(t, err)
}

func TestEvenSeedanceTableRowShapeFollowsTheUpstreamId(t *testing.T) {
	// Not parallel: the test swaps the package-level table.
	saved := evenSeedanceModels
	t.Cleanup(func() { evenSeedanceModels = saved })
	evenSeedanceModels = []jijiuModelSpec{{
		Name: evenTestDoubao, PublicName: "Seedance2.0-EV-doubao", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3,
	}}

	// Asked for by its public name, the model is still written in the doubao shape and may use 21:9.
	prepared, public, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
		[]byte(`{"model":"Seedance2.0-EV-doubao","prompt":"x","duration":6,"ratio":"21:9","images":["`+evenTestMedia+`"]}`))
	require.NoError(t, err)
	require.Equal(t, evenTestDoubao, gjson.GetBytes(prepared, "model").String())
	require.Equal(t, "720p", gjson.GetBytes(prepared, "metadata.resolution").String())
	require.Equal(t, "21:9", gjson.GetBytes(prepared, "metadata.ratio").String())
	require.Equal(t, evenTestMedia, gjson.GetBytes(prepared, "metadata.content.0.image_url.url").String())
	require.False(t, gjson.GetBytes(prepared, "images").Exists())
	require.Equal(t, "Seedance2.0-EV-doubao", public.Model)

	// The billing metadata still has a resolution when the client left it out.
	meta := PPVideoBillingMetadataFromRequest(PlatformEvenSeedance, prepared)
	require.Equal(t, "720p", meta.VideoResolution)
}

func TestEvenSeedanceNeverTakesTheRowIdForTheTaskID(t *testing.T) {
	t.Parallel()

	parsed, err := ParsePPVideoResponse(PlatformEvenSeedance, []byte(`{"code":"success","data":{"id":883,"status":"IN_PROGRESS"}}`))
	require.NoError(t, err)
	require.Empty(t, parsed.TaskID)
	require.Equal(t, PPVideoTaskStatusProcessing, parsed.Status)
}

func TestEvenSeedanceAnnouncedModels(t *testing.T) {
	t.Parallel()

	type row struct {
		upstream, public string
		resolutions      []string
	}
	want := []row{
		{"doubao-seedance-2-0-260128", EvenSeedance20PublicModel, []string{"480p", "720p", "1080p"}},
		{"doubao-seedance-2-0-fast-260128", EvenSeedance20FastPublicModel, []string{"480p", "720p"}},
		{"doubao-seedance-2-0-mini-260615", EvenSeedance20MiniPublicModel, []string{"480p", "720p"}},
		{"doubao-seedance-2-5-260628", EvenSeedance25PublicModel, []string{"480p", "720p", "1080p"}},
	}
	require.Len(t, evenSeedanceModels, len(want))
	for _, w := range want {
		spec, ok := evenTableSpecFor(w.upstream)
		require.True(t, ok, w.upstream)
		require.Equal(t, w.upstream, spec.Name)
		require.Equal(t, w.public, spec.publicName())
		require.Equal(t, w.resolutions, spec.Resolutions, w.upstream)
		require.Contains(t, strings.ToLower(w.public), "seedance", "clients pick video models by this word")
		require.NotContains(t, strings.ToLower(w.public), "doubao")
		require.Equal(t, [2]int{4, 30}, [2]int{spec.MinSeconds, spec.MaxSeconds}, w.upstream)
		require.Equal(t, [3]int{30, 10, 10}, [3]int{spec.MaxImages, spec.MaxVideos, spec.MaxAudios}, w.upstream)
		require.Empty(t, spec.DefaultResolution, "the resolution must be named (three price tiers)")
		require.Equal(t, evenShapeDoubao, evenShapeFor(w.upstream))

		// Either name is found, the public one is shown, the upstream id is the only one sent.
		require.Equal(t, w.public, PPVideoPublicModelName(PlatformEvenSeedance, w.upstream))
		require.Equal(t, []string{w.public, w.upstream}, ppVideoEvenModelAliases(w.upstream))
		for _, resolution := range w.resolutions {
			prepared, public, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
				[]byte(`{"model":"`+w.public+`","prompt":"x","duration":30,"resolution":"`+resolution+`","ratio":"21:9"}`))
			require.NoError(t, err, w.upstream+" "+resolution)
			require.Equal(t, w.upstream, gjson.GetBytes(prepared, "model").String())
			require.Equal(t, resolution, gjson.GetBytes(prepared, "metadata.resolution").String())
			require.Equal(t, "30", gjson.GetBytes(prepared, "seconds").String())
			require.Equal(t, w.public, public.Model)
			meta := PPVideoBillingMetadataFromRequest(PlatformEvenSeedance, prepared)
			require.Equal(t, resolution, meta.VideoResolution)
			require.Equal(t, 30, meta.RequestedDurationSeconds)
		}

		// The resolution is required, and one the model does not sell is refused.
		_, _, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
			[]byte(`{"model":"`+w.upstream+`","prompt":"x","duration":5}`))
		require.ErrorContains(t, err, "resolution is required")
		_, _, err = PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
			[]byte(`{"model":"`+w.upstream+`","prompt":"x","duration":5,"resolution":"4k"}`))
		require.ErrorContains(t, err, "resolution must be")

		caps := PPVideoCapabilitiesForModel(PlatformEvenSeedance, w.public)
		require.NotNil(t, caps.Duration)
		require.Equal(t, 30, caps.Duration.Max)
		require.Equal(t, w.resolutions, caps.Resolutions)
		require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}, caps.Ratios)
	}

	// fast and mini are not opened at 1080p (no price was given).
	_, _, err := PreparePPVideoRequestBody(PlatformEvenSeedance, PPVideoOperationGeneric,
		[]byte(`{"model":"`+EvenSeedance20MiniPublicModel+`","prompt":"x","duration":5,"resolution":"1080p"}`))
	require.ErrorContains(t, err, "resolution must be 480p, 720p")

	// The hub lines of the platform point at these models.
	for _, line := range SeedanceHubLines() {
		if line.Platform != PlatformEvenSeedance {
			continue
		}
		require.False(t, line.Hidden, line.Name)
		require.Equal(t, BillingModeVideo, line.Billing, line.Name)
		spec, ok := evenTableSpecFor(line.Model)
		require.True(t, ok, line.Name)
		_, body, err := ResolveSeedanceHubRequest([]byte(`{"model":"` + spec.Name + `","prompt":"p"}`))
		require.NoError(t, err, line.Name)
		require.Equal(t, spec.publicName(), gjson.GetBytes(body, "model").String())
	}
}
