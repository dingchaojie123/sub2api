package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPPVideoReferenceAssetsFromRequest_UnifiedAssets(t *testing.T) {
	assets := PPVideoReferenceAssetsFromRequest([]byte(`{
		"model":"seedance-2.5-flash",
		"prompt":"@hero walks",
		"assets":[
			{"type":"image","name":"hero","role":"first_frame","url":"https://cdn.example.com/hero.png"},
			{"type":"video","url":"https://cdn.example.com/ref.mp4"},
			{"type":"audio","url":"https://cdn.example.com/bgm.mp3"},
			{"type":"image","url":"data:image/png;base64,AAAA"},
			{"type":"image","url":"https://cdn.example.com/hero.png"}
		]
	}`))

	require.Equal(t, []PPVideoReferenceAsset{
		{Type: "image", Role: "first_frame", Name: "hero", URL: "https://cdn.example.com/hero.png"},
		{Type: "video", URL: "https://cdn.example.com/ref.mp4"},
		{Type: "audio", URL: "https://cdn.example.com/bgm.mp3"},
	}, assets, "data: links and duplicate urls are skipped")
}

func TestPPVideoReferenceAssetsFromRequest_ContentArrayAndFlatFields(t *testing.T) {
	assets := PPVideoReferenceAssetsFromRequest([]byte(`{
		"content":[
			{"type":"text","text":"hello"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example.com/a.png"}},
			{"type":"video_url","video_url":{"url":"https://cdn.example.com/b.mp4"}},
			{"type":"audio_url","audio_url":"https://cdn.example.com/c.mp3"}
		],
		"image":"https://cdn.example.com/d.png",
		"images":["https://cdn.example.com/e.png",{"url":"https://cdn.example.com/f.png"}],
		"last_frame":"https://cdn.example.com/g.png"
	}`))

	urls := make([]string, 0, len(assets))
	for _, asset := range assets {
		urls = append(urls, asset.URL)
	}
	require.Equal(t, []string{
		"https://cdn.example.com/a.png",
		"https://cdn.example.com/b.mp4",
		"https://cdn.example.com/c.mp3",
		"https://cdn.example.com/d.png",
		"https://cdn.example.com/g.png",
		"https://cdn.example.com/e.png",
		"https://cdn.example.com/f.png",
	}, urls)
	require.Equal(t, "reference_image", assets[0].Role)
	require.Equal(t, "video", assets[1].Type)
	require.Equal(t, "audio", assets[2].Type)
	require.Equal(t, "last_frame", assets[4].Role)
}

func TestPPVideoReferenceAssetsFromRequest_RejectsUnsafeAndEmpty(t *testing.T) {
	require.Nil(t, PPVideoReferenceAssetsFromRequest(nil))
	require.Nil(t, PPVideoReferenceAssetsFromRequest([]byte(`not json`)))
	require.Nil(t, PPVideoReferenceAssetsFromRequest([]byte(`{"prompt":"text only"}`)))
	require.Nil(t, PPVideoReferenceAssetsFromRequest([]byte(`{"image":"javascript:alert(1)","images":["ftp://x/y.png","/relative.png","https:///nohost.png"]}`)))
}

func TestPPVideoReferenceAssetsFromRequest_CapsCount(t *testing.T) {
	items := ""
	for i := 0; i < PPVideoReferenceAssetsMax+10; i++ {
		if i > 0 {
			items += ","
		}
		items += `{"type":"image","url":"https://cdn.example.com/` + string(rune('a'+i%26)) + string(rune('a'+i/26)) + `.png"}`
	}
	assets := PPVideoReferenceAssetsFromRequest([]byte(`{"assets":[` + items + `]}`))
	require.Len(t, assets, PPVideoReferenceAssetsMax)
}

func TestPPVideoReferenceAssets_MarshalParseRoundTrip(t *testing.T) {
	require.Equal(t, "", MarshalPPVideoReferenceAssets(nil))
	require.Nil(t, ParsePPVideoReferenceAssets(""))
	require.Nil(t, ParsePPVideoReferenceAssets("{broken"))

	in := []PPVideoReferenceAsset{{Type: "image", Role: "first_frame", Name: "hero", URL: "https://cdn.example.com/a.png"}}
	require.Equal(t, in, ParsePPVideoReferenceAssets(MarshalPPVideoReferenceAssets(in)))
}
