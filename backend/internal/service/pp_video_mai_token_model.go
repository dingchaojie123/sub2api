package service

import "strings"

// MaiTokenSeedancePublicModel is the model name shown to downstream clients.
// MaiTokenSeedanceModel stays the name the upstream knows and is the only value
// ever sent to it. Requests may use either name, so integrations that were built
// against the upstream name keep working; everything shown to clients (model
// list, response model, documentation, price lookup) uses the public name.
const MaiTokenSeedancePublicModel = "Seedance2.5-480全参"

// The models added 2026-11-30 (the operator's list, prices in credits per second, one channel
// tier per resolution). The five Seedance models are shown under Seedance-style public names
// because the upstream ids start with "sdj", which downstream filters drop; the upstream id is
// still accepted as an alias in requests and is the only name ever sent upstream. The two Wan
// models keep their upstream ids.
//
//   - sdj-2.0-fast  -> Seedance2.0-fast   480p 0.4 / 720p 0.5
//   - sdj-2.0-mini  -> Seedance2.0-mini   480p 0.3 / 720p 0.4   (the operator wrote "¥0.4" for 720p; read as credits)
//   - sdj-2.0       -> Seedance2.0        480p 0.4 / 720p 0.7 / 1080p 1.8 / 4k 4
//   - sdj-2.5       -> Seedance2.5        480p 0.7 / 720p 1.2 / 1080p 3 / 4k 7
//   - sdj-2.5-flash -> Seedance2.5-flash-M  480p 0.5 / 720p 0.7
//   - wan3.0-video        480p 0.3 / 720p 0.6 / 1080p 1.2
//   - wan3.0-video-prime  480p 0.6 / 720p 1.2 / 1080p 3
const (
	MaiTokenSeedance20FastModel  = "sdj-2.0-fast"
	MaiTokenSeedance20MiniModel  = "sdj-2.0-mini"
	MaiTokenSeedance20Model      = "sdj-2.0"
	MaiTokenSeedance25Model      = "sdj-2.5"
	MaiTokenSeedance25FlashModel = "sdj-2.5-flash"
	MaiTokenWan30VideoModel      = "wan3.0-video"
	MaiTokenWan30VideoPrimeModel = "wan3.0-video-prime"

	MaiTokenSeedance20FastPublicModel = "Seedance2.0-fast"
	MaiTokenSeedance20MiniPublicModel = "Seedance2.0-mini"
	MaiTokenSeedance20PublicModel     = "Seedance2.0"
	MaiTokenSeedance25PublicModel     = "Seedance2.5"
	// "Seedance2.5-flash" alone would clash (names are matched ignoring case) with the upstream
	// name the Fox platform answers to, and every name must be unique across the Seedance hub.
	MaiTokenSeedance25FlashPublicModel = "Seedance2.5-flash-M"
)

// maiTokenSeedanceRatios are the ratios the operator opened for the sdj models (the request's ratio is
// checked against them). The older sdtj model and the Wan models pass the ratio through unchecked.
var maiTokenSeedanceRatios = []string{"16:9", "4:3", "1:1", "3:4", "9:16"}

// maiTokenModelSpec is one model of the platform. The request normalizer, the v2 translation, the
// capabilities list and the price quote all read it, so they cannot disagree.
type maiTokenModelSpec struct {
	// Upstream is the id sent to the upstream; Public is the name clients see.
	Upstream string
	Public   string

	MinSeconds, MaxSeconds int
	// Resolutions are the accepted resolutions, lower case; DefaultResolution applies when the request names none.
	Resolutions       []string
	DefaultResolution string

	MaxImages, MaxVideos, MaxAudios int
	// MaxReferenceTotal caps images + videos + audios together.
	MaxReferenceTotal int
	// Ratios, when set, are the only accepted ratios; nil passes the ratio through unchecked.
	Ratios []string
	// FirstLastFrame is whether first_image / last_image are accepted.
	FirstLastFrame bool
}

func (spec maiTokenModelSpec) allowsResolution(resolution string) bool {
	for _, candidate := range spec.Resolutions {
		if candidate == resolution {
			return true
		}
	}
	return false
}

func (spec maiTokenModelSpec) allowsRatio(ratio string) bool {
	if len(spec.Ratios) == 0 {
		return true
	}
	for _, candidate := range spec.Ratios {
		if candidate == ratio {
			return true
		}
	}
	return false
}

