package service

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// even-seedance is the video line of a supplier built on a new-api site, https://newapi.nskeven.uk
// (the operator's integration document "视频 API 对接文档", 2026-11-26). Its models are named like
// even-sd2.5-A, doubao-seedance-2-0-fast-260128, video-ultra-720p, sd-2-E6 or even--seedance-2.0-720p.
//
// Protocol (every call carries the upstream key as a Bearer credential):
//
//	POST {base}/v1/video/generations      answers {"id": "task_385412", "task_id": "task_385412", "status": "queued", ...}
//	GET  {base}/v1/video/generations/{id} answers {"code": "success", "data": {"task_id", "status", "fail_reason", "result_url", ...}}
//	GET  {base}/v1/videos/{id}/content    streams the file (result_url is the same address and needs the key too)
//
// The status vocabulary is data.status = NOT_START / SUBMITTED / QUEUED / IN_PROGRESS / SUCCESS /
// FAILURE / UNKNOWN, and ONLY data.status decides the outcome (never progress, fail_reason or the inner
// data.data). The document offers a second pair of paths (/v1/videos, /v1/videos/{id}) whose answer
// changes shape per model; this platform uses the unified generations pair only. A failed task is
// reported with HTTP 200 and status FAILURE; its reason (Chinese or English, free text) is
// data.fail_reason. Failed tasks are not charged upstream.
//
// The request body has three shapes, chosen by the upstream model name (the document, section 4):
//
//   - doubao-seedance-*: resolution, ratio and every reference go inside metadata
//     (metadata.resolution, metadata.ratio, metadata.content[] with type image_url / video_url /
//     audio_url and role reference_image / reference_video / reference_audio); the top level keeps
//     model, prompt and seconds only;
//   - the "fast line" sd-2-* / sd-2.5-* / wan-3.0-* / even-sd-2.5-*: images, resolution and
//     aspect_ratio at the top level, reference videos and audios in metadata.videos / metadata.audios;
//   - every other model (even-sd2.5-A, video-ultra-*, even--seedance-*): the flat shape, all fields at
//     the top level (images / videos / audios / resolution / aspect_ratio).
//
// `seconds` must be a STRING ("8"); a bare number is refused upstream with 400, so it is always
// written as a string here.
//
// NO CLOSED MODEL TABLE (the operator's decision, 2026-11-26): the model ids were not known when the
// platform was built and are synced from the upstream's model list. Four of them have a row in
// evenSeedanceModels (limits and public names, added the same day); any
// non-empty model name is passed through (the account's model whitelist and the channel price decide
// what can actually be called), validated with permissive limits: a whole number of seconds from 4 to
// 30, a resolution that MUST be sent (480p / 720p / 1080p / 4k: the supplier's default differs per
// model, e.g. 480p for the A series, and billing needs the real tier), at most 30 images / 10 videos /
// 10 audios, and a ratio from the document's list (21:9 only for the doubao shape, the fast line takes
// 16:9 / 9:16 / 1:1). A row in the table replaces these defaults for that model and can give it a
// public name. The upstream enforces its own per-model limits; a request it refuses fails there and
// the hold is released.
//
// Not offered in the first version (accepting more later is compatible, tightening is not): first /
// last frames, generate_audio, seed, watermark, callbacks, `size` and the platform asset library
// (asset://). They are refused with a message instead of being dropped. The `@图1` style references
// the A series needs in the prompt are the client's prompt text and are passed through unchanged.
//
// A submission whose answer is lost must be reconciled, never re-sent, so no Idempotency-Key is sent.

// EvenSeedanceDefaultBaseURL is the default upstream address (with or without /v1 the gateway
// normalizes it). An account's own base_url takes precedence.
const EvenSeedanceDefaultBaseURL = "https://newapi.nskeven.uk"

// evenVideoGenerationsPath is the submit path; a task is read from the same path plus /{id}.
const evenVideoGenerationsPath = "/v1/video/generations"

const (
	evenShapeFlat     = "flat"
	evenShapeDoubao   = "doubao"
	evenShapeFastLine = "fastline"
)

const (
	evenGenericMinSeconds = 4
	evenGenericMaxSeconds = 30
	evenGenericMaxImages  = 30
	evenGenericMaxVideos  = 10
	evenGenericMaxAudios  = 10
)

// evenGenericResolutions are the tiers the document lists for the whole site.
var evenGenericResolutions = []string{"480p", "720p", "1080p", "4k"}

