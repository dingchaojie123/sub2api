import { describe, expect, it, vi } from 'vitest'

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn()
}))

import {
  BYTEDANCE_FIXED_MODELS,
  MINIMAX_HAILUO_23_FIXED_MODEL,
  MINIMAX_H3_FIXED_MODEL,
  PIXVERSE_V6_FIXED_MODEL,
  GROK_IMAGINE_VIDEO_FIXED_MODEL,
  GUANGYING_MODEL_MAPPINGS,
  KUAISHOU_FIXED_MODEL,
  WAN3_FIXED_MODELS,
  buildModelMappingObject,
  getModelsByPlatform,
  getPresetMappingsByPlatform,
  splitModelMappingObject
} from '../useModelWhitelist'

describe('useModelWhitelist', () => {
  it('openai 模型列表包含 GPT-5.4 官方快照', () => {
    const models = getModelsByPlatform('openai')

    expect(models).toContain('gpt-5.4')
    expect(models).toContain('gpt-5.4-mini')
    expect(models).toContain('gpt-5.4-2026-03-05')
    expect(models).toContain('codex-auto-review')
    expect(models).toContain('gpt-5.6')
    expect(models).toContain('gpt-6-astra')
    expect(models).toContain('gpt-6-luna')
    expect(models).toContain('gpt-6-sol')
    expect(models).toContain('gpt-6.1-sol')
  })

  it('jimeng 模型列表固定为当前默认 Seedance 模型', () => {
    expect(getModelsByPlatform('jimeng')).toEqual(['by-seedance2.0-933'])
    expect(getModelsByPlatform('jimeng')).not.toEqual(getModelsByPlatform('openai'))
  })

  it('provider platforms resolve to their existing model families', () => {
    expect(getModelsByPlatform('doubao')).toContain('doubao-pro-256k')
    expect(getModelsByPlatform('qwen')).toContain('qwen-plus')
    expect(getModelsByPlatform('kimi')).toContain('moonshot-v1-128k')
    expect(getModelsByPlatform('deepseek')).toContain('deepseek-reasoner')
  })

  it('video platforms expose fixed models where known and keep pending integrations empty', () => {
    for (const platform of [
      'kling',
      'happyhourse',
	  'seedance',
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
	  'drama-seedance'
    ]) {
      expect(getModelsByPlatform(platform)).toEqual([])
      expect(getPresetMappingsByPlatform(platform)).toEqual([])
    }

    expect(getModelsByPlatform('bytedance')).toEqual(BYTEDANCE_FIXED_MODELS)
    expect(getPresetMappingsByPlatform('bytedance')).toEqual([
      ...BYTEDANCE_FIXED_MODELS.map(model => expect.objectContaining({ from: model, to: model }))
    ])
    // The kyy-wan platform offers its one model and no preset mapping.
    expect(getModelsByPlatform('kyy-wan')).toEqual(['wan3.0-video-c3'])
    expect(getPresetMappingsByPlatform('kyy-wan')).toEqual([])
    expect(getModelsByPlatform('wan3')).toEqual(WAN3_FIXED_MODELS)
    expect(getPresetMappingsByPlatform('wan3')).toEqual(
      WAN3_FIXED_MODELS.map(model => expect.objectContaining({ from: model, to: model }))
    )
    expect(getModelsByPlatform('minimax-h3')).toEqual([
      MINIMAX_H3_FIXED_MODEL,
      MINIMAX_HAILUO_23_FIXED_MODEL
    ])
    expect(getPresetMappingsByPlatform('minimax-h3')).toEqual([
      expect.objectContaining({
        from: MINIMAX_H3_FIXED_MODEL,
        to: MINIMAX_H3_FIXED_MODEL
      }),
      expect.objectContaining({
        from: MINIMAX_HAILUO_23_FIXED_MODEL,
        to: MINIMAX_HAILUO_23_FIXED_MODEL
      })
    ])
    expect(getModelsByPlatform('pixverse-v6')).toEqual([PIXVERSE_V6_FIXED_MODEL])
    expect(getPresetMappingsByPlatform('pixverse-v6')).toEqual([
      expect.objectContaining({
        from: PIXVERSE_V6_FIXED_MODEL,
        to: PIXVERSE_V6_FIXED_MODEL
      })
    ])
    expect(getModelsByPlatform('grok-imagine-video')).toEqual([GROK_IMAGINE_VIDEO_FIXED_MODEL])
    expect(getPresetMappingsByPlatform('grok-imagine-video')).toEqual([
      expect.objectContaining({
        from: GROK_IMAGINE_VIDEO_FIXED_MODEL,
        to: GROK_IMAGINE_VIDEO_FIXED_MODEL
      })
    ])
    expect(getModelsByPlatform('kuaishou')).toEqual([KUAISHOU_FIXED_MODEL])
    expect(getPresetMappingsByPlatform('kuaishou')).toEqual([
      expect.objectContaining({
        from: KUAISHOU_FIXED_MODEL,
        to: KUAISHOU_FIXED_MODEL
      })
    ])
    expect(getModelsByPlatform('guangying')).toEqual(
      GUANGYING_MODEL_MAPPINGS.map(mapping => mapping.from)
    )
    expect(GUANGYING_MODEL_MAPPINGS.slice(0, 7)).toEqual([
      { from: 'Seedance 2.5-全参720P', to: 'gy-model-31' },
      { from: '特惠-Seedance 2.5-超分掺水版', to: 'gy-model-39' },
      { from: '特价-Seedance 2.5-图文', to: 'gy-model-35' },
      { from: 'Seedance 2.5-全参1080超分', to: 'gy-model-40' },
      { from: '限时限量-Seedance 2.5 满参', to: 'gy-model-50' },
      { from: 'Seedance 2.5-无视频', to: 'gy-model-58' },
      { from: '限时限量-Seedance 2.5 满参-备选', to: 'gy-model-59' }
    ])
    expect(getPresetMappingsByPlatform('guangying')).toEqual(
      GUANGYING_MODEL_MAPPINGS.map(mapping => expect.objectContaining(mapping))
    )
  })

  it('Mai Token lists its older model, the five Seedance models (under Seedance names) and the two Wan models', () => {
    expect(getModelsByPlatform('mai-token-seedance')).toEqual([
      'Seedance2.5-480全参',
      'Seedance2.0-fast',
      'Seedance2.0-mini',
      'Seedance2.0',
      'Seedance2.5',
      'Seedance2.5-flash-M',
      'wan3.0-video',
      'wan3.0-video-prime'
    ])
    expect(getPresetMappingsByPlatform('mai-token-seedance')).toEqual([
      expect.objectContaining({ from: 'Seedance2.5-480全参', to: 'sdtj-2.5-480p' }),
      expect.objectContaining({ from: 'Seedance2.0-fast', to: 'sdj-2.0-fast' }),
      expect.objectContaining({ from: 'Seedance2.0-mini', to: 'sdj-2.0-mini' }),
      expect.objectContaining({ from: 'Seedance2.0', to: 'sdj-2.0' }),
      expect.objectContaining({ from: 'Seedance2.5', to: 'sdj-2.5' }),
      expect.objectContaining({ from: 'Seedance2.5-flash-M', to: 'sdj-2.5-flash' }),
      expect.objectContaining({ from: 'wan3.0-video', to: 'wan3.0-video' }),
      expect.objectContaining({ from: 'wan3.0-video-prime', to: 'wan3.0-video-prime' })
    ])
    // No client-facing name carries the upstream "sdj" id.
    expect(getModelsByPlatform('mai-token-seedance').some(name => name.toLowerCase().startsWith('sdj'))).toBe(false)
  })

	it('MiniMax Speech uses upstream model synchronization instead of a local preset', () => {
		expect(getModelsByPlatform('minimax-speech')).toEqual([])
	})

	it('Qwen TTS uses upstream model synchronization instead of a local preset', () => {
		expect(getModelsByPlatform('qwen-tts')).toEqual([])
	})

  it('openai 模型列表不再暴露已下线的 ChatGPT 登录 Codex 模型', () => {
    const models = getModelsByPlatform('openai')

    expect(models).not.toContain('gpt-5')
    expect(models).not.toContain('gpt-5.1')
    expect(models).not.toContain('gpt-5.1-codex')
    expect(models).not.toContain('gpt-5.1-codex-max')
    expect(models).not.toContain('gpt-5.1-codex-mini')
    expect(models).not.toContain('gpt-5.2-codex')
  })

  it('antigravity 模型列表包含图片模型兼容项', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models).toContain('gemini-2.5-flash-image')
    expect(models).toContain('gemini-3.1-flash-image')
    expect(models).toContain('gemini-3-pro-image')
  })

  it('Claude 模型列表包含新发布的 Claude 模型', () => {
    expect(getModelsByPlatform('claude')).toContain('claude-fable-5')
    expect(getModelsByPlatform('antigravity')).toContain('claude-fable-5')
    expect(getModelsByPlatform('claude')).toContain('claude-opus-4-8')
    expect(getModelsByPlatform('antigravity')).toContain('claude-opus-4-8')
  })

  it('xAI 模型列表包含 Grok 4.5 官方模型和别名', () => {
    const models = getModelsByPlatform('grok')

    expect(models).toContain('grok-4.5')
    expect(models).toContain('grok-4.5-latest')
    expect(models).toContain('grok-build-latest')
  })

  it('combined 模式支持 Grok 4.5 官方别名映射', () => {
    const mapping = buildModelMappingObject(
      'combined',
      ['grok-4.5'],
      [
        { from: 'grok-latest', to: 'grok-4.5' },
        { from: 'grok-4.5-latest', to: 'grok-4.5' },
        { from: 'grok-build-latest', to: 'grok-4.5' }
      ]
    )

    expect(mapping).toEqual({
      'grok-4.5': 'grok-4.5',
      'grok-latest': 'grok-4.5',
      'grok-4.5-latest': 'grok-4.5',
      'grok-build-latest': 'grok-4.5'
    })
  })

  it('grok 模型列表包含 Composer 默认项和兼容别名', () => {
    const models = getModelsByPlatform('grok')

    expect(models).toContain('grok-composer-2.5-fast')
    expect(models).toContain('grok-composer')
    expect(models).toContain('composer-2.5')
  })

  it('gemini 模型列表包含原生生图模型', () => {
    const models = getModelsByPlatform('gemini')

    expect(models).toContain('gemini-2.5-flash-image')
    expect(models).toContain('gemini-3.1-flash-image')
    expect(models.indexOf('gemini-3.1-flash-image')).toBeLessThan(models.indexOf('gemini-2.0-flash'))
    expect(models.indexOf('gemini-2.5-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash'))
  })

  it('antigravity 模型列表会把新的 Gemini 图片模型排在前面', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models.indexOf('gemini-3.1-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash'))
    expect(models.indexOf('gemini-2.5-flash-image')).toBeLessThan(models.indexOf('gemini-2.5-flash-lite'))
  })

  it('antigravity 模型列表包含 Gemini 3.1 Pro 通用别名', () => {
    const models = getModelsByPlatform('antigravity')

    expect(models).toContain('gemini-3.1-pro')
  })

  it('whitelist 模式会忽略通配符条目', () => {
    const mapping = buildModelMappingObject('whitelist', ['claude-*', 'gemini-3.1-flash-image'], [])
    expect(mapping).toEqual({
      'gemini-3.1-flash-image': 'gemini-3.1-flash-image'
    })
  })

  it('whitelist 模式会保留 GPT-5.4 官方快照的精确映射', () => {
    const mapping = buildModelMappingObject('whitelist', ['gpt-5.4-2026-03-05'], [])

    expect(mapping).toEqual({
      'gpt-5.4-2026-03-05': 'gpt-5.4-2026-03-05'
    })
  })

  it('whitelist keeps GPT-5.4 mini exact mappings', () => {
    const mapping = buildModelMappingObject('whitelist', ['gpt-5.4-mini'], [])

    expect(mapping).toEqual({
      'gpt-5.4-mini': 'gpt-5.4-mini'
    })
  })

  it('combined 模式会同时保留白名单身份映射和模型映射', () => {
    const mapping = buildModelMappingObject(
      'combined',
      ['gpt-5.4', 'claude-*'],
      [
        { from: 'gpt-latest', to: 'gpt-5.4' },
        { from: 'gpt-5.4', to: 'gpt-5.4-mini' }
      ]
    )

    expect(mapping).toEqual({
      'gpt-5.4': 'gpt-5.4-mini',
      'gpt-latest': 'gpt-5.4'
    })
  })

  it('splitModelMappingObject 会把身份映射还原成白名单，其余保留为映射', () => {
    const parsed = splitModelMappingObject({
      'gpt-5.4': 'gpt-5.4',
      'gpt-latest': 'gpt-5.4',
      ' ': 'gpt-empty',
      broken: 123
    })

    expect(parsed).toEqual({
      allowedModels: ['gpt-5.4'],
      modelMappings: [{ from: 'gpt-latest', to: 'gpt-5.4' }]
    })
  })
})
