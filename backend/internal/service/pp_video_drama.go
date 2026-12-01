package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// drama-seedance is the "A series" Seedance line of a supplier built on a new-api site, Drama
// (https://drama.dafeiyangapi.top, the operator's integration document "统一视频 API 接入指南", saved
// 2026-11-27, section 3 "A 系列模型" and the shared section 8). The same document also describes other
// series of the site (E, P, L, Doubao, Wan, ...); only the A series is wired here.
//
// Protocol (every call carries the upstream key as a Bearer credential, the request is always JSON):
//
//	POST {base}/v1/videos                  answers {"id": "task_...", "task_id": "task_...", "object": "video", "status": "queued", ...}
//	GET  {base}/v1/videos/{id}             reports queued / in_progress / completed / failed (a failed task carries error.code / error.message)
//	GET  {base}/v1/videos/{id}/content     streams the file (HEAD works too); the key is needed here as well
//
// The document also lists GET /v1/videos/{id}/url, which answers a download address; it is not used
// (the gateway serves the file through /content like every other platform of this family).
//
// Request fields (3.4): model, prompt, seconds (an integer; `duration` is the same field), resolution
// (480p / 720p / 1080p / 4K, default 480p), aspect_ratio (`ratio` is the same field, default 16:9) and
// references: ONE array for all media, [{"type": "image" | "video" | "audio", "role": "reference",
// "source": "https://..."}]. The document's compatibility spellings (referenceImages, first_image, ...)
// are not used. The document offers more than this platform opens: first / last frames
// (role first_frame / last_frame, 2.0-A only, Auto ratio only), the ratios 21:9 and Auto, and the
// task_mode extend / edit of section 4 (a 2.5 feature). None of them is sent; a request that names a
// frame, seed, watermark, callback, audio switch or asset is refused with a message by the shared
// normalizer instead of being dropped.
//
// PROMPT PLACEHOLDERS (3.6), different from the other Seedance platforms of this gateway: every
// reference MUST be mentioned in the prompt as @图N (or @图片N) for images, @视频N for videos and @音频N
// for audios, numbered from 1 in the order of that kind; a number beyond the array or with a leading zero
// is refused with 422, and so is a reference nobody mentions. The gateway checks this before the
// request is sent (dramaCheckPromptReferences), so the client gets a clear message instead of an
// upstream 422, and a hub line of this platform does not silently fail where the other lines accept the
// same request.
//
// Three models are offered (the operator's decision, 2026-11-27), described with the same table type as
// the jijiu platform (jijiuModelSpec) and run through the same normalizer (normalizeSeedanceSpecPayload)
// for the prompt, the length, the resolution and the reference limits. All three are billed PER SECOND
// (the prices live in the channel, one tier per resolution; credits per second):
//
//   - seedance2.0-fast-A: 480p 0.4 / 720p 0.5
//   - seedance2.0-Mini-A: 480p 0.3 / 720p 0.4
//   - seedance2.0-A:      480p 0.4 / 720p 0.7 / 1080p 1.8 / 4K 4
//
// All take 5-15 s (the operator's figure; the document says 4-15 s for 2.0-A and leaves fast / Mini to
// "the console's capability configuration"), at most 9 reference images, 3 videos and 3 audios, and the
// ratios 16:9 / 4:3 / 1:1 / 3:4 / 9:16. The document's total of 12 references is documented for
// seedance2.0-A only and applied to that model only. The upstream's default resolution is 480p, which is
// also the default here, and the resolution is always sent explicitly so billing and the upstream agree.
//
// SPELLING OF THE MINI ID: the operator wrote seedance2.0-mini-A, the document writes
// seedance2.0-Mini-A (twice: the intro of section 3 and the model table). Model ids are case-sensitive
// upstream, so the upstream name below follows the DOCUMENT (the supplier's own text) and the
// operator's spelling is the public name; requests may use either, ignoring case. If the supplier's
// console turns out to use the lower-case spelling, change dramaSeedance20MiniUpstream only.
//
// ASSUMED, not verified against the supplier: that the upstream ids are as above, that fast and Mini
// take the same references / ratios as seedance2.0-A (the document does not say), and that `seconds` may
// be sent as a JSON number (the document's own example does).
//
// A submission whose answer is lost must be reconciled, never re-sent, so no Idempotency-Key is sent.

// DramaSeedanceDefaultBaseURL is the default upstream address (with or without /v1 the gateway
// normalizes it). An account's own base_url takes precedence.
const DramaSeedanceDefaultBaseURL = "https://drama.dafeiyangapi.top"

const (
	dramaSeedance20FastUpstream = "seedance2.0-fast-A"
	dramaSeedance20MiniUpstream = "seedance2.0-Mini-A"
	dramaSeedance20Upstream     = "seedance2.0-A"

	DramaSeedance20FastPublicModel = "seedance2.0-fast-A"
	DramaSeedance20MiniPublicModel = "seedance2.0-mini-A"
	DramaSeedance20PublicModel     = "seedance2.0-A"
)

