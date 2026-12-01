package service

// toShuikule translates a v2 request for the shuikule-seedance platform. toJijiu's output (model,
// prompt, duration, ratio, resolution, images / videos / audios in the order they were sent) is read
// by the native normalizer, so the rules are shared: no frames, audio switch, seed, watermark,
// callback, metadata or options, prompt and duration required. The native normalizer then enforces
// the model's limits and writes the upstream's nesting (metadata.__workbench_passthrough and
// metadata.__workbench_refs). Asset names are not forwarded: the upstream only takes plain URL
// arrays, so a reference by name has no effect here.
func (r *ppVideoUnifiedRequest) toShuikule() (map[string]any, error) {
	return r.toJijiu()
}
