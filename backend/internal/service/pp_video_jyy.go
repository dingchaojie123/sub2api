package service

import (
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
)

// jyy-seedance is the Seedance 2.0 "全能" line of the supplier site shu89.com (the operator's
// integration document, 2026-11-25; the model ids end in "-jyy-v"). It speaks the OpenAI-style video
// protocol with a JSON body: POST /v1/videos answers a task object with a string `id`,
// GET /v1/videos/{id} reports pending / processing / completed / failed (HTTP 200 even for a failed
// task; the reason is in `error.message`) and, once completed, the result address in `video_url`
// (also `result.video_url`). Every call carries the upstream key as a Bearer credential.
//
// Request fields (the document): model, prompt (required), seconds (whole seconds), ratio (the
// document's table says `ratio`, its example body says `aspect_ratio`, so both are sent with the
// same value), resolution (`480p` / `720p`) and the reference media as public URL arrays: images /
// videos / audios (the shared normalizer writes them). The document lists no first / last frame, no
// seed, no audio switch and no callback, so none of them is offered: a request that names one is
// refused with a message instead of being dropped.
//
// Four models are offered (the operator's decision, 2026-11-25), described with the same table type
// as the jijiu and v6k platforms (jijiuModelSpec) and run through the same normalizer
// (normalizeSeedanceSpecPayload) for the prompt, the length, the resolution and the reference limits.
// The resolution is part of each model id, so every model has exactly one resolution (it is still
// sent in the resolution field, which the document lists; it matches the id):
//
//   - 全能2.0-fast-480p-jyy-v: 480p, 4-15 s, 9 images / 3 videos / 3 audios, per request (channel: 5 credits);
//   - 全能2.0-fast-720p-jyy-v: 720p, same limits, per request (channel: 11 credits);
//   - 全能2.0-mini-480p-jyy-v: 480p, same limits, per request (channel: 3 credits);
//   - 全能2.0-mini-720p-jyy-v: 720p, same limits, per request (channel: 5 credits).
//
// The document's own text says the length is 5-12 s, but its example uses a generic model id
// (sora-1.0) and the operator's per-model figures are 4-15 s, so 4-15 is used (a request the upstream
// refuses fails there and the hold is released). This gateway requires the length like every other
// Seedance platform. The prices live in the channel, not in code (the credits above are the operator's
// price per request, set as the channel price).
//
// Names: the upstream ids contain Chinese text and clients that pick video models by name look for
// "Seedance". Clients see Seedance2.0-JYY-fast-480p / -fast-720p / -mini-480p / -mini-720p. The upstream
// id is the only one ever sent upstream; requests may use either name, and the model list, the task
// record and the response show the public one. Channel prices are read under the public name first,
// then the upstream id.
//
// Delivery: the document gives the finished video as a direct address (`video_url`) and documents no
// /content endpoint, so this platform is delivered like the direct-link platforms (Guangying, Kling,
// Wan): the task response keeps the upstream's address and the task pages fetch it from the stored
// response. It is therefore NOT in the authenticated-content lists of the other Seedance platforms.
//
// ASSUMED, not read from the supplier: that the ids are exactly the names the operator wrote, and that
// the upstream accepts the same `ratio` / `aspect_ratio` value twice. Which models a key can call is
// decided by the key's group on the upstream, so an account's model whitelist holds only the models
// that key can use (the same as the jijiu, vshi, zexi and xm platforms).
//
// A submission whose answer is lost must be reconciled, never re-sent, so no Idempotency-Key is sent.

// JYYSeedanceDefaultBaseURL is the default upstream address (with or without /v1 the gateway
// normalizes it). An account's own base_url takes precedence.
const JYYSeedanceDefaultBaseURL = "https://shu89.com"

// jyySeedanceRatios are the ratios the document lists (the upstream's default applies when omitted).
var jyySeedanceRatios = []string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9"}

// jyySeedanceModels lists the models the gateway offers. Add a row, and a channel price, to make
// another upstream model callable.
var jyySeedanceModels = []jijiuModelSpec{
	{
		Name: "全能2.0-fast-480p-jyy-v", PublicName: "Seedance2.0-JYY-fast-480p", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"480p"}, DefaultResolution: "480p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, RatioField: "ratio",
	},
	{
		Name: "全能2.0-fast-720p-jyy-v", PublicName: "Seedance2.0-JYY-fast-720p", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, RatioField: "ratio",
	},
	{
		Name: "全能2.0-mini-480p-jyy-v", PublicName: "Seedance2.0-JYY-mini-480p", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"480p"}, DefaultResolution: "480p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, RatioField: "ratio",
	},
	{
		Name: "全能2.0-mini-720p-jyy-v", PublicName: "Seedance2.0-JYY-mini-720p", MinSeconds: 4, MaxSeconds: 15,
		Resolutions: []string{"720p"}, DefaultResolution: "720p", ForwardResolution: true,
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, RatioField: "ratio",
	},
}

