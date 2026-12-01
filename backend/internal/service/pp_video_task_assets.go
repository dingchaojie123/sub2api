package service

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/tidwall/gjson"
)

// 管理端「客户视频任务」详情里展示的参考素材（图片 / 视频 / 音频）。
//
// 提交任务时从用户请求体里提取素材链接并写入任务记录，仅用于展示：
//   - 只记录 http(s) 链接；data: 内联内容体积不可控，不入库；
//   - 不保存、不转存素材本身，展示时由浏览器直接加载原链接（链接过期则显示加载失败）。

const (
	// PPVideoReferenceAssetsMax 是单个任务最多记录的素材条数。
	PPVideoReferenceAssetsMax = 30
	// ppVideoReferenceAssetURLMaxLen 是单条素材链接的长度上限，超长（多为带签名的内联内容）直接忽略。
	ppVideoReferenceAssetURLMaxLen = 2048
	ppVideoReferenceAssetFieldMax  = 120
)

// PPVideoReferenceAsset 是一条参考素材。
type PPVideoReferenceAsset struct {
	// Type 是 image / video / audio。
	Type string `json:"type"`
	// Role 是素材用途，如 first_frame / last_frame / reference；上游未声明时为空。
	Role string `json:"role,omitempty"`
	// Name 是用户给素材起的名字（统一视频接口 v2 的 assets[].name，提示词里用 @名字 引用）。
	Name string `json:"name,omitempty"`
	URL  string `json:"url"`
}

// flat request fields that carry an image link (string or {url}) or a list of them.
var ppVideoReferenceImagePaths = []struct {
	path string
	role string
}{
	{"image", ""},
	{"image_url", ""},
	{"img_url", ""},
	{"first_frame", "first_frame"},
	{"first_frame_url", "first_frame"},
	{"first_frame_image", "first_frame"},
	{"last_frame", "last_frame"},
	{"last_frame_url", "last_frame"},
	{"last_frame_image", "last_frame"},
	{"image_tail", "last_frame"},
	{"input.image", ""},
	{"input.image_url", ""},
	{"input.img_url", ""},
	{"input.first_frame_url", "first_frame"},
	{"input.last_frame_url", "last_frame"},
	{"images", ""},
	{"image_urls", ""},
	{"reference_images", "reference"},
	{"input.images", ""},
	{"input.image_urls", ""},
}

// PPVideoReferenceAssetsFromRequest 从用户提交的视频生成请求体里提取参考素材链接。
//
// 兼容三类请求：统一视频接口 v2 的 assets 数组；Seedance 风格的 content 数组
// （image_url / video_url / audio_url）；以及平铺的 image / first_frame / images 等字段。
// 结果按出现顺序去重，最多 PPVideoReferenceAssetsMax 条。
func PPVideoReferenceAssetsFromRequest(body []byte) []PPVideoReferenceAsset {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return nil
	}
	collector := &ppVideoAssetCollector{seen: map[string]struct{}{}}

	if assets := gjson.GetBytes(body, "assets"); assets.IsArray() {
		assets.ForEach(func(_, item gjson.Result) bool {
			assetType := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
			collector.add(assetType, item.Get("role").String(), item.Get("name").String(), item.Get("url").String())
			return !collector.full()
		})
	}

	if content := gjson.GetBytes(body, "content"); content.IsArray() {
		content.ForEach(func(_, item gjson.Result) bool {
			itemType := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
			var assetType string
			switch itemType {
			case "image_url", "image":
				assetType = "image"
			case "video_url", "video":
				assetType = "video"
			case "audio_url", "audio":
				assetType = "audio"
			default:
				return true
			}
			link := ppVideoAssetLink(item.Get(itemType))
			if link == "" {
				link = ppVideoAssetLink(item.Get("url"))
			}
			collector.add(assetType, item.Get("role").String(), "", link)
			return !collector.full()
		})
	}

	for _, field := range ppVideoReferenceImagePaths {
		if collector.full() {
			break
		}
		value := gjson.GetBytes(body, field.path)
		if !value.Exists() {
			continue
		}
		if value.IsArray() {
			value.ForEach(func(_, item gjson.Result) bool {
				collector.add("image", field.role, "", ppVideoAssetLink(item))
				return !collector.full()
			})
			continue
		}
		collector.add("image", field.role, "", ppVideoAssetLink(value))
	}

	if len(collector.items) == 0 {
		return nil
	}
	return collector.items
}

