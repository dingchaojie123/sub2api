package service

import (
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
)

// fox-seedance is the Seedance line of the supplier 狐AI (Fox AI), reached through its new-api site
// https://newapi.foxfoxiiix.xyz (the operator's integration document "API 接入文档 · 狐 AI", saved
// 2026-11-24). This is NOT the guangying platform: that one speaks the vendor's canvas / plug-in task
// API, this one is the vendor's OpenAI-style video API with a plain Bearer key. POST /v1/videos
// answers a task object with a string `id`, GET /v1/videos/{id} reports queued / in_progress /
// completed / failed (a failed task carries error.message / error.code), and GET
// /v1/videos/{id}/content delivers the file: the document says it may answer 307 to a signed object
// store address (the HTTP client follows it and, being a cross-host redirect, does not forward the
// key) or 200 / 206 with the bytes. Every call carries the upstream key as a Bearer credential.
//
// Request fields (the document, 5.9 and 5.16): model (the exact id), prompt (required), seconds
// (`duration` is the same field and both must agree), resolution (lower case), aspect_ratio (`ratio`
// and `size` are the same field) and the reference media as public HTTPS address arrays image_urls /
// video_urls / audio_urls. The document also lists mode, first / last frames (input_reference /
// last_frame), omni_reference_task_type, output_format and, for the 2.0 line, seed; none of them is
// sent: a request that names one is refused with a message instead of being dropped (the shared
// normalizer does that).
//
// Three models are offered (the operator's decision, 2026-11-24), described with the same table type
// as the jijiu platform (jijiuModelSpec) and run through the same normalizer
// (normalizeSeedanceSpecPayload) for the prompt, the length, the resolution and the reference limits.
// All three are billed per request (channel prices: 19 / 11 / 15 credits) and were sold at 720p only at
// first; 480p was opened on 2026-11-25 (720p stays the default, and is always sent explicitly):
//
//   - sd-2.5-满血 (Seedance 2.5): 5-30 s, 30 images / 10 videos / 10 audios;
//   - sd-2.0-满血 (Seedance 2.0): 9 images / 3 videos / 3 audios, 5-15 s. The operator's text says
//     "5-30秒" for this model as well, but the supplier's document gives 4-15 s for it (5.2 and 5.9)
//     and 30 s only for the 2.5 line, so the maximum here is the supplier's 15 s; a request the
//     upstream would refuse is refused here with a clear message. If the supplier really accepts 30 s,
//     raise MaxSeconds of this row and nothing else. A reference audio needs at least one reference
//     image or video for this model (5.8, 5.12: "不支持仅参考音频"), which is checked locally;
//   - seedance2.5-flash (Seedance 2.5 flash): 5-30 s, 10 images / 5 videos / 5 audios.
//
// The minimum length is the operator's 5 s (the supplier's own minimum is 4 s). The supplier's default
// resolution is 480p for the full-blood models (5.9), so the 720p the operator sells is always sent
// explicitly. The supplier also sells 1080p (and 4k for sd-2.0-满血) at per-second prices; those are not
// opened. 480p is the same per-request model: the channel price is read per resolution tier (labels 480p
// / 720p) and a model without a 480p tier is charged its default price.
// The supplier's price for a request is per second, the operator's price is per request, so a long
// request is cheaper for the customer than for the operator's cost; that is a pricing decision, not
// something this code adjusts.
//
// Names: the upstream ids of the two full-blood models contain Chinese text and the flash id is the
// supplier's own, and clients that pick video models by name look for "Seedance". Clients see
// Seedance2.5-FOX-full / Seedance2.0-FOX-full / Seedance2.5-FOX-flash. The upstream id is the only one
// ever sent upstream; requests may use either name, and the model list, the task record and the
// response show the public one. Channel prices are read under the public name first, then the
// upstream id.
//
// Ratios (5.8, 5.9 and 5.16): both full-blood models take 16:9, 9:16, 1:1, 4:3, 3:4, 21:9 and 9:21;
// seedance2.5-flash takes the same without 9:21 (its "adaptive" value, which the document allows only
// together with reference media, is not offered). The upstream's default ratio is 16:9. This gateway
// still requires the length like every other Seedance platform.
//
// The document says a submission whose answer is lost must be reconciled, never re-sent, so no
// Idempotency-Key is sent. The /content endpoint answers the file itself (or redirects to it), so it
// is streamed as is.
//
// ASSUMED, not verified against the supplier: that the upstream ids are exactly the names the
// operator wrote and the document lists, that image_urls / video_urls / audio_urls are accepted by
// all three models (the document says so for each), and that the operator's key is in the group that
// may call them (the document says the models a key can call depend on its group).

// FoxSeedanceDefaultBaseURL is the default upstream address (with or without /v1 the gateway
// normalizes it). An account's own base_url takes precedence.
const FoxSeedanceDefaultBaseURL = "https://newapi.foxfoxiiix.xyz"

