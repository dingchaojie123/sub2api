package service

import (
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
)

// shuikule-seedance is the Seedance line of the supplier whose site is https://shuikule.top (the
// operator's integration document "视频生成 API 对接文档 · shuikule.top", saved 2026-11-24, an
// "OpenAI-compatible Video API"). POST /v1/videos answers a task object with `id` / `task_id`,
// GET /v1/videos/{id} reports queued|pending / processing|in_progress / completed / failed (a failed
// task carries error.message or fail_reason), and GET /v1/videos/{id}/content delivers the file
// (HEAD and Range are supported; the document tells clients to handle 200, 206 and redirects, and
// to treat a JSON / HTML answer as a failure). Every call carries the upstream key as a Bearer
// credential.
//
// What is unusual about this upstream is the request body. The gateway behind it lets only the basic
// fields through at the top level (model, prompt, seconds, size, images / image); the document warns
// that aspect_ratio, ratio, resolution, videos and audios placed at the top level "may be dropped".
// The ratio and the resolution go into metadata.__workbench_passthrough, the reference media into
// metadata.__workbench_refs:
//
//	{"model": "...", "prompt": "...", "seconds": 10,
//	 "metadata": {
//	   "__workbench_passthrough": {"aspect_ratio": "9:16", "resolution": "720p"},
//	   "__workbench_refs": {"reference_image_urls": [...], "reference_video_urls": [...], "reference_audio_urls": [...]}}}
//
// The normalizer below validates the client's request with the shared table-driven code
// (normalizeSeedanceSpecPayload, which writes a flat body) and then moves the fields into that
// nesting, so nothing the upstream would drop is ever sent at the top level. The `size` field of the
// document is not offered (the ratio and the resolution are the controls).
//
// Two models are offered (the operator's decision, 2026-11-24), both sold at 720p only with 5-30 s,
// 30 images / 10 videos / 10 audios:
//
//   - "BD Seedance2.5" (upstream catalog name "BD -Seedance2.5-720", group MILI): billed per request
//     (channel: 19 credits). The upstream's own length range is 4-30 s (the operator's 5 s minimum is
//     used) and its ratios are auto / 21:9 / 16:9 / 4:3 / 1:1 / 3:4 / 9:16;
//   - "SK-sd2.5-u" (upstream catalog name "M-Seedance2.5", group UU): billed per second (channel price
//     per second, not given yet). The upstream sells 480p / 720p / 1080p at different per-second
//     prices; only 720p is opened here. Its ratios are 16:9 / 9:16 only and its length range is 5-30 s.
//
// The upstream's per-request price of BD ($7.2) and per-second price of SK (720p $0.3) are its cost;
// the operator's prices live in the channel, not in code.
//
// Names: the BD id contains a space and both ids differ from the "Seedance" naming that clients which
// pick video models by name look for. Clients see Seedance2.5-SKL-BD / Seedance2.5-SKL-SK. The upstream
// id is the only one ever sent upstream; requests may use either name, and the model list, the task
// record and the response show the public one. Channel prices are read under the public name first,
// then the upstream id.
//
// ASSUMED, not verified against the supplier: that the upstream ids are exactly the names the
// operator wrote (the document's catalog table prints the id glued to the display name; the ids were
// read off the end of each row), that the "auto" ratio is accepted by BD, that reference media in
// __workbench_refs are accepted by both models, and that the operator's key is in the groups MILI and
// UU (the models a key can call depend on its group).
//
// The document says an unclear result must be reconciled, never re-sent, so no Idempotency-Key is
// sent. The /content endpoint answers the file itself, so it is streamed as is.

// ShuikuleSeedanceDefaultBaseURL is the default upstream address (with or without /v1 the gateway
// normalizes it). An account's own base_url takes precedence.
const ShuikuleSeedanceDefaultBaseURL = "https://shuikule.top"

const (
	shuikuleSeedanceBDUpstream = "BD Seedance2.5"
	shuikuleSeedanceSKUpstream = "SK-sd2.5-u"

	ShuikuleSeedanceBDPublicModel = "Seedance2.5-SKL-BD"
	ShuikuleSeedanceSKPublicModel = "Seedance2.5-SKL-SK"
)

