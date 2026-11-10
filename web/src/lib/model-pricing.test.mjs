import assert from "node:assert/strict";
import test from "node:test";
import { describeModelPrice, modelPriceError, normalizeModelPrice } from "./model-pricing.ts";

const fixtures = [
    { model: "catalog-text", type: "text", reserveCredits: 0, text: { inputCredits: 100, outputCredits: 400, cachedInputCredits: 20 } },
    { model: "catalog-image", type: "image", reserveCredits: 0, image: { rules: [{ size: "auto", quality: "auto", credits: 0 }, { size: "1024x1024", quality: "high", credits: 8 }] } },
    { model: "catalog-video-seconds", type: "video", reserveCredits: 0, video: { unit: "second", rules: [{ size: "720p", audio: "off", credits: 2 }, { size: "720p", audio: "on", credits: 3 }] } },
    { model: "catalog-video-request", type: "video", reserveCredits: 0, video: { unit: "request", rules: [{ size: "1080p", audio: "any", credits: 20 }] } },
    { model: "catalog-video-token", type: "video", reserveCredits: 50, video: { unit: "token", tokenField: "total", rules: [{ size: "720p", audio: "any", credits: 500 }] } },
    { model: "catalog-audio", type: "audio", reserveCredits: 0, audio: { credits: 4 } },
];

test("metered prices retain request source and Token switches clear it", () => {
    for (const fixture of [fixtures[1], fixtures[2], fixtures[3], fixtures[5]]) {
        const price = { ...fixture, usageSource: "request" };
        assert.equal(modelPriceError(price), "");
        assert.equal(normalizeModelPrice(price).usageSource, "request");
        assert.match(describeModelPrice(price), /使用请求参数/);
        assert.equal(normalizeModelPrice(fixture).usageSource, "result");
    }
    for (const fixture of [fixtures[0], fixtures[4]]) {
        const price = { ...fixture, usageSource: "request" };
        assert.notEqual(modelPriceError(price), "");
        assert.equal(normalizeModelPrice(price).usageSource, "result");
        assert.equal(price.usageSource, "request");
    }
    assert.notEqual(modelPriceError({ ...fixtures[1], usageSource: "invalid" }), "");
    assert.equal(modelPriceError({ ...fixtures[1], usageSource: "" }), "");
    assert.equal(normalizeModelPrice({ ...fixtures[1], usageSource: "" }).usageSource, "result");
});

test("image billing units validate, normalize and describe request versus output pricing", () => {
    const image = fixtures[1];
    const request = { ...image, image: { ...image.image, unit: "request" } };
    assert.equal(modelPriceError(request), "");
    assert.match(describeModelPrice(request), /点\/次/);
    assert.equal(normalizeModelPrice(image).image.unit, "image");
    assert.match(describeModelPrice(image), /点\/条/);
    assert.notEqual(modelPriceError({ ...image, image: { ...image.image, unit: "invalid" } }), "");
});

test("complete typed price rules are valid for each supported billing unit", () => {
    for (const price of fixtures) {
        assert.equal(modelPriceError(price), "", price.model);
    }
});

test("missing rates never become free but explicit all-zero prices remain configured", () => {
    assert.notEqual(modelPriceError(undefined), "");
    const missing = { model: "missing", type: "text", reserveCredits: 0, text: { inputCredits: 0, outputCredits: 0 } };
    assert.notEqual(modelPriceError(missing), "");
    const free = { model: "free", type: "text", reserveCredits: 0, text: { inputCredits: 0, outputCredits: 0, cachedInputCredits: 0 } };
    assert.equal(modelPriceError(free), "");
});

test("charged text prices need no fixed reservation, including output-only pricing", () => {
    for (const text of [
        fixtures[0].text,
        { inputCredits: 0, outputCredits: 400, cachedInputCredits: 0 },
        { inputCredits: 100, outputCredits: 0, cachedInputCredits: 0 },
        { inputCredits: 0, outputCredits: 0, cachedInputCredits: 20 },
    ]) {
        assert.equal(modelPriceError({ ...fixtures[0], text, reserveCredits: 0 }), "");
    }
});