// evenSeedanceRatios lists the ratios of the document (16:9 when omitted). 21:9 is documented for the
// doubao models only; the fast line documents 16:9 / 9:16 / 1:1.
var evenSeedanceRatios = []string{"16:9", "9:16", "1:1", "4:3", "3:4"}

const evenDoubaoExtraRatio = "21:9"

var evenFastLineRatios = []string{"16:9", "9:16", "1:1"}

// The four models the operator announced on 2026-11-26 (after the first sync of the upstream's model
// list). All are the "doubao" shape (resolution, ratio and references inside metadata), billed PER
// SECOND (the prices live in the channel, one tier per resolution; see the table below). Name is the
// upstream id and the only name sent upstream; the public name is what clients, the model list, the
// task record and the channel price lookup show (the upstream id is still accepted and found as an
// alias, so a price saved under it keeps working).
const (
	evenSeedance20Upstream     = "doubao-seedance-2-0-260128"
	evenSeedance20FastUpstream = "doubao-seedance-2-0-fast-260128"
	evenSeedance20MiniUpstream = "doubao-seedance-2-0-mini-260615"
	evenSeedance25Upstream     = "doubao-seedance-2-5-260628"

	EvenSeedance20PublicModel     = "Seedance2.0-EV"
	EvenSeedance20FastPublicModel = "Seedance2.0-EV-fast"
	EvenSeedance20MiniPublicModel = "Seedance2.0-EV-mini"
	EvenSeedance25PublicModel     = "Seedance2.5-EV"
)

