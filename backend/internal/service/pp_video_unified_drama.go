package service

// toDrama translates a v2 request for the drama-seedance platform. toJijiu's output (model, prompt,
// duration, ratio, resolution, images / videos / audios in the order they were sent) is read by the
// native normalizer, so the rules are shared: no frames, audio switch, seed, watermark, callback,
// metadata or options, prompt and duration required. The native normalizer then enforces the limits,
// the ratio set and the prompt placeholders (@图N / @视频N / @音频N, every reference mentioned), and
// writes the body with the upstream's single references array. Asset names are not forwarded: the
// upstream numbers its references by position per kind, so a reference by name has no effect here and
// the prompt must use the numbered placeholders.
func (r *ppVideoUnifiedRequest) toDrama() (map[string]any, error) {
	return r.toJijiu()
}