test("charged video Token prices still require a fixed positive reservation", () => {
    assert.notEqual(modelPriceError({ ...fixtures[4], reserveCredits: 0 }), "");
    assert.equal(modelPriceError({ ...fixtures[4], reserveCredits: 1 }), "");
    assert.equal(modelPriceError({ ...fixtures[4], reserveCredits: 0, video: { ...fixtures[4].video, rules: [{ size: "auto", audio: "any", credits: 0 }] } }), "");
});

test("saved prices clear obsolete fixed reservations outside video Token billing", () => {
    for (const fixture of fixtures) {
        const price = { ...fixture, reserveCredits: 99 };
        const saved = normalizeModelPrice(price);
        const isVideoToken = price.type === "video" && price.video.unit === "token";
        assert.equal(saved.reserveCredits, isVideoToken ? 99 : 0, price.model);
        assert.equal(modelPriceError(saved), "", price.model);
        assert.equal(price.reserveCredits, 99, "normalization must not mutate the current form value");
    }
});

test("switching video away from Token clears the inactive token field without mutating the form", () => {
    const price = { ...fixtures[4], video: { ...fixtures[4].video, unit: "second" } };
    const saved = normalizeModelPrice(price);
    assert.equal(saved.reserveCredits, 0);
    assert.equal(Object.hasOwn(saved.video, "tokenField"), false);
    assert.equal(price.video.tokenField, "total");
    assert.equal(saved.video.unit, "second");
    assert.deepEqual(saved.video.rules, price.video.rules);
    assert.equal(normalizeModelPrice(fixtures[4]).video.tokenField, "total");
});

test("text summaries show automatic input-based reservation rather than a legacy fixed amount", () => {
    for (const reserveCredits of [0, 99]) {
        const summary = describeModelPrice({ ...fixtures[0], reserveCredits });
        assert.match(summary, /预计输入费用.*自动预冻结/);
        assert.doesNotMatch(summary, /预冻结\s*\d+\s*点/);
        assert.match(summary, /100.*400.*20/);
    }
});

test("negative, fractional, unsafe and duplicate tier rates cannot be saved", () => {
    for (const credits of [-1, 0.5, Number.MAX_SAFE_INTEGER + 1]) {
        assert.notEqual(modelPriceError({ model: "bad", type: "audio", reserveCredits: 0, audio: { credits } }), "");
    }
    assert.notEqual(modelPriceError({ model: "image", type: "image", reserveCredits: 0, image: { rules: [{ size: "AUTO", quality: "auto", credits: 1 }, { size: "auto", quality: " AUTO ", credits: 0 }] } }), "");
    assert.notEqual(modelPriceError({ model: "video", type: "video", reserveCredits: 0, video: { unit: "second", rules: [{ size: "720p", audio: "any", credits: 1 }, { size: "1280x720", audio: "any", credits: 2 }] } }), "");
});

test("JSON mode rejects malformed or absent required tiers without manufacturing a free entry", () => {
    for (const price of [
        { model: "missing-image", type: "image", reserveCredits: 0, image: { rules: [{ size: "auto", quality: "auto" }] } },
        { model: "empty-video", type: "video", reserveCredits: 0, video: { unit: "request", rules: [] } },
        { model: "broken-rules", type: "image", reserveCredits: 0, image: { rules: [null] } },
        { model: "broken-size", type: "image", reserveCredits: 0, image: { rules: [{ size: 720, quality: "auto", credits: 0 }] } },
        { model: "missing-token-field", type: "video", reserveCredits: 1, video: { unit: "token", rules: [{ size: "720p", audio: "any", credits: 1 }] } },
    ]) {
        assert.notEqual(modelPriceError(price), "");
    }
});


test("video tiers may differ only by reference video and legacy tiers count as any", () => {
    const base = { model: "ref-video", type: "video", reserveCredits: 0, video: { unit: "second", rules: [{ size: "720p", audio: "any", credits: 4 }, { size: "720p", audio: "any", refVideo: "on", credits: 9 }] } };
    assert.equal(modelPriceError(base), "");
    assert.match(describeModelPrice(base), /有参考视频/);
    assert.notEqual(modelPriceError({ ...base, video: { ...base.video, rules: [...base.video.rules, { size: "1280x720", audio: "any", refVideo: "any", credits: 1 }] } }), "");
    assert.notEqual(modelPriceError({ ...base, video: { ...base.video, rules: [{ size: "720p", audio: "any", refVideo: "maybe", credits: 1 }] } }), "");
});