// evenSeedanceModels lists the models that need their own limits or a public name (see the header:
// any other name is still passed through with the permissive defaults). A row with an empty
// DefaultResolution makes the resolution a required field, like a model without a row.
//
// The operator's figures (2026-11-26): all four take 4-30 s, 30 images / 10 videos / 10 audios and the
// ratios 16:9 / 9:16 / 1:1 / 4:3 / 3:4 / 21:9. Resolutions and per-second prices (credits):
//
//   - 2.0:       480p 0.7 / 720p 1.5 / 1080p 3.6
//   - 2.0 fast:  480p 0.6 / 720p 1.2   (the operator also listed 1080p but gave no price, and the
//     supplier's document sells fast and mini at 480p / 720p only, so 1080p is NOT opened)
//   - 2.0 mini:  480p 0.4 / 720p 0.8   (same remark)
//   - 2.5:       480p 1 / 720p 2.2 / 1080p 5.5
//
// The supplier's document says the 2.0 models take 4-15 s; the operator's 4-30 is used (a request the
// upstream refuses fails there and the hold is released).
var evenSeedanceModels = []jijiuModelSpec{
	{
		Name: evenSeedance20Upstream, PublicName: EvenSeedance20PublicModel, MinSeconds: 4, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p", "1080p"}, ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
	{
		Name: evenSeedance20FastUpstream, PublicName: EvenSeedance20FastPublicModel, MinSeconds: 4, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
	{
		Name: evenSeedance20MiniUpstream, PublicName: EvenSeedance20MiniPublicModel, MinSeconds: 4, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
	{
		Name: evenSeedance25Upstream, PublicName: EvenSeedance25PublicModel, MinSeconds: 4, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p", "1080p"}, ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
}

// evenTableSpecFor finds a model of the table by either name, ignoring case.
func evenTableSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	for _, spec := range evenSeedanceModels {
		if strings.EqualFold(spec.Name, model) || strings.EqualFold(spec.publicName(), model) {
			return spec, true
		}
	}
	return jijiuModelSpec{}, false
}

// evenModelSpecFor returns the table row of a model, or the permissive default for any other
// non-empty name (named exactly as the caller wrote it: model ids are case-sensitive upstream).
func evenModelSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	if spec, ok := evenTableSpecFor(model); ok {
		return spec, true
	}
	return jijiuModelSpec{
		Name:              model,
		MinSeconds:        evenGenericMinSeconds,
		MaxSeconds:        evenGenericMaxSeconds,
		Resolutions:       append([]string(nil), evenGenericResolutions...),
		ForwardResolution: true,
		MaxImages:         evenGenericMaxImages,
		MaxVideos:         evenGenericMaxVideos,
		MaxAudios:         evenGenericMaxAudios,
	}, true
}

// ppVideoIsEvenSeedanceModel: every non-empty name belongs to this platform (the upstream decides).
func ppVideoIsEvenSeedanceModel(model string) bool {
	return strings.TrimSpace(model) != ""
}

// ppVideoEvenPublicModel resolves a model name to the name clients see: the table's public name, or
// the name itself.
func ppVideoEvenPublicModel(model string) (string, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", false
	}
	if spec, ok := evenTableSpecFor(model); ok {
		return spec.publicName(), true
	}
	return model, true
}

// ppVideoEvenPublicModels maps a list of model names to the names clients see, without duplicates
// and without empty entries. Every other name is kept (open model discovery).
func ppVideoEvenPublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoEvenPublicModel(model)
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

// ppVideoEvenModelAliases lists every name a table model answers to, public name first. A model
// that is not in the table has one name only and no alias.
func ppVideoEvenModelAliases(model string) []string {
	spec, ok := evenTableSpecFor(model)
	if !ok {
		return nil
	}
	if spec.publicName() == spec.Name {
		return []string{spec.Name}
	}
	return []string{spec.publicName(), spec.Name}
}

// evenShapeFor picks the request shape from the upstream model name (document section 4).
func evenShapeFor(upstreamModel string) string {
	name := strings.ToLower(strings.TrimSpace(upstreamModel))
	switch {
	case strings.HasPrefix(name, "doubao-seedance-"):
		return evenShapeDoubao
	case strings.HasPrefix(name, "sd-2-"), strings.HasPrefix(name, "sd-2.5-"),
		strings.HasPrefix(name, "wan-3.0-"), strings.HasPrefix(name, "even-sd-2.5-"):
		return evenShapeFastLine
	default:
		return evenShapeFlat
	}
}

func evenRatiosForShape(shape string) []string {
	switch shape {
	case evenShapeDoubao:
		return append(append([]string(nil), evenSeedanceRatios...), evenDoubaoExtraRatio)
	case evenShapeFastLine:
		return evenFastLineRatios
	default:
		return evenSeedanceRatios
	}
}

func evenRatioAllowed(shape, ratio string) bool {
	for _, candidate := range evenRatiosForShape(shape) {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// normalizeEvenSeedancePayload validates a native (v1) request and returns the upstream body.
//
// The shared normalizer enforces the model's length, resolution and reference limits and the prompt,
// and refuses frames, seed, watermark, callbacks, generate_audio and assets. On top of it this
// function requires the resolution for a model without a table row, checks the ratio against the
// model's shape (ratio and aspect_ratio must agree), refuses `size` / `omni_reference_task_type`,
// and then writes the shared normalizer's flat result in the shape the upstream expects.
func normalizeEvenSeedancePayload(body []byte, public *PPVideoPublicRequest) (map[string]any, error) {
	if public == nil {
		return nil, fmt.Errorf("Seedance request body is required")
	}
	for _, path := range []string{"size", "omni_reference_task_type"} {
		if value := gjson.GetBytes(body, path); value.Exists() && value.Type != gjson.Null {
			return nil, fmt.Errorf("Seedance does not support %s; use ratio and resolution", path)
		}
	}

	upstreamModel := strings.TrimSpace(public.UpstreamModel)
	if upstreamModel == "" {
		upstreamModel = strings.TrimSpace(public.Model)
	}
	if upstreamModel == "" {
		return nil, fmt.Errorf("Seedance model is required")
	}
	// The shape and the ratio set follow the upstream id: a table row may be asked for by its public
	// name, which says nothing about the request shape.
	tableSpec, inTable := evenTableSpecFor(upstreamModel)
	if inTable {
		upstreamModel = tableSpec.Name
	}
	shape := evenShapeFor(upstreamModel)

	if !inTable || tableSpec.DefaultResolution == "" {
		// The upstream's default resolution differs per model, and billing reads the tier from the
		// request, so a model without a table row (or a row without a default) must say which one it wants.
		value := gjson.GetBytes(body, "resolution")
		if !value.Exists() || value.Type == gjson.Null || (value.Type == gjson.String && strings.TrimSpace(value.String()) == "") {
			return nil, fmt.Errorf("Seedance resolution is required (one of %s)", strings.Join(evenGenericResolutions, ", "))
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
	if ratio != "" && !evenRatioAllowed(shape, ratio) {
		return nil, fmt.Errorf("Seedance ratio must be one of %s", strings.Join(evenRatiosForShape(shape), ", "))
	}

	flat, err := normalizeSeedanceSpecPayload(body, public, evenModelSpecFor, xsnReferencesFromRequest)
	if err != nil {
		return nil, err
	}
	return evenShapePayload(shape, flat, ratio), nil
}

// evenShapePayload writes the flat body of the shared normalizer (model, prompt, seconds,
// resolution, aspect_ratio, images, videos, audios) in the shape the upstream expects for the model.
// `seconds` always becomes a string.
func evenShapePayload(shape string, flat map[string]any, ratio string) map[string]any {
	seconds := ""
	switch value := flat["seconds"].(type) {
	case int:
		seconds = strconv.Itoa(value)
	case int64:
		seconds = strconv.FormatInt(value, 10)
	case string:
		seconds = value
	default:
		seconds = fmt.Sprint(value)
	}

	result := map[string]any{
		"model":   flat["model"],
		"prompt":  flat["prompt"],
		"seconds": seconds,
	}
	images, _ := flat["images"].([]any)
	videos, _ := flat["videos"].([]any)
	audios, _ := flat["audios"].([]any)

	switch shape {
	case evenShapeDoubao:
		metadata := map[string]any{}
		if resolution, ok := flat["resolution"]; ok {
			metadata["resolution"] = resolution
		}
		if ratio != "" {
			metadata["ratio"] = ratio
		}
		content := make([]any, 0, len(images)+len(videos)+len(audios))
		for _, item := range images {
			content = append(content, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": item},
				"role":      "reference_image",
			})
		}
		for _, item := range videos {
			content = append(content, map[string]any{
				"type":      "video_url",
				"video_url": map[string]any{"url": item},
				"role":      "reference_video",
			})
		}
		for _, item := range audios {
			content = append(content, map[string]any{
				"type":      "audio_url",
				"audio_url": map[string]any{"url": item},
				"role":      "reference_audio",
			})
		}
		if len(content) > 0 {
			metadata["content"] = content
		}
		result["metadata"] = metadata
	case evenShapeFastLine:
		if resolution, ok := flat["resolution"]; ok {
			result["resolution"] = resolution
		}
		if ratio != "" {
			result["aspect_ratio"] = ratio
		}
		if len(images) > 0 {
			result["images"] = images
		}
		metadata := map[string]any{}
		if len(videos) > 0 {
			metadata["videos"] = videos
		}
		if len(audios) > 0 {
			metadata["audios"] = audios
		}
		if len(metadata) > 0 {
			result["metadata"] = metadata
		}
	default:
		if resolution, ok := flat["resolution"]; ok {
			result["resolution"] = resolution
		}
		if ratio != "" {
			result["aspect_ratio"] = ratio
		}
		if len(images) > 0 {
			result["images"] = images
		}
		if len(videos) > 0 {
			result["videos"] = videos
		}
		if len(audios) > 0 {
			result["audios"] = audios
		}
	}
	return result
}

// finalizeEvenSeedanceResponse reads the task the same way as the jijiu family (status from the
// explicit status field only; NOT_START / SUBMITTED / QUEUED / UNKNOWN count as still running; the
// reason of a failed task is data.fail_reason; billing uses the requested seconds) and fixes the task
// id: the status answer carries a numeric row id in data.id and the real task id in data.task_id.
func finalizeEvenSeedanceResponse(result PPVideoResponse, body []byte) PPVideoResponse {
	result = finalizeXSNSeedanceResponse(result, body)
	if taskID := gjson.GetBytes(body, "data.task_id"); taskID.Type == gjson.String && strings.TrimSpace(taskID.String()) != "" {
		result.TaskID = strings.TrimSpace(taskID.String())
	} else if rowID := gjson.GetBytes(body, "data.id"); rowID.Type == gjson.Number && !gjson.GetBytes(body, "id").Exists() && !gjson.GetBytes(body, "task_id").Exists() {
		// A status answer without data.task_id: the generic parser took the numeric row id for the
		// task id, which must never replace the real one.
		result.TaskID = ""
	}
	return result
}

// ppVideoEvenRemoveUpstreamFields drops what the upstream's task object says about its own
// accounting and internals: usage / cost figures, the numeric row id and the raw receipt data.data
// (the document calls it troubleshooting only; it may carry proxy addresses).
func ppVideoEvenRemoveUpstreamFields(payload map[string]any) {
	ppVideoXMRemoveUpstreamFields(payload)
	if data, ok := payload["data"].(map[string]any); ok {
		delete(data, "data")
		delete(data, "id")
		ppVideoXMRemoveUpstreamFields(data)
	}
}

// fillPPVideoEvenCapabilities reports the limits of a table model, read from the table the
// normalizer enforces, with the ratios of the model's shape.
func fillPPVideoEvenCapabilities(capabilities *PPVideoModelCapabilities, spec jijiuModelSpec) {
	fillPPVideoJijiuCapabilities(capabilities, spec)
	capabilities.Ratios = append([]string(nil), evenRatiosForShape(evenShapeFor(spec.Name))...)
}
