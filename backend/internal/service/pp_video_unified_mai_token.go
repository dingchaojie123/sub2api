package service

import (
	"fmt"
	"strings"
)

// toMaiToken translates to the native request shape of the Mai Token models: the model's public
// name, top-level duration/ratio/generate_audio/watermark, and the reference lists
// referenceImages / referenceVideos / referenceAudios plus first_image / last_image (only for a
// model that offers frames). The native shape has no notion of asset names, so
// names are only checked for uniqueness. Its own validators (duration range,
// reference limits, frame rules) run again on the translated body; the checks
// here use neutral wording and point at the v2 field that is wrong. Every limit comes from the
// model's row in maiTokenModels.
func (r *ppVideoUnifiedRequest) toMaiToken() (map[string]any, error) {
	if err := r.rejectUnsupported(ppVideoUnifiedSupport{generateAudio: true, watermark: true}); err != nil {
		return nil, err
	}
	if len(r.options) > 0 {
		return nil, ppVideoUnifiedUnsupportedOption(r.options[0])
	}
	if r.model == "" {
		return nil, ppVideoUnifiedErr("model", "is required for this model")
	}
	spec, ok := maiTokenModelSpecFor(r.model)
	if !ok {
		return nil, ppVideoUnifiedErr("model", "must be one of %s for this model", maiTokenAcceptedModelNames())
	}
	if r.prompt == "" {
		return nil, ppVideoUnifiedErr("prompt", "is required for this model")
	}
	if r.duration != nil && (*r.duration < int64(spec.MinSeconds) || *r.duration > int64(spec.MaxSeconds)) {
		return nil, ppVideoUnifiedErr("duration", "must be between %d and %d for this model", spec.MinSeconds, spec.MaxSeconds)
	}
	resolution := ""
	if r.resolution != "" {
		resolution = strings.ToLower(strings.TrimSpace(r.resolution))
		if !spec.allowsResolution(resolution) {
			if len(spec.Resolutions) == 1 {
				return nil, ppVideoUnifiedErr("resolution", "must be %s for this model", spec.Resolutions[0])
			}
			return nil, ppVideoUnifiedErr("resolution", "must be one of %s for this model", strings.Join(spec.Resolutions, ", "))
		}
	}
	if r.ratio != "" && !spec.allowsRatio(r.ratio) {
		return nil, ppVideoUnifiedErr("ratio", "must be one of %s for this model", strings.Join(spec.Ratios, ", "))
	}

	for _, asset := range r.assets {
		if err := validateMaiTokenHTTPURL("url", asset.URL); err != nil {
			return nil, ppVideoUnifiedErr(fmt.Sprintf("assets[%d].url", asset.Index), "must be a public HTTP(S) URL")
		}
	}
	media := r.groupAssets()
	if media.hasFrames() && !spec.FirstLastFrame {
		index := 0
		if media.firstFrame != nil {
			index = media.firstFrame.Index
		} else if media.lastFrame != nil {
			index = media.lastFrame.Index
		}
		return nil, ppVideoUnifiedErr(fmt.Sprintf("assets[%d].role", index), "first_frame and last_frame are not supported for this model")
	}
	if media.lastFrame != nil && media.firstFrame == nil {
		return nil, ppVideoUnifiedErr(fmt.Sprintf("assets[%d].role", media.lastFrame.Index), "last_frame requires a first_frame for this model")
	}
	if media.hasFrames() && media.referenceCount() > 0 {
		return nil, errPPVideoUnifiedFramesWithReferences
	}
	if err := ppVideoUnifiedCheckLimit(media.referenceImages, spec.MaxImages, "reference images"); err != nil {
		return nil, err
	}
	if err := ppVideoUnifiedCheckLimit(media.referenceVideos, spec.MaxVideos, "reference videos"); err != nil {
		return nil, err
	}
	if err := ppVideoUnifiedCheckLimit(media.referenceAudios, spec.MaxAudios, "reference audios"); err != nil {
		return nil, err
	}

	payload := map[string]any{"model": spec.Public, "prompt": r.prompt}
	if r.duration != nil {
		payload["duration"] = *r.duration
	}
	if resolution != "" {
		payload["resolution"] = resolution
	}
	if r.ratio != "" {
		payload["ratio"] = r.ratio
	}
	if len(media.referenceImages) > 0 {
		payload["referenceImages"] = ppVideoUnifiedURLs(media.referenceImages)
	}
	if len(media.referenceVideos) > 0 {
		payload["referenceVideos"] = ppVideoUnifiedURLs(media.referenceVideos)
	}
	if len(media.referenceAudios) > 0 {
		payload["referenceAudios"] = ppVideoUnifiedURLs(media.referenceAudios)
	}
	if media.firstFrame != nil {
		payload["first_image"] = media.firstFrame.URL
	}
	if media.lastFrame != nil {
		payload["last_image"] = media.lastFrame.URL
	}
	if r.generateAudio != nil {
		payload["generate_audio"] = *r.generateAudio
	}
	if r.watermark != nil {
		payload["watermark"] = *r.watermark
	}
	return payload, nil
}
