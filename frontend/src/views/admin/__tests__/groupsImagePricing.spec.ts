import { describe, expect, it } from "vitest";

import {
  getDefaultImagePreviewPrice,
  getDefaultVideoPreviewPrice,
  getImagePricePlaceholder,
  getVideoPricePlaceholder,
  imagePricingPlatforms,
  imagePricingI18nKey,
  isPPVideoPricingPlatform,
  usesGroupVideoPriceConfig,
  supportsImagePricingPlatform,
  supportsVideoPricingPlatform,
  videoPricingI18nKey,
} from "../groupsImagePricing";

describe("groups image pricing platform support", () => {
  it("includes Grok image groups", () => {
    expect(supportsImagePricingPlatform("grok")).toBe(true);
    expect(imagePricingPlatforms.has("grok")).toBe(true);
  });

  it("includes Doubao image groups", () => {
    expect(supportsImagePricingPlatform("doubao")).toBe(true);
    expect(imagePricingPlatforms.has("doubao")).toBe(true);
  });

  it("includes Midjourney image groups", () => {
    expect(supportsImagePricingPlatform("midjourney")).toBe(true);
    expect(imagePricingPlatforms.has("midjourney")).toBe(true);
  });

  it("enables video pricing controls for Grok and PP video platforms", () => {
    expect(supportsVideoPricingPlatform("grok")).toBe(true);
    expect(supportsVideoPricingPlatform("kling")).toBe(true);
    expect(supportsVideoPricingPlatform("happyhourse")).toBe(true);
    expect(supportsVideoPricingPlatform("seedance")).toBe(true);
	 expect(supportsVideoPricingPlatform("mai-token-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("xingapi-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("jijiu-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("miaowu-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("paisio-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("apophis-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("xsn-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("fengyue-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("hongpei-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("vshi-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("huahuo-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("zexi-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("xm-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("naiwa-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("v6k-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("fox-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("shuikule-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("jyy-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("even-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("drama-seedance")).toBe(true);
	expect(supportsVideoPricingPlatform("kyy-wan")).toBe(true);
    expect(supportsVideoPricingPlatform("guangying")).toBe(true);
    expect(supportsVideoPricingPlatform("opone")).toBe(true);
    expect(supportsVideoPricingPlatform("bytedance")).toBe(true);
    expect(supportsVideoPricingPlatform("wan3")).toBe(true);
    expect(supportsVideoPricingPlatform("minimax-h3")).toBe(true);
    expect(supportsVideoPricingPlatform("pixverse-v6")).toBe(true);
    expect(supportsVideoPricingPlatform("grok-imagine-video")).toBe(true);
    expect(supportsVideoPricingPlatform("kuaishou")).toBe(true);
    expect(supportsVideoPricingPlatform("openai")).toBe(false);
  });

  it("uses the existing group video price card for per-second PP platforms", () => {
    expect(isPPVideoPricingPlatform("kling")).toBe(true);
    expect(isPPVideoPricingPlatform("happyhourse")).toBe(true);
    expect(isPPVideoPricingPlatform("seedance")).toBe(true);
    expect(isPPVideoPricingPlatform("ctmo-seedance")).toBe(true);
	 expect(isPPVideoPricingPlatform("mai-token-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("xingapi-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("jijiu-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("miaowu-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("paisio-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("apophis-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("xsn-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("fengyue-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("hongpei-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("vshi-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("huahuo-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("zexi-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("xm-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("naiwa-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("v6k-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("fox-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("shuikule-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("jyy-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("even-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("drama-seedance")).toBe(true);
	expect(isPPVideoPricingPlatform("kyy-wan")).toBe(true);
    expect(isPPVideoPricingPlatform("guangying")).toBe(true);
    expect(isPPVideoPricingPlatform("opone")).toBe(true);
    expect(isPPVideoPricingPlatform("bytedance")).toBe(true);
    expect(isPPVideoPricingPlatform("wan3")).toBe(true);
    expect(isPPVideoPricingPlatform("minimax-h3")).toBe(true);
    expect(isPPVideoPricingPlatform("pixverse-v6")).toBe(true);
    expect(isPPVideoPricingPlatform("grok-imagine-video")).toBe(true);
    expect(isPPVideoPricingPlatform("kuaishou")).toBe(true);
    expect(isPPVideoPricingPlatform("grok")).toBe(false);
    expect(usesGroupVideoPriceConfig("kling")).toBe(true);
    expect(usesGroupVideoPriceConfig("happyhourse")).toBe(true);
    expect(usesGroupVideoPriceConfig("seedance")).toBe(true);
    expect(usesGroupVideoPriceConfig("ctmo-seedance")).toBe(false);
	 expect(usesGroupVideoPriceConfig("mai-token-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("xingapi-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("jijiu-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("miaowu-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("paisio-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("apophis-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("xsn-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("fengyue-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("hongpei-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("vshi-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("huahuo-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("zexi-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("xm-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("naiwa-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("v6k-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("fox-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("shuikule-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("jyy-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("even-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("drama-seedance")).toBe(false);
	expect(usesGroupVideoPriceConfig("kyy-wan")).toBe(false);
    expect(usesGroupVideoPriceConfig("guangying")).toBe(false);
    expect(usesGroupVideoPriceConfig("opone")).toBe(false);
    expect(usesGroupVideoPriceConfig("bytedance")).toBe(true);
    expect(usesGroupVideoPriceConfig("wan3")).toBe(true);
    expect(usesGroupVideoPriceConfig("minimax-h3")).toBe(true);
    expect(usesGroupVideoPriceConfig("pixverse-v6")).toBe(true);
    expect(usesGroupVideoPriceConfig("grok-imagine-video")).toBe(true);
    expect(usesGroupVideoPriceConfig("kuaishou")).toBe(true);
  });

  it("keeps non-media group platforms out of the image pricing controls", () => {
    expect(supportsImagePricingPlatform("anthropic")).toBe(false);
  });

  it("keeps image and video pricing copy separate", () => {
    expect(imagePricingI18nKey("grok", "title")).toBe(
      "admin.groups.imagePricing.title",
    );
    expect(videoPricingI18nKey("title")).toBe("admin.groups.videoPricing.title");
  });

  it("uses Grok media defaults instead of generic image fallback placeholders", () => {
    expect(getImagePricePlaceholder("grok", "image_price_1k")).toBe("0.02");
    expect(getImagePricePlaceholder("grok", "image_price_2k")).toBe("0.02");
    // 视频 placeholder 为每秒单价：480p/720p 取 grok-imagine-video 官方每秒价，
    // 1080p 仅 video-1.5 支持、取 1.5 每秒价。
    expect(getVideoPricePlaceholder("grok", "video_price_480p")).toBe("0.05");
    expect(getVideoPricePlaceholder("grok", "video_price_720p")).toBe("0.07");
    expect(getVideoPricePlaceholder("grok", "video_price_1080p")).toBe("0.25");
  });

  it("keeps non-Grok image placeholders on the generic image card", () => {
    expect(getImagePricePlaceholder("openai", "image_price_1k")).toBe("0.134");
    expect(getDefaultImagePreviewPrice("openai", "image_price_2k")).toBe(0.201);
    expect(getDefaultVideoPreviewPrice("openai", "video_price_480p")).toBeNull();
  });
});