// dramaSeedanceRatios are the ratios the operator opened (16:9 when omitted). The document also
// lists 21:9 and Auto for seedance2.0-A; they are not offered.
var dramaSeedanceRatios = []string{"16:9", "4:3", "1:1", "3:4", "9:16"}

// dramaSeedanceMaxReferencesFull is the document's combined limit of seedance2.0-A (3.1, 3.2).
const dramaSeedanceMaxReferencesFull = 12

// dramaSeedanceModels lists the models the gateway offers. Add a row, and a channel price, to make
// another upstream model callable.
var dramaSeedanceModels = []jijiuModelSpec{
	{
		Name: dramaSeedance20FastUpstream, PublicName: DramaSeedance20FastPublicModel, MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "480p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3,
	},
	{
		Name: dramaSeedance20MiniUpstream, PublicName: DramaSeedance20MiniPublicModel, MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "480p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3,
	},
	{
		Name: dramaSeedance20Upstream, PublicName: DramaSeedance20PublicModel, MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p", "1080p", "4k"}, DefaultResolution: "480p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, MaxReferenceTotal: dramaSeedanceMaxReferencesFull,
	},
}

// dramaModelNames lists the public names of every model in the table, in table order. Account model
// sync uses it, so the whitelist an administrator saves holds the names clients see.
func dramaModelNames() []string {
	names := make([]string, 0, len(dramaSeedanceModels))
	for _, spec := range dramaSeedanceModels {
		names = append(names, spec.publicName())
	}
	return names
}

// dramaModelSpecFor finds a model by either its upstream name or its public name, ignoring case
// (the upstream name sent is always the table's exact spelling).
func dramaModelSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	for _, spec := range dramaSeedanceModels {
		if strings.EqualFold(spec.Name, model) || strings.EqualFold(spec.publicName(), model) {
			return spec, true
		}
	}
	return jijiuModelSpec{}, false
}

func ppVideoIsDramaSeedanceModel(model string) bool {
	_, ok := dramaModelSpecFor(model)
	return ok
}

// ppVideoDramaPublicModel resolves either accepted name of a model to its public name.
func ppVideoDramaPublicModel(model string) (string, bool) {
	spec, ok := dramaModelSpecFor(model)
	if !ok {
		return "", false
	}
	return spec.publicName(), true
}

// ppVideoDramaPublicModels maps a list of model names to the public names of the models that belong
// to this platform, without duplicates, so a whitelist saved under the upstream name is listed under
// the public one. Names that are not a model of this platform are dropped.
func ppVideoDramaPublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoDramaPublicModel(model)
		if !ok {
			continue
		}
		if _, exists := seen[publicModel]; exists {
			continue
		}
		seen[publicModel] = struct{}{}
		filtered = append(filtered, publicModel)
	}
	return filtered
}

// ppVideoDramaModelAliases lists every name a model answers to, public name first.
func ppVideoDramaModelAliases(model string) []string {
	spec, ok := dramaModelSpecFor(model)
	if !ok {
		return nil
	}
	if spec.publicName() == spec.Name {
		return []string{spec.Name}
	}
	return []string{spec.publicName(), spec.Name}
}

