import { describe, expect, it } from 'vitest'
import {
  billingModesForPlatform,
  validateIntervals,
  type IntervalFormEntry,
} from '../types'

function makeInterval(over: Partial<IntervalFormEntry>): IntervalFormEntry {
  return {
    min_tokens: 0,
    max_tokens: null,
    tier_label: '',
    input_price: null,
    output_price: null,
    cache_write_price: null,
    cache_read_price: null,
    per_request_price: null,
    sort_order: 0,
    ...over,
  }
}

function t(key: string, params?: Record<string, unknown>): string {
  return `${key}${params ? ` ${JSON.stringify(params)}` : ''}`
}

describe('validateIntervals', () => {
  describe('token mode', () => {
    it('rejects unbounded interval that is not last', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ min_tokens: 0, max_tokens: null, input_price: 1, output_price: 1 }),
        makeInterval({ min_tokens: 200000, max_tokens: 500000, input_price: 2, output_price: 2 }),
      ]
      expect(validateIntervals(intervals, 'token', t)).toContain('unboundedLast')
    })

    it('accepts unbounded interval at the end', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ min_tokens: 0, max_tokens: 200000, input_price: 1, output_price: 1 }),
        makeInterval({ min_tokens: 200000, max_tokens: null, input_price: 2, output_price: 2 }),
      ]
      expect(validateIntervals(intervals, 'token', t)).toBeNull()
    })

    it('rejects overlapping intervals', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ min_tokens: 0, max_tokens: 250000, input_price: 1, output_price: 1 }),
        makeInterval({ min_tokens: 200000, max_tokens: 500000, input_price: 2, output_price: 2 }),
      ]
      expect(validateIntervals(intervals, 'token', t)).toContain('overlap')
    })

    it('rejects unbounded interval in token mode', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ min_tokens: 0, max_tokens: null, input_price: 1, output_price: 1 }),
        makeInterval({ min_tokens: 100, max_tokens: 200, input_price: 2, output_price: 2 }),
      ]
      expect(validateIntervals(intervals, 'token', t)).toContain('unboundedLast')
    })
  })

  describe('image / per_request mode', () => {
    it('allows multiple unbounded tiers identified by label', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ tier_label: '1K', per_request_price: 0.04 }),
        makeInterval({ tier_label: '2K', per_request_price: 0.06 }),
        makeInterval({ tier_label: '4K', per_request_price: 0.08 }),
      ]
      expect(validateIntervals(intervals, 'image', t)).toBeNull()
      expect(validateIntervals(intervals, 'per_request', t)).toBeNull()
    })

    it('still rejects negative prices', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ tier_label: '1K', per_request_price: -1 }),
      ]
      expect(validateIntervals(intervals, 'image', t)).toContain('negativePrice')
    })

    it('still rejects max <= min on a single tier', () => {
      const intervals: IntervalFormEntry[] = [
        makeInterval({ tier_label: '1K', min_tokens: 100, max_tokens: 50, per_request_price: 0.04 }),
      ]
      expect(validateIntervals(intervals, 'image', t)).toContain('maxGreaterThanMin')
    })
  })
})

describe('billingModesForPlatform', () => {
  it('offers per-second model pricing for 88API', () => {
    expect(billingModesForPlatform('88api-video')).toEqual(['video'])
    expect(validateIntervals([
      makeInterval({ tier_label: '768p', per_request_price: 0.1 }),
      makeInterval({ tier_label: '4k', per_request_price: 0.5 }),
    ], 'video', t)).toBeNull()
  })
  it('offers only per-request and per-second pricing for CTMO Seedance', () => {
    expect(billingModesForPlatform('ctmo-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('xingapi-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('jijiu-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('miaowu-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('paisio-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('apophis-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('xsn-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('fengyue-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('hongpei-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('vshi-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('huahuo-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('zexi-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('xm-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('naiwa-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('v6k-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('fox-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('shuikule-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('jyy-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('even-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('drama-seedance')).toEqual(['per_request', 'video'])
	expect(billingModesForPlatform('kyy-wan')).toEqual(['per_request', 'video'])
    expect(billingModesForPlatform('guangying')).toEqual(['per_request', 'video'])
    expect(billingModesForPlatform('opone')).toEqual(['per_request', 'video'])
  })
  it('does not offer channel video-per-second pricing for PP video platforms', () => {
    expect(billingModesForPlatform('kling')).not.toContain('video')
    expect(billingModesForPlatform('happyhourse')).not.toContain('video')
    expect(billingModesForPlatform('seedance')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('bytedance')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('wan3')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('minimax-h3')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('pixverse-v6')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('grok-imagine-video')).toEqual(['token', 'per_request', 'image'])
    expect(billingModesForPlatform('kuaishou')).toEqual(['token', 'per_request', 'image'])
  })

  it('offers per-second channel pricing for MiniMax-H3 CompShare', () => {
    expect(billingModesForPlatform('minimax-h3-compshare')).toEqual(['token', 'per_request', 'image', 'video'])
  })

  it('keeps audio platforms on token-based channel pricing', () => {
    expect(billingModesForPlatform('minimax-speech')).toEqual(['token'])
    expect(billingModesForPlatform('qwen-tts')).toEqual(['token'])
  })

  it('keeps an existing legacy mode selectable so it can be viewed and saved', () => {
    expect(billingModesForPlatform('seedance', 'video')).toEqual(['token', 'per_request', 'image', 'video'])
  })
})