// shuikuleBDRatios / shuikuleSKRatios are the ratios of the document's catalog table (16:9 when
// omitted). "auto" is accepted for BD and is not listed in capabilities.
var shuikuleBDRatios = []string{"auto", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}
var shuikuleSKRatios = []string{"16:9", "9:16"}

// shuikuleSeedanceModels lists the models the gateway offers. Add a row, and a channel price, to
// make another upstream model callable.
var shuikuleSeedanceModels = []jijiuModelSpec{
	{
		// Per request (channel: 19 credits). 720p only, 5-30 s, 30 / 10 / 10.
		Name: shuikuleSeedanceBDUpstream, PublicName: ShuikuleSeedanceBDPublicModel, MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
	{
		// Per second (channel price per second). 720p only, 5-30 s, 30 / 10 / 10.
		Name: shuikuleSeedanceSKUpstream, PublicName: ShuikuleSeedanceSKPublicModel, MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
	},
}

// shuikuleModelNames lists the public names of every model in the table, in table order. Account
// model sync uses it, so the whitelist an administrator saves holds the names clients see.
func shuikuleModelNames() []string {
	names := make([]string, 0, len(shuikuleSeedanceModels))
	for _, spec := range shuikuleSeedanceModels {
		names = append(names, spec.publicName())
	}
	return names
}

// shuikuleModelSpecFor finds a model by either its upstream name or its public name, ignoring case
// (the upstream name sent is always the table's exact spelling).
func shuikuleModelSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	for _, spec := range shuikuleSeedanceModels {
		if strings.EqualFold(spec.Name, model) || strings.EqualFold(spec.publicName(), model) {
			return spec, true
		}
	}
	return jijiuModelSpec{}, false
}

func ppVideoIsShuikuleSeedanceModel(model string) bool {
	_, ok := shuikuleModelSpecFor(model)
	return ok
}

// ppVideoShuikulePublicModel resolves either accepted name of a model to its public name.
func ppVideoShuikulePublicModel(model string) (string, bool) {
	spec, ok := shuikuleModelSpecFor(model)
	if !ok {
		return "", false
	}
	return spec.publicName(), true
}

// ppVideoShuikulePublicModels maps a list of model names to the public names of the models that
// belong to this platform, without duplicates, so a whitelist saved under the upstream name is
// listed under the public one. Names that are not a model of this platform are dropped.
func ppVideoShuikulePublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoShuikulePublicModel(model)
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

// ppVideoShuikuleModelAliases lists every name a model answers to, public name first.
func ppVideoShuikuleModelAliases(model string) []string {
	spec, ok := shuikuleModelSpecFor(model)
	if !ok {
		return nil
	}
	if spec.publicName() == spec.Name {
		return []string{spec.Name}
	}
	return []string{spec.publicName(), spec.Name}
}

// shuikuleRatiosFor returns the ratios the supplier documents for one model.
func shuikuleRatiosFor(spec jijiuModelSpec) []string {
	if spec.Name == shuikuleSeedanceSKUpstream {
		return shuikuleSKRatios
	}
	return shuikuleBDRatios
}