func dramaRatioAllowed(ratio string) bool {
	for _, candidate := range dramaSeedanceRatios {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// The placeholders of the document (3.6): @图N and @图片N are the same, @视频N, @音频N.
var (
	dramaImageRefPattern = regexp.MustCompile(`@图(?:片)?(\d+)`)
	dramaVideoRefPattern = regexp.MustCompile(`@视频(\d+)`)
	dramaAudioRefPattern = regexp.MustCompile(`@音频(\d+)`)
)

// dramaCheckPromptReferences enforces the upstream's rule on the prompt: every reference of a kind is
// mentioned, and every mention points at an existing reference (a positive number without a leading
// zero, not beyond the number of references of that kind).
func dramaCheckPromptReferences(prompt string, images, videos, audios int) error {
	kinds := []struct {
		pattern *regexp.Regexp
		count   int
		noun    string
		mark    string
	}{
		{dramaImageRefPattern, images, "image", "@图"},
		{dramaVideoRefPattern, videos, "video", "@视频"},
		{dramaAudioRefPattern, audios, "audio", "@音频"},
	}
	for _, kind := range kinds {
		used := make(map[int]bool, kind.count)
		for _, match := range kind.pattern.FindAllStringSubmatch(prompt, -1) {
			digits := match[1]
			number, err := strconv.Atoi(digits)
			if err != nil || number < 1 || strings.HasPrefix(digits, "0") || number > kind.count {
				return fmt.Errorf("Seedance prompt refers to %s%s, but the request has %d reference %s(s); number them from 1 without leading zeros", kind.mark, digits, kind.count, kind.noun)
			}
			used[number] = true
		}
		for number := 1; number <= kind.count; number++ {
			if !used[number] {
				return fmt.Errorf("Seedance requires every reference to be mentioned in the prompt: write %s%d for reference %s %d", kind.mark, number, kind.noun, number)
			}
		}
	}
	return nil
}

// normalizeDramaSeedancePayload validates a native (v1) request and returns the upstream body.
//
// The shared normalizer enforces the model's length, resolution and reference limits and the prompt,
// and refuses frames, seed, watermark, callbacks, generate_audio and assets. On top of it this
// function refuses what this upstream does not offer (`size`, `task_mode`,
// `omni_reference_task_type`), checks the ratio against the opened set (ratio and aspect_ratio must
// agree), checks the prompt placeholders, and writes the flat result in the upstream's shape:
// seconds as a number, resolution (4K with a capital K), aspect_ratio and ONE references array.
func normalizeDramaSeedancePayload(body []byte, public *PPVideoPublicRequest) (map[string]any, error) {
	if public == nil {
		return nil, fmt.Errorf("Seedance request body is required")
	}
	for _, path := range []string{"size", "task_mode", "mode", "omni_reference_task_type"} {
		if value := gjson.GetBytes(body, path); value.Exists() && value.Type != gjson.Null {
			return nil, fmt.Errorf("Seedance does not support %s; use ratio and resolution", path)
		}
	}

	ratio := ""
	for _, path := range []string{"ratio", "aspect_ratio"} {
		value := gjson.GetBytes(body, path)
		if !value.Exists() || value.Type == gjson.Null {
			continue
		}
		if value.Type != gjson.String {
			return nil, fmt.Errorf("Seedance %s must be a string", path)
		}
		current := strings.TrimSpace(value.String())
		if current == "" {
			continue
		}
		if ratio != "" && current != ratio {
			return nil, fmt.Errorf("Seedance ratio and aspect_ratio must have the same value when both are given")
		}
		ratio = current
	}
	if ratio != "" && !dramaRatioAllowed(ratio) {
		return nil, fmt.Errorf("Seedance ratio must be one of %s", strings.Join(dramaSeedanceRatios, ", "))
	}

	flat, err := normalizeSeedanceSpecPayload(body, public, dramaModelSpecFor, xsnReferencesFromRequest)
	if err != nil {
		return nil, err
	}
	return dramaShapePayload(flat)
}

// dramaShapePayload turns the flat body of the shared normalizer (model, prompt, seconds,
// resolution, aspect_ratio, images, videos, audios) into the upstream's body.
func dramaShapePayload(flat map[string]any) (map[string]any, error) {
	images, _ := flat["images"].([]any)
	videos, _ := flat["videos"].([]any)
	audios, _ := flat["audios"].([]any)

	prompt, _ := flat["prompt"].(string)
	if err := dramaCheckPromptReferences(prompt, len(images), len(videos), len(audios)); err != nil {
		return nil, err
	}

	result := map[string]any{
		"model":   flat["model"],
		"prompt":  flat["prompt"],
		"seconds": flat["seconds"],
	}
	if resolution, ok := flat["resolution"].(string); ok && resolution != "" {
		// The document spells the top tier 4K; the other tiers are lower case.
		if resolution == "4k" {
			resolution = "4K"
		}
		result["resolution"] = resolution
	}
	if ratio, ok := flat["aspect_ratio"]; ok {
		result["aspect_ratio"] = ratio
	}

	references := make([]any, 0, len(images)+len(videos)+len(audios))
	for _, item := range images {
		references = append(references, map[string]any{"type": "image", "role": "reference", "source": item})
	}
	for _, item := range videos {
		references = append(references, map[string]any{"type": "video", "role": "reference", "source": item})
	}
	for _, item := range audios {
		references = append(references, map[string]any{"type": "audio", "role": "reference", "source": item})
	}
	if len(references) > 0 {
		result["references"] = references
	}
	return result, nil
}

// finalizeDramaSeedanceResponse reads the task the same way as the xsn, xm, naiwa, v6k and fox
// platforms: the status comes from the explicit status field only (queued / in_progress / completed /
// failed; any other value counts as still processing), a failed task carries its reason in `error`,
// and billing uses the requested seconds.
func finalizeDramaSeedanceResponse(result PPVideoResponse, body []byte) PPVideoResponse {
	return finalizeXSNSeedanceResponse(result, body)
}

// ppVideoDramaRemoveUpstreamFields drops what the upstream's task object says about its own
// accounting: the usage, cost and price figures are the supplier's, not ours.
func ppVideoDramaRemoveUpstreamFields(payload map[string]any) {
	ppVideoXMRemoveUpstreamFields(payload)
}

// fillPPVideoDramaCapabilities reports the limits of one model, read from the table the normalizer
// enforces, with the opened ratios.
func fillPPVideoDramaCapabilities(capabilities *PPVideoModelCapabilities, spec jijiuModelSpec) {
	fillPPVideoJijiuCapabilities(capabilities, spec)
	capabilities.Ratios = append([]string(nil), dramaSeedanceRatios...)
}