// jyyModelNames lists the public names of every model in the table, in table order. Account model
// sync uses it, so the whitelist an administrator saves holds the names clients see.
func jyyModelNames() []string {
	names := make([]string, 0, len(jyySeedanceModels))
	for _, spec := range jyySeedanceModels {
		names = append(names, spec.publicName())
	}
	return names
}

// jyyModelSpecFor finds a model by either its upstream name or its public name, ignoring case
// (the upstream name sent is always the table's exact spelling).
func jyyModelSpecFor(model string) (jijiuModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return jijiuModelSpec{}, false
	}
	for _, spec := range jyySeedanceModels {
		if strings.EqualFold(spec.Name, model) || strings.EqualFold(spec.publicName(), model) {
			return spec, true
		}
	}
	return jijiuModelSpec{}, false
}

func ppVideoIsJYYSeedanceModel(model string) bool {
	_, ok := jyyModelSpecFor(model)
	return ok
}

// ppVideoJYYPublicModel resolves either accepted name of a model to its public name.
func ppVideoJYYPublicModel(model string) (string, bool) {
	spec, ok := jyyModelSpecFor(model)
	if !ok {
		return "", false
	}
	return spec.publicName(), true
}

// ppVideoJYYPublicModels maps a list of model names to the public names of the models that belong
// to this platform, without duplicates, so a whitelist saved under the upstream name is listed
// under the public one. Names that are not a model of this platform are dropped.
func ppVideoJYYPublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoJYYPublicModel(model)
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

// ppVideoJYYModelAliases lists every name a model answers to, public name first.
func ppVideoJYYModelAliases(model string) []string {
	spec, ok := jyyModelSpecFor(model)
	if !ok {
		return nil
	}
	if spec.publicName() == spec.Name {
		return []string{spec.Name}
	}
	return []string{spec.publicName(), spec.Name}
}

func jyyRatioAllowed(ratio string) bool {
	for _, candidate := range jyySeedanceRatios {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// normalizeJYYSeedancePayload validates a native (v1) request and returns the upstream body.
//
// The shared normalizer enforces the model's length, resolution and reference limits and the
// prompt, and refuses frames, seed, watermark, callbacks, generate_audio and assets. On top of it
// this function checks what is specific to this upstream: the ratio must be one of the documented
// set (ratio and aspect_ratio must agree), and `size` / `omni_reference_task_type` are not offered.
// The result keeps the upstream's own names (seconds, ratio, resolution, images, videos, audios) and
// repeats the ratio as `aspect_ratio`, because the document names the field both ways.
func normalizeJYYSeedancePayload(body []byte, public *PPVideoPublicRequest) (map[string]any, error) {
	if public == nil {
		return nil, fmt.Errorf("Seedance request body is required")
	}
	for _, path := range []string{"size", "omni_reference_task_type"} {
		if value := gjson.GetBytes(body, path); value.Exists() && value.Type != gjson.Null {
			return nil, fmt.Errorf("Seedance does not support %s", path)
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
	if ratio != "" && !jyyRatioAllowed(ratio) {
		return nil, fmt.Errorf("Seedance ratio must be one of %s", strings.Join(jyySeedanceRatios, ", "))
	}

	payload, err := normalizeSeedanceSpecPayload(body, public, jyyModelSpecFor, xsnReferencesFromRequest)
	if err != nil {
		return nil, err
	}
	if ratio != "" {
		payload["aspect_ratio"] = ratio
	}
	return payload, nil
}

// finalizeJYYSeedanceResponse reads the task the same way as the xsn, xm, naiwa and v6k platforms:
// the status comes from the explicit status field only (completed / failed; any other value, such
// as pending or processing, counts as still processing), a failed task carries its reason in
// `error`, and billing uses the requested seconds.
func finalizeJYYSeedanceResponse(result PPVideoResponse, body []byte) PPVideoResponse {
	return finalizeXSNSeedanceResponse(result, body)
}

// ppVideoJYYRemoveUpstreamFields drops what the upstream's task object says about its own
// accounting: the usage, cost and price figures are the supplier's, not ours.
func ppVideoJYYRemoveUpstreamFields(payload map[string]any) {
	ppVideoXMRemoveUpstreamFields(payload)
}

// fillPPVideoJYYCapabilities reports the limits of one model, read from the table the normalizer
// enforces, with the documented ratios.
func fillPPVideoJYYCapabilities(capabilities *PPVideoModelCapabilities, spec jijiuModelSpec) {
	fillPPVideoJijiuCapabilities(capabilities, spec)
	capabilities.Ratios = append([]string(nil), jyySeedanceRatios...)
}