func shuikuleRatioAllowed(spec jijiuModelSpec, ratio string) bool {
	for _, candidate := range shuikuleRatiosFor(spec) {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// normalizeShuikuleSeedancePayload validates a native (v1) request and returns the upstream body.
//
// The shared normalizer enforces the model's length, resolution and reference limits and the
// prompt, and refuses frames, seed, watermark, callbacks, generate_audio and assets. On top of it
// this function checks what is specific to this upstream: `size` and `omni_reference_task_type` are
// not offered, and the ratio must be one of the model's documented set (ratio and aspect_ratio must
// agree). The flat result of the shared normalizer is then moved into the upstream's nesting: model,
// prompt and seconds stay at the top level, the resolution and the ratio go to
// metadata.__workbench_passthrough, the reference media to metadata.__workbench_refs.
func normalizeShuikuleSeedancePayload(body []byte, public *PPVideoPublicRequest) (map[string]any, error) {
	if public == nil {
		return nil, fmt.Errorf("Seedance request body is required")
	}
	for _, path := range []string{"size", "omni_reference_task_type"} {
		if value := gjson.GetBytes(body, path); value.Exists() && value.Type != gjson.Null {
			return nil, fmt.Errorf("Seedance does not support %s; use ratio and resolution", path)
		}
	}

	// The model decides the ratio set. An unknown model falls through to the shared normalizer, which
	// refuses it with the standard message.
	ratio := ""
	upstreamModel := strings.TrimSpace(public.UpstreamModel)
	if upstreamModel == "" {
		upstreamModel = strings.TrimSpace(public.Model)
	}
	if spec, ok := shuikuleModelSpecFor(upstreamModel); ok {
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
		if ratio != "" && !shuikuleRatioAllowed(spec, ratio) {
			return nil, fmt.Errorf("Seedance ratio must be one of %s", strings.Join(shuikuleRatiosFor(spec), ", "))
		}
	}

	flat, err := normalizeSeedanceSpecPayload(body, public, shuikuleModelSpecFor, xsnReferencesFromRequest)
	if err != nil {
		return nil, err
	}
	return shuikuleNestPayload(flat, ratio), nil
}

// shuikuleNestPayload moves the flat body of the shared normalizer (model, prompt, seconds,
// resolution, images, videos, audios; the default field names of jijiuModelSpec) into the nesting
// the upstream reads. The ratio, when the client gave one, is written as aspect_ratio.
func shuikuleNestPayload(flat map[string]any, ratio string) map[string]any {
	result := map[string]any{
		"model":   flat["model"],
		"prompt":  flat["prompt"],
		"seconds": flat["seconds"],
	}
	passthrough := map[string]any{}
	if ratio != "" {
		passthrough["aspect_ratio"] = ratio
	}
	if resolution, ok := flat["resolution"]; ok {
		passthrough["resolution"] = resolution
	}
	metadata := map[string]any{"__workbench_passthrough": passthrough}

	refs := map[string]any{}
	for flatKey, refKey := range map[string]string{
		"images": "reference_image_urls",
		"videos": "reference_video_urls",
		"audios": "reference_audio_urls",
	} {
		if values, ok := flat[flatKey]; ok {
			refs[refKey] = values
		}
	}
	if len(refs) > 0 {
		metadata["__workbench_refs"] = refs
	}
	result["metadata"] = metadata
	return result
}

// finalizeShuikuleSeedanceResponse reads the task the same way as the xsn, xm, naiwa, v6k and fox
// platforms: the status comes from the explicit status field only (queued / pending / processing /
// in_progress / completed / failed; any other value counts as still processing), a failed task
// carries its reason in `error` or `fail_reason`, and billing uses the requested seconds.
func finalizeShuikuleSeedanceResponse(result PPVideoResponse, body []byte) PPVideoResponse {
	return finalizeXSNSeedanceResponse(result, body)
}

// ppVideoShuikuleRemoveUpstreamFields drops what the upstream's task object says about its own
// accounting: the usage, cost and price figures are the supplier's, not ours.
func ppVideoShuikuleRemoveUpstreamFields(payload map[string]any) {
	ppVideoXMRemoveUpstreamFields(payload)
}

// fillPPVideoShuikuleCapabilities reports the limits of one model, read from the table the
// normalizer enforces, with the model's documented fixed ratios ("auto" is accepted but not listed).
func fillPPVideoShuikuleCapabilities(capabilities *PPVideoModelCapabilities, spec jijiuModelSpec) {
	fillPPVideoJijiuCapabilities(capabilities, spec)
	ratios := make([]string, 0, len(shuikuleRatiosFor(spec)))
	for _, ratio := range shuikuleRatiosFor(spec) {
		if ratio != "auto" {
			ratios = append(ratios, ratio)
		}
	}
	capabilities.Ratios = ratios
}
