package service

// toEven translates a v2 request for the even-seedance platform. toJijiu's output (model, prompt,
// duration, ratio, resolution, images / videos / audios in the order they were sent) is read by the
// native normalizer, so the rules are shared: no frames, audio switch, seed, watermark, callback,
// metadata or options, prompt and duration required. The native normalizer then requires the
// resolution for a model without a table row, enforces the limits and the ratio set, and writes the
// body in the shape of the model (flat, doubao metadata.content, or the fast line's metadata.videos /
// metadata.audios). Asset names are not forwarded: the upstream only takes plain URL lists, so a
// reference by name has no effect here.
func (r *ppVideoUnifiedRequest) toEven() (map[string]any, error) {
	return r.toJijiu()
}