// ppVideoAssetLink 取出素材链接：值本身是字符串，或是带 url 字段的对象。
func ppVideoAssetLink(value gjson.Result) string {
	switch {
	case value.Type == gjson.String:
		return value.String()
	case value.IsObject():
		return value.Get("url").String()
	default:
		return ""
	}
}

type ppVideoAssetCollector struct {
	items []PPVideoReferenceAsset
	seen  map[string]struct{}
}

func (c *ppVideoAssetCollector) full() bool {
	return len(c.items) >= PPVideoReferenceAssetsMax
}

func (c *ppVideoAssetCollector) add(assetType, role, name, rawURL string) {
	if c.full() {
		return
	}
	link, ok := sanitizePPVideoAssetURL(rawURL)
	if !ok {
		return
	}
	if _, dup := c.seen[link]; dup {
		return
	}
	switch assetType {
	case "image", "video", "audio":
	default:
		assetType = "image"
	}
	c.seen[link] = struct{}{}
	c.items = append(c.items, PPVideoReferenceAsset{
		Type: assetType,
		Role: sanitizePPVideoAssetField(role),
		Name: sanitizePPVideoAssetField(name),
		URL:  link,
	})
}

// sanitizePPVideoAssetURL 只放行带主机名的 http(s) 链接。
func sanitizePPVideoAssetURL(raw string) (string, bool) {
	raw = strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	if raw == "" || len(raw) > ppVideoReferenceAssetURLMaxLen || strings.ContainsAny(raw, "\x00\r\n") {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return "", false
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme != "http" && scheme != "https" {
		return "", false
	}
	return raw, true
}

func sanitizePPVideoAssetField(value string) string {
	value = strings.TrimSpace(strings.ToValidUTF8(value, ""))
	value = strings.ReplaceAll(value, "\x00", "")
	runes := []rune(value)
	if len(runes) > ppVideoReferenceAssetFieldMax {
		runes = runes[:ppVideoReferenceAssetFieldMax]
	}
	return string(runes)
}

// MarshalPPVideoReferenceAssets 把素材序列化为入库的 JSON 文本；没有素材时返回空串。
func MarshalPPVideoReferenceAssets(assets []PPVideoReferenceAsset) string {
	if len(assets) == 0 {
		return ""
	}
	raw, err := json.Marshal(assets)
	if err != nil {
		return ""
	}
	return string(raw)
}

// ParsePPVideoReferenceAssets 解析库里的 JSON 文本；空串或损坏的内容返回 nil（不影响详情其余部分）。
func ParsePPVideoReferenceAssets(raw string) []PPVideoReferenceAsset {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var assets []PPVideoReferenceAsset
	if err := json.Unmarshal([]byte(raw), &assets); err != nil {
		return nil
	}
	out := make([]PPVideoReferenceAsset, 0, len(assets))
	for _, asset := range assets {
		// 入库时已校验过；读出来再把一道关，避免库里被写入非 http(s) 链接后被前端当成可加载地址。
		link, ok := sanitizePPVideoAssetURL(asset.URL)
		if !ok {
			continue
		}
		asset.URL = link
		out = append(out, asset)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// PPVideoTaskAssetRepository 是记录参考素材需要的可选仓储能力，单独成接口以免扩大既有接口。
type PPVideoTaskAssetRepository interface {
	SetPPVideoTaskReferenceAssets(ctx context.Context, localTaskID, assetsJSON string) error
}

// RecordPPVideoTaskReferenceAssets 记录任务的参考素材链接。仅用于展示，任何错误都不应影响任务提交。
func (s *OpenAIGatewayService) RecordPPVideoTaskReferenceAssets(ctx context.Context, localTaskID string, requestBody []byte) error {
	assetsJSON := MarshalPPVideoReferenceAssets(PPVideoReferenceAssetsFromRequest(requestBody))
	if assetsJSON == "" || strings.TrimSpace(localTaskID) == "" {
		return nil
	}
	if s == nil || s.usageBillingRepo == nil {
		return ErrPPVideoTaskRepositoryMissing
	}
	repo, ok := s.usageBillingRepo.(PPVideoTaskAssetRepository)
	if !ok || repo == nil {
		return ErrPPVideoTaskRepositoryMissing
	}
	return repo.SetPPVideoTaskReferenceAssets(ctx, localTaskID, assetsJSON)
}
