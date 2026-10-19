import assert from "node:assert/strict";
import test from "node:test";
import { modelPriceError } from "./model-pricing.ts";

const fixtures = [
    { model: "catalog-text", type: "text", reserveCredits: 30, text: { inputCredits: 100, outputCredits: 400, cachedInputCredits: 20 } },
    { model: "catalog-image", type: "image", reserveCredits: 0, image: { rules: [{ size: "auto", quality: "auto", credits: 0 }, { size: "1024x1024", quality: "high", credits: 8 }] } },
    { model: "catalog-video-seconds", type: "video", reserveCredits: 0, video: { unit: "second", rules: [{ size: "720p", audio: "off", credits: 2 }, { size: "720p", audio: "on", credits: 3 }] } },
    { model: "catalog-video-request", type: "video", reserveCredits: 0, video: { unit: "request", rules: [{ size: "1080p", audio: "any", credits: 20 }] } },
    { model: "catalog-video-token", type: "video", reserveCredits: 50, video: { unit: "token", tokenField: "total", rules: [{ size: "720p", audio: "any", credits: 500 }] } },
    { model: "catalog-audio", type: "audio", reserveCredits: 0, audio: { credits: 4 } },
];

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
    assert.notEqual(modelPriceError({ ...fixtures[0], reserveCredits: 0 }), "");
    assert.notEqual(modelPriceError({ ...fixtures[4], reserveCredits: 0 }), "");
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