// maiTokenModels lists the models the gateway offers, the older sdtj model first. Add a row, and a
// channel price, to make another upstream model callable.
var maiTokenModels = []maiTokenModelSpec{
	{
		Upstream: MaiTokenSeedanceModel, Public: MaiTokenSeedancePublicModel,
		MinSeconds: maiTokenMinDurationSeconds, MaxSeconds: maiTokenMaxDurationSeconds,
		Resolutions: []string{VideoBillingResolution480P}, DefaultResolution: VideoBillingResolution480P,
		MaxImages: maiTokenMaxReferenceImages, MaxVideos: maiTokenMaxReferenceVideos, MaxAudios: maiTokenMaxReferenceAudios,
		MaxReferenceTotal: maiTokenMaxReferences, FirstLastFrame: true,
	},
	{
		Upstream: MaiTokenSeedance20FastModel, Public: MaiTokenSeedance20FastPublicModel,
		MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "480p",
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, Ratios: maiTokenSeedanceRatios,
	},
	{
		Upstream: MaiTokenSeedance20MiniModel, Public: MaiTokenSeedance20MiniPublicModel,
		MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "480p",
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, Ratios: maiTokenSeedanceRatios,
	},
	{
		Upstream: MaiTokenSeedance20Model, Public: MaiTokenSeedance20PublicModel,
		MinSeconds: 5, MaxSeconds: 15,
		Resolutions: []string{"480p", "720p", "1080p", "4k"}, DefaultResolution: "480p",
		MaxImages: 9, MaxVideos: 3, MaxAudios: 3, Ratios: maiTokenSeedanceRatios,
	},
	// The operator gave no reference counts for the 2.5 models ("multiple"); they take the platform's
	// existing limits (30 images / 10 videos / 10 audios, 50 together).
	{
		Upstream: MaiTokenSeedance25Model, Public: MaiTokenSeedance25PublicModel,
		MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p", "1080p", "4k"}, DefaultResolution: "480p",
		MaxImages: maiTokenMaxReferenceImages, MaxVideos: maiTokenMaxReferenceVideos, MaxAudios: maiTokenMaxReferenceAudios,
		MaxReferenceTotal: maiTokenMaxReferences, Ratios: maiTokenSeedanceRatios,
	},
	{
		Upstream: MaiTokenSeedance25FlashModel, Public: MaiTokenSeedance25FlashPublicModel,
		MinSeconds: 5, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p"}, DefaultResolution: "480p",
		MaxImages: maiTokenMaxReferenceImages, MaxVideos: maiTokenMaxReferenceVideos, MaxAudios: maiTokenMaxReferenceAudios,
		MaxReferenceTotal: maiTokenMaxReferences, Ratios: maiTokenSeedanceRatios,
	},
	// Wan3: the operator gave neither a length nor reference limits; 2-30 seconds is the range of the
	// other Wan3 platforms and the references take the platform's existing limits. Billing is the
	// upstream's: reference video seconds plus output seconds, each rounded up, times the unit price.
	// The output is held at submission; the reference part is settled when the task completes
	// (usage.billing_seconds), the extra beyond the hold being taken from the balance.
	{
		Upstream: MaiTokenWan30VideoModel, Public: MaiTokenWan30VideoModel,
		MinSeconds: 2, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p", "1080p"}, DefaultResolution: "480p",
		MaxImages: maiTokenMaxReferenceImages, MaxVideos: maiTokenMaxReferenceVideos, MaxAudios: maiTokenMaxReferenceAudios,
		MaxReferenceTotal: maiTokenMaxReferences,
	},
	{
		Upstream: MaiTokenWan30VideoPrimeModel, Public: MaiTokenWan30VideoPrimeModel,
		MinSeconds: 2, MaxSeconds: 30,
		Resolutions: []string{"480p", "720p", "1080p"}, DefaultResolution: "480p",
		MaxImages: maiTokenMaxReferenceImages, MaxVideos: maiTokenMaxReferenceVideos, MaxAudios: maiTokenMaxReferenceAudios,
		MaxReferenceTotal: maiTokenMaxReferences,
	},
}

// maiTokenModelSpecFor finds a model by its public or upstream name. Matching is exact (after
// trimming), like the upstream's own.
func maiTokenModelSpecFor(model string) (maiTokenModelSpec, bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return maiTokenModelSpec{}, false
	}
	for _, spec := range maiTokenModels {
		if model == spec.Public || model == spec.Upstream {
			return spec, true
		}
	}
	return maiTokenModelSpec{}, false
}

// maiTokenModelNames lists the public names of every model of the table, in table order. Account
// model sync filters the upstream's list with the same table.
func maiTokenModelNames() []string {
	names := make([]string, 0, len(maiTokenModels))
	for _, spec := range maiTokenModels {
		names = append(names, spec.Public)
	}
	return names
}

// maiTokenAcceptedModelNames is every public name of the table, for error messages.
func maiTokenAcceptedModelNames() string {
	return strings.Join(maiTokenModelNames(), ", ")
}

// ppVideoMaiTokenPublicModel resolves either accepted name of a model to its public name.
func ppVideoMaiTokenPublicModel(model string) (string, bool) {
	spec, ok := maiTokenModelSpecFor(model)
	if !ok {
		return "", false
	}
	return spec.Public, true
}