const (
	foxSeedance25FullUpstream  = "sd-2.5-满血"
	foxSeedance20FullUpstream  = "sd-2.0-满血"
	foxSeedance25FlashUpstream = "seedance2.5-flash"

	FoxSeedance25FullPublicModel  = "Seedance2.5-FOX-full"
	FoxSeedance20FullPublicModel  = "Seedance2.0-FOX-full"
	FoxSeedance25FlashPublicModel = "Seedance2.5-FOX-flash"

	// FoxSeedance25FullPerSecondPublicModel is the per-second variant of sd-2.5-满血 (2026-11-24, the
	// operator's request): the same upstream model and limits as Seedance2.5-FOX-full, offered under its
	// own public name so the channel can price it per second while the per-request model keeps its
	// per-request price. It answers only to its public name (never to the upstream id, which belongs to
	// the per-request model).
	FoxSeedance25FullPerSecondPublicModel = "Seedance2.5-FOX-full-sec"
)

// foxSeedanceFullRatios are the ratios of the two full-blood models; the flash model has the same
// set without 9:21 (foxSeedanceFlashRatios). 16:9 when omitted.
var foxSeedanceFullRatios = []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "9:21"}
var foxSeedanceFlashRatios = []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}

// foxSeedanceModels lists the models the gateway offers. Add a row, and a channel price, to make
// another upstream model callable.
var foxSeedanceModels = []jijiuModelSpec{
	{
		// Seedance 2.5 full-blood, per request (channel: 19 credits). 480p / 720p, 5-30 s.
		Name: foxSeedance25FullUpstream, PublicName: FoxSeedance25FullPublicModel, MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
		ImageField: "image_urls", VideoField: "video_urls", AudioField: "audio_urls", RatioField: "aspect_ratio",
	},
	{
		// Seedance 2.0 full-blood, per request (channel: 11 credits). 480p / 720p. The operator wrote
		// "5-30秒"; the supplier's document gives 4-15 s for this model, so 5-15 s (see the header).
		Name: foxSeedance20FullUpstream, PublicName: FoxSeedance20FullPublicModel, MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3,
		ImageField: "image_urls", VideoField: "video_urls", AudioField: "audio_urls", RatioField: "aspect_ratio",
	},
	{
		// Seedance 2.5 flash, per request (channel: 15 credits). 480p / 720p, 5-30 s.
		Name: foxSeedance25FlashUpstream, PublicName: FoxSeedance25FlashPublicModel, MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 10, MaxVideos: 5, MaxAudios: 5,
		ImageField: "image_urls", VideoField: "video_urls", AudioField: "audio_urls", RatioField: "aspect_ratio",
	},
	{
		// Seedance 2.5 full-blood, per-second variant (channel: price per second, one tier per resolution:
		// 480p / 720p). The same upstream id, resolutions, length, reference limits and fields as the first
		// row; it MUST stay after that row, because a lookup by the upstream id returns the first row (the
		// per-request model).
		Name: foxSeedance25FullUpstream, PublicName: FoxSeedance25FullPerSecondPublicModel, MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 30, MaxVideos: 10, MaxAudios: 10,
		ImageField: "image_urls", VideoField: "video_urls", AudioField: "audio_urls", RatioField: "aspect_ratio",
	},
}

// foxIsPerSecondVariant reports whether a spec is the per-second variant, which shares its upstream id
// with the per-request model and so is told apart by its public name only.
func foxIsPerSecondVariant(spec jijiuModelSpec) bool {
	return spec.publicName() == FoxSeedance25FullPerSecondPublicModel
}

// foxModelNames lists the public names of every model in the table, in table order. Account model
// sync uses it, so the whitelist an administrator saves holds the names clients see.
func foxModelNames() []string {
	names := make([]string, 0, len(foxSeedanceModels))
	for _, spec := range foxSeedanceModels {
		names = append(names, spec.publicName())
	}
	return names
}

// foxModelSpecFor finds a model by either its upstream name or its public name, ignoring case
// (the upstream name sent is always the table's exact spelling).
func foxModelSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	for _, spec := range foxSeedanceModels {
		if strings.EqualFold(spec.Name, model) || strings.EqualFold(spec.publicName(), model) {
			return spec, true
		}
	}
	return jijiuModelSpec{}, false
}

func ppVideoIsFoxSeedanceModel(model string) bool {
	_, ok := foxModelSpecFor(model)
	return ok
}

// ppVideoFoxPublicModel resolves either accepted name of a model to its public name.
func ppVideoFoxPublicModel(model string) (string, bool) {
	spec, ok := foxModelSpecFor(model)
	if !ok {
		return "", false
	}
	return spec.publicName(), true
}

// ppVideoFoxPublicModels maps a list of model names to the public names of the models that belong
// to this platform, without duplicates, so a whitelist saved under the upstream name is listed
// under the public one. Names that are not a model of this platform are dropped.
func ppVideoFoxPublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoFoxPublicModel(model)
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

