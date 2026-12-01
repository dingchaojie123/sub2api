import { describe, expect, it } from 'vitest'
import {
  AUDIO_ACCOUNT_PLATFORMS,
  PROVIDER_PLATFORMS,
  VIDEO_ACCOUNT_PLATFORMS,
  getPlatformMetadata,
  getVideoAccountPlatformMetadata,
  isProviderPlatform,
  isVideoAccountPlatform
} from '../platforms'

describe('provider platform metadata', () => {
  it('defines the independent OpenAI-compatible provider platforms', () => {
    expect(PROVIDER_PLATFORMS).toEqual(['doubao', 'qwen', 'kimi', 'deepseek', 'midjourney'])

    for (const platform of PROVIDER_PLATFORMS) {
      const metadata = getPlatformMetadata(platform)

      expect(metadata.label).toBeTruthy()
      expect(metadata.defaultBaseUrl).toMatch(/^https:\/\//)
      expect(metadata.accountType).toBe('apikey')
      expect(metadata.modelPlatform).toBeTruthy()
      expect(isProviderPlatform(platform)).toBe(true)
    }
  })
})

describe('video account platform metadata', () => {
  it('defines video platforms with PP API defaults and Bearer auth', () => {
    expect(VIDEO_ACCOUNT_PLATFORMS).toEqual([
      '88api-video',
      'kling',
      'happyhourse',
      'seedance',
      'ctmo-seedance',
	  'xingapi-seedance',
	  'jijiu-seedance',
	  'miaowu-seedance',
	  'paisio-seedance',
	  'apophis-seedance',
	  'xsn-seedance',
	  'fengyue-seedance',
	  'hongpei-seedance',
	  'vshi-seedance',
	  'huahuo-seedance',
	  'zexi-seedance',
	  'xm-seedance',
	  'naiwa-seedance',
	  'v6k-seedance',
	  'fox-seedance',
	  'shuikule-seedance',
	  'jyy-seedance',
	  'even-seedance',
	  'drama-seedance',
	  'mai-token-seedance',
      'guangying',
      'opone',
      'bytedance',
      'wan3',
      'kyy-wan',
      'minimax-h3',
      'minimax-h3-compshare',
      'pixverse-v6',
      'grok-imagine-video',
      'kuaishou'
    ])

    for (const platform of VIDEO_ACCOUNT_PLATFORMS) {
      const metadata = getVideoAccountPlatformMetadata(platform)

      const expectedBaseUrl = platform === '88api-video' ? 'https://88api.ai/v1' : platform === 'kyy-wan' ? 'https://zcbservice.aizfw.cn/kyyReactApiServer' : platform === 'ctmo-seedance' ? 'https://video.ctmoai.com' : platform === 'xingapi-seedance' ? 'https://xingapi.top/v1' : platform === 'jijiu-seedance' ? 'https://newapi.jijiucanvas.com' : platform === 'miaowu-seedance' ? 'https://api.miaowuai.store/v1' : platform === 'paisio-seedance' ? 'https://api.paisio.online' : platform === 'apophis-seedance' ? 'https://www.apophiscode.com' : platform === 'xsn-seedance' ? 'https://xsn686.cn' : platform === 'fengyue-seedance' ? 'https://api.nldw.online' : platform === 'hongpei-seedance' ? 'https://api.hongpei.click' : platform === 'vshi-seedance' ? 'https://api.vshiai.com' : platform === 'huahuo-seedance' ? 'https://huahuo.ccwu.cc' : platform === 'zexi-seedance' ? 'https://zexitongxue.com' : platform === 'xm-seedance' ? 'https://ai.987xm.com' : platform === 'naiwa-seedance' ? 'https://api.nailongapi.cc' : platform === 'v6k-seedance' ? 'https://www.v6k.top' : platform === 'fox-seedance' ? 'https://newapi.foxfoxiiix.xyz' : platform === 'shuikule-seedance' ? 'https://shuikule.top' : platform === 'jyy-seedance' ? 'https://shu89.com' : platform === 'even-seedance' ? 'https://newapi.nskeven.uk' : platform === 'drama-seedance' ? 'https://drama.dafeiyangapi.top' : platform === 'mai-token-seedance' ? 'https://api.mai-token.com' : platform === 'guangying' ? 'https://api.guangying.store' : platform === 'opone' ? 'https://api.opone.cc' : platform === 'minimax-h3-compshare' ? 'https://cp.compshare.cn' :
        platform === 'bytedance' ||
        platform === 'wan3' ||
        platform === 'minimax-h3' ||
        platform === 'pixverse-v6' ||
        platform === 'grok-imagine-video' ||
        platform === 'kuaishou'
          ? 'https://api.modelverse.cn/v1'
          : 'https://app.ppapi.ai/v1'

      expect(metadata.defaultBaseUrl).toBe(expectedBaseUrl)
      expect(metadata.baseUrlPlaceholder).toBe(expectedBaseUrl)
      expect(metadata.authScheme).toBe('bearer')
      expect(metadata.accountType).toBe('apikey')
      expect(isVideoAccountPlatform(platform)).toBe(true)
    }
  })

  it('keeps Mai Token Seedance isolated from other Seedance providers', () => {
    expect(getVideoAccountPlatformMetadata('mai-token-seedance')).toMatchObject({
      id: 'mai-token-seedance',
      label: 'Mai Token Seedance',
      defaultBaseUrl: 'https://api.mai-token.com',
      accountType: 'apikey',
      authScheme: 'bearer'
    })
    expect(VIDEO_ACCOUNT_PLATFORMS.filter(platform => platform === 'mai-token-seedance')).toHaveLength(1)
  })
})

describe('audio account platform metadata', () => {
  it('defines audio platforms with ModelVerse defaults and Bearer auth', () => {
    expect(AUDIO_ACCOUNT_PLATFORMS).toEqual(['minimax-speech', 'qwen-tts'])
  })
})