// ppVideoMaiTokenModelAliases lists every name a model answers to, public name first.
func ppVideoMaiTokenModelAliases(model string) []string {
	spec, ok := maiTokenModelSpecFor(model)
	if !ok {
		return nil
	}
	if spec.Public == spec.Upstream {
		return []string{spec.Public}
	}
	return []string{spec.Public, spec.Upstream}
}

// ppVideoMaiTokenPublicModels maps a list of model names to the public names of
// the models that belong to this platform, without duplicates.
func ppVideoMaiTokenPublicModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		publicModel, ok := ppVideoMaiTokenPublicModel(model)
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

// ppVideoPricingModelAliases lists the alternative model names a channel price may
// have been configured under for platforms that publish a different name from the
// one their upstream request carries.
func ppVideoPricingModelAliases(platform string, model string) []string {
	switch platform {
	case PlatformCTMOSeedance:
		return ppVideoCTMOModelAliases(model)
	case PlatformGuangying:
		return ppVideoGuangyingModelAliases(model)
	case PlatformMaiTokenSeedance:
		return ppVideoMaiTokenModelAliases(model)
	case PlatformJijiuSeedance:
		return ppVideoJijiuModelAliases(model)
	case PlatformMiaowuSeedance:
		return ppVideoMiaowuModelAliases(model)
	case PlatformPaisioSeedance:
		return ppVideoPaisioModelAliases(model)
	case PlatformApophisSeedance:
		return ppVideoApophisModelAliases(model)
	case PlatformXSNSeedance:
		return ppVideoXSNModelAliases(model)
	case PlatformFengyueSeedance:
		return ppVideoFengyueModelAliases(model)
	case PlatformHongpeiSeedance:
		return ppVideoHongpeiModelAliases(model)
	case PlatformVshiSeedance:
		return ppVideoVshiModelAliases(model)
	case PlatformHuahuoSeedance:
		return ppVideoHuahuoModelAliases(model)
	case PlatformZexiSeedance:
		return ppVideoZexiModelAliases(model)
	case PlatformXMSeedance:
		return ppVideoXMModelAliases(model)
	case PlatformNaiwaSeedance:
		return ppVideoNaiwaModelAliases(model)
	case PlatformV6KSeedance:
		return ppVideoV6KModelAliases(model)
	case PlatformFoxSeedance:
		return ppVideoFoxModelAliases(model)
	case PlatformShuikuleSeedance:
		return ppVideoShuikuleModelAliases(model)
	case PlatformJYYSeedance:
		return ppVideoJYYModelAliases(model)
	case PlatformEvenSeedance:
		return ppVideoEvenModelAliases(model)
	case PlatformDramaSeedance:
		return ppVideoDramaModelAliases(model)
	default:
		return nil
	}
}

// PPVideoPublicModelName returns the public name of a video model for platforms that
// publish a different name from the one their upstream knows, and the input unchanged
// for every other platform. Group settings saved under an upstream name use it to keep
// matching after a model is renamed.
func PPVideoPublicModelName(platform string, model string) string {
	if platform == PlatformCTMOSeedance {
		if publicModel, ok := ppVideoCTMOPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformMaiTokenSeedance {
		if publicModel, ok := ppVideoMaiTokenPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformJijiuSeedance {
		if publicModel, ok := ppVideoJijiuPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformMiaowuSeedance {
		if publicModel, ok := ppVideoMiaowuPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformPaisioSeedance {
		if publicModel, ok := ppVideoPaisioPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformApophisSeedance {
		if publicModel, ok := ppVideoApophisPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformXSNSeedance {
		if publicModel, ok := ppVideoXSNPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformFengyueSeedance {
		if publicModel, ok := ppVideoFengyuePublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformHongpeiSeedance {
		if publicModel, ok := ppVideoHongpeiPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformVshiSeedance {
		if publicModel, ok := ppVideoVshiPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformHuahuoSeedance {
		if publicModel, ok := ppVideoHuahuoPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformZexiSeedance {
		if publicModel, ok := ppVideoZexiPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformXMSeedance {
		if publicModel, ok := ppVideoXMPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformNaiwaSeedance {
		if publicModel, ok := ppVideoNaiwaPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformV6KSeedance {
		if publicModel, ok := ppVideoV6KPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformFoxSeedance {
		if publicModel, ok := ppVideoFoxPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformShuikuleSeedance {
		if publicModel, ok := ppVideoShuikulePublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformJYYSeedance {
		if publicModel, ok := ppVideoJYYPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformEvenSeedance {
		if publicModel, ok := ppVideoEvenPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformDramaSeedance {
		if publicModel, ok := ppVideoDramaPublicModel(model); ok {
			return publicModel
		}
	}
	if platform == PlatformSeedanceHub {
		// Group model lists saved under a platform's own name keep matching in the hub group.
		if line, ok := SeedanceHubLineByName(model); ok {
			return line.Name
		}
	}
	return model
}