// ppVideoFoxModelAliases lists every name a model answers to, public name first.
func ppVideoFoxModelAliases(model string) []string {
	spec, ok := foxModelSpecFor(model)
	if !ok {
		return nil
	}
	if foxIsPerSecondVariant(spec) {
		// The upstream id belongs to the per-request model: answering to it here would make the
		// variant share that model's price, whitelist entry and hub line.
		return []string{spec.publicName()}
	}
	if spec.publicName() == spec.Name {
		return []string{spec.Name}
	}
	return []string{spec.publicName(), spec.Name}
}

// foxRatiosFor returns the ratios the supplier documents for one model.
func foxRatiosFor(spec jijiuModelSpec) []string {
	if spec.Name == foxSeedance25FlashUpstream {
		return foxSeedanceFlashRatios
	}
	return foxSeedanceFullRatios
}

func foxRatioAllowed(spec jijiuModelSpec, ratio string) bool {
	for _, candidate := range foxRatiosFor(spec) {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// normalizeFoxSeedancePayload validates a native (v1) request and returns the upstream body.
//
// The shared normalizer enforces the model's length, resolution and reference limits and the
// prompt, and refuses frames, seed, watermark, callbacks, generate_audio and assets. On top of it
// this function checks what is specific to this upstream: `size` and `mode` are not offered,
// `omni_reference_task_type` may only be "reference" (edit and extend are not offered; the field is
// never sent), the ratio must be one of the model's documented set (ratio and aspect_ratio must
// agree), and the 2.0 model needs a reference image or video next to a reference audio. The result keeps the upstream's own names: seconds, aspect_ratio, resolution, image_urls,
// video_urls, audio_urls.
func normalizeFoxSeedancePayload(body []byte, public *PPVideoPublicRequest) (map[string]any, error) {
	if public == nil {
		return nil, fmt.Errorf("Seedance request body is required")
	}
	for _, path := range []string{"size", "mode"} {
		if value := gjson.GetBytes(body, path); value.Exists() && value.Type != gjson.Null {
			return nil, fmt.Errorf("Seedance does not support %s; use ratio and resolution", path)
		}
	}
	if value := gjson.GetBytes(body, "omni_reference_task_type"); value.Exists() && value.Type != gjson.Null {
		if value.Type != gjson.String {
			return nil, fmt.Errorf("Seedance omni_reference_task_type must be a string")
		}
		if kind := strings.ToLower(strings.TrimSpace(value.String())); kind != "" && kind != "reference" {
			return nil, fmt.Errorf("Seedance does not support omni_reference_task_type %q for this model; only reference is offered", strings.TrimSpace(value.String()))
		}
	}

	// The model decides the ratio set. An unknown model falls through to the shared normalizer, which
	// refuses it with the standard message.
	upstreamModel := strings.TrimSpace(public.UpstreamModel)
	if upstreamModel == "" {
		upstreamModel = strings.TrimSpace(public.Model)
	}
	if spec, ok := foxModelSpecFor(upstreamModel); ok {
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
		if ratio != "" && !foxRatioAllowed(spec, ratio) {
			return nil, fmt.Errorf("Seedance ratio must be one of %s", strings.Join(foxRatiosFor(spec), ", "))
		}
		if spec.Name == foxSeedance20FullUpstream {
			refs, err := xsnReferencesFromRequest(body)
			if err == nil && len(refs.audios) > 0 && len(refs.images) == 0 && len(refs.videos) == 0 {
				return nil, fmt.Errorf("Seedance reference audio needs at least one reference image or video for this model")
			}
		}
	}

	return normalizeSeedanceSpecPayload(body, public, foxModelSpecFor, xsnReferencesFromRequest)
}

// finalizeFoxSeedanceResponse reads the task the same way as the xsn, xm, naiwa and v6k platforms:
// the status comes from the explicit status field only (queued / in_progress / completed / failed;
// any other value counts as still processing), a failed task carries its reason in `error`, and
// billing uses the requested seconds.
func finalizeFoxSeedanceResponse(result PPVideoResponse, body []byte) PPVideoResponse {
	return finalizeXSNSeedanceResponse(result, body)
}

// ppVideoFoxRemoveUpstreamFields drops what the upstream's task object says about its own
// accounting: the usage, cost and price figures are the supplier's, not ours.
func ppVideoFoxRemoveUpstreamFields(payload map[string]any) {
	ppVideoXMRemoveUpstreamFields(payload)
}

// fillPPVideoFoxCapabilities reports the limits of one model, read from the table the normalizer
// enforces, with the model's documented ratios.
func fillPPVideoFoxCapabilities(capabilities *PPVideoModelCapabilities, spec jijiuModelSpec) {
	fillPPVideoJijiuCapabilities(capabilities, spec)
	capabilities.Ratios = append([]string(nil), foxRatiosFor(spec)...)
}
