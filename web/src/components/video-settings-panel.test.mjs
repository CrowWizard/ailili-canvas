import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
const antd = require("antd");
const cache = new Map();
const theme = { node: {}, toolbar: {} };
let currentCapability = null;
const wrappers = new Set([
    "VideoSettingsPanel", "SeedanceVideoSettingsPanel", "KlingV26VideoSettingsPanel",
    "DurationSlider", "SettingGroup", "ImageSettingsTheme", "CapabilityVideoSettingsPanel", "OptionPill", "RatioOption",
]);

function load(url) {
    if (cache.has(url.href)) return cache.get(url.href);
    const exports = {};
    cache.set(url.href, exports);
    const source = readFileSync(url, "utf8");
    const compiled = ts.transpileModule(source, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, jsx: ts.JsxEmit.ReactJSX },
    }).outputText;
    const dependency = (name) => {
        if (name === "@/components/image-settings-panel") {
            return { ImageSettingsTheme: ({ children }) => children };
        }
        if (name === "@/stores/use-config-store") {
            return {
                channelIdForActiveModel: () => "test",
                publicChannelForActiveModel: (config) => config.publicChannels[0],
                useVideoCapability: () => currentCapability,
            };
        }
        if (name.startsWith("@/lib/")) return load(new URL(`../lib/${name.slice(6)}.ts`, import.meta.url));
        return require(name);
    };
    new Function("require", "exports", compiled)(dependency, exports);
    return exports;
}

const { VideoSettingsPanel } = load(new URL("./video-settings-panel.tsx", import.meta.url));

function find(element, type) {
    if (!element || typeof element !== "object") return null;
    if (Array.isArray(element)) return element.map((child) => find(child, type)).find(Boolean) ?? null;
    if (element.type === type) return element;
    if (typeof element.type === "function" && wrappers.has(element.type.name)) {
        return find(element.type(element.props), type);
    }
    return find(element.props?.children, type);
}

function panel(model, seconds, overrides = {}) {
    const changes = [];
    const config = {
        model, videoModel: model, videoSeconds: seconds, baseUrl: "", vquality: "720p", size: "16:9",
        channelMode: "remote", publicChannels: [{ id: "test", protocol: "apimart" }],
    };
    const tree = VideoSettingsPanel({
        config, modelName: model, theme, onConfigChange: (...args) => changes.push(args), ...overrides,
    });
    return { tree, changes, slider: find(tree, antd.Slider), input: find(tree, antd.InputNumber) };
}

for (const [model, min, max] of [
    ["doubao-seedance-2-0-260128", 4, 15],
    ["doubao-seedance-2-5", 4, 30],
    ["kling-v3", 3, 15],
    ["wan3.0-video", 2, 30],
    ["grok-imagine-video", 1, 15],
    ["other-video", 1, 30],
]) {
    test(`${model} uses its own integer duration range`, () => {
        const { slider, input, changes } = panel(model, "6");
        assert.ok(slider, "duration slider must be rendered");
        assert.ok(input, "duration numeric input must be rendered");
        assert.equal(slider.props.min, min);
        assert.equal(slider.props.max, max);
        assert.equal(slider.props.step, 1);
        for (const [raw, expected] of [[-100, min], [100, max], [7.8, 7]]) {
            input.props.onChange(raw);
            assert.deepEqual(changes.at(-1), ["videoSeconds", String(expected)]);
        }
        input.props.onChange(null);
        assert.equal(changes.length, 3, "clearing the input must not save an invalid duration");
        slider.props.onChange(max);
        assert.deepEqual(changes.at(-1), ["videoSeconds", String(max)]);
    });
}

for (const model of ["kling-v2-6", "cogvideox-3"]) {
    test(`${model} only selects supported 5/10 second stops`, () => {
        const { slider, input, changes } = panel(model, "5");
        assert.ok(slider);
        assert.equal(slider.props.min, 5);
        assert.equal(slider.props.max, 10);
        assert.equal(slider.props.step, null);
        assert.deepEqual(Object.keys(slider.props.marks), ["5", "10"]);
        input.props.onChange(7);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "5"]);
        input.props.onChange(8);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "10"]);
        slider.props.onChange(10);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "10"]);
    });
}

test("switching model clamps the displayed duration and visual-only panels omit it", () => {
    for (const [model, expected] of [["doubao-seedance-2-5", 30], ["doubao-seedance-2-0", 15]]) {
        const { slider, changes } = panel(model, "30");
        assert.ok(slider);
        assert.equal(slider.props.value, expected);
        assert.equal(changes.length, 0, "rendering must not write configuration");
        assert.equal(panel(model, "6", { visualOnly: true }).slider, null);
    }
});

test("catalog capabilities override name heuristics and update without changing the selected model", () => {
    const limit = { maxCount: 2, maxBytes: 100000000, minSeconds: 2, maxSeconds: 8, maxTotalSeconds: 12 };
    currentCapability = {
        version: 1, template: "seedance-2.0-metadata",
        output: { minSeconds: 4, maxSeconds: 10, resolutions: ["1080p"], ratios: ["9:16"],
            smartDuration: false, generateAudio: false },
        inputs: Object.fromEntries(["first_frame", "last_frame", "reference_image", "reference_video", "reference_audio"]
            .map((role) => [role, limit])), combinations: {},
    };
    try {
        const { slider, input, changes, tree } = panel("custom-alias", "30");
        assert.equal(slider.props.min, 4);
        assert.equal(slider.props.max, 10);
        assert.equal(slider.props.value, 10);
        assert.equal(input.props.value, 10);
        const resolutionButton = find(tree, "button");
        assert.equal(resolutionButton.props.children, "1080p");
        resolutionButton.props.onClick();
        assert.deepEqual(changes.at(-1), ["vquality", "1080p"]);
        input.props.onChange(20);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "10"]);
        currentCapability = { ...currentCapability, output: { ...currentCapability.output, maxSeconds: 8 } };
        assert.equal(panel("custom-alias", "30").slider.props.max, 8);
        assert.equal(panel("custom-alias", "30").slider.props.value, 8);
        assert.equal(panel("custom-alias", "6", { visualOnly: true }).slider, null);
        currentCapability = { ...currentCapability, output: { ...currentCapability.output, minSeconds: 6, maxSeconds: 6 } };
        assert.equal(panel("custom-alias", "30").slider.props.disabled, true);
    } finally {
        currentCapability = null;
    }
});

test("Wangpai duration slider and numeric input use only directory stops", () => {
    const limit = { maxCount: 0 };
    currentCapability = {
        version: 1, template: "wangpai-wan3",
        output: { minSeconds: 5, maxSeconds: 15, secondsOptions: [5, 15], resolutions: ["720p"],
            ratios: ["16:9"], smartDuration: false, generateAudio: false },
        inputs: Object.fromEntries(["first_frame", "last_frame", "reference_image", "reference_video", "reference_audio"]
            .map((role) => [role, limit])), combinations: {},
    };
    try {
        const { slider, input, changes } = panel("video-1", "11");
        assert.equal(slider.props.step, null);
        assert.deepEqual(Object.keys(slider.props.marks), ["5", "15"]);
        assert.equal(slider.props.value, 15);
        input.props.onChange(9);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "5"]);
        input.props.onChange(11);
        assert.deepEqual(changes.at(-1), ["videoSeconds", "15"]);
    } finally {
        currentCapability = null;
    }
});
