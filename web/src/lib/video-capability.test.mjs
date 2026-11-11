import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import ts from "typescript";

const require = createRequire(import.meta.url);
const cache = new Map();
function load(file) {
    if (cache.has(file.href)) return cache.get(file.href);
    const exports = {};
    cache.set(file.href, exports);
    const source = ts.transpileModule(readFileSync(file, "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    new Function("require", "exports", source)((name) => name.startsWith("@/lib/")
        ? load(new URL(`./${name.slice(6)}.ts`, import.meta.url)) : require(name), exports);
    return exports;
}
const capability = load(new URL("./video-capability.ts", import.meta.url));
const seedance = load(new URL("./seedance-video.ts", import.meta.url));
const wan = load(new URL("./wan3-video.ts", import.meta.url));

function rule(template = "seedance-2.0-metadata") {
    const media = { maxCount: 3, maxBytes: 100000000, minSeconds: 2, maxSeconds: 8, maxTotalSeconds: 12 };
    return {
        version: 1, template,
        output: { minSeconds: 4, maxSeconds: 10, resolutions: ["720p", "1080p"], ratios: ["9:16", "16:9"],
            smartDuration: false, generateAudio: false },
        inputs: {
            first_frame: { ...media, maxCount: 1 }, last_frame: { ...media, maxCount: 1 },
            reference_image: { ...media, maxCount: 2 }, reference_video: { ...media },
            reference_audio: { ...media, maxCount: 0 },
        },
        combinations: { maxReferenceCount: 5, framesExclusiveWithReferences: true, lastFrameRequiresFirst: true,
            allowAudioOnlyReference: false, maxInputVideoAndOutputSeconds: 0 },
    };
}

test("parses the expanded model rule, not invalid JSON or an absent capability", () => {
    const original = rule();
    assert.deepEqual(capability.parseVideoCapability(JSON.stringify({ video: original })), original);
    for (const raw of [undefined, "{}", "null", "[]", "{", '{"video":{"template":"seedance-2.0-metadata"}}']) {
        assert.equal(capability.parseVideoCapability(raw), null);
    }
    for (const output of [{ minSeconds: 11, maxSeconds: 10 }, { minSeconds: 0 }, { ratios: [] }]) {
        assert.equal(capability.parseVideoCapability(JSON.stringify({ video: {
            ...original, output: { ...original.output, ...output },
        } })), null);
    }
});

test("normalizes model switch values without mutating saved preferences, preserves permitted values", () => {
    const original = { videoSeconds: "30", vquality: "4k", size: "1:1", videoGenerateAudio: "true" };
    const before = structuredClone(original);
    assert.deepEqual(capability.normalizeVideoCapabilityConfig(original, rule()), {
        videoSeconds: "10", vquality: "720p", size: "9:16", videoGenerateAudio: "false",
    });
    assert.deepEqual(original, before);
    assert.equal(capability.normalizeVideoCapabilityConfig(original, null), original);
    const valid = { ...original, vquality: "1080", size: "1920x1080", videoSeconds: "6" };
    assert.deepEqual(capability.normalizeVideoCapabilityConfig(valid, rule()), {
        ...valid, vquality: "1080p", size: "16:9", videoGenerateAudio: "false",
    });
    const smart = rule("wan3.0-openai");
    smart.output.smartDuration = true;
    assert.equal(capability.normalizeVideoCapabilityConfig({ ...valid, videoSeconds: "-1" }, smart).videoSeconds, "-1");
    assert.equal(capability.normalizeVideoCapabilityConfig({ ...valid, videoSeconds: "-1" }, rule()).videoSeconds, "4");
});

test("checks single and summed durations at exact boundaries but leaves unknown durations to server", () => {
    const limits = rule();
    const check = (values) => capability.videoCapabilityReferenceError(limits, {
        videoReferences: values.map((durationMs) => ({ durationMs })),
    }, "6");
    assert.equal(check([2000, 8000, 2000]), "");
    assert.match(check([1999]), /时长超出限制/);
    assert.match(check([8001]), /时长超出限制/);
    assert.match(check([6000, 6001]), /累计时长/);
    assert.equal(check([undefined, 8000]), "");
    assert.match(check([2000, 2000, 2000, 2000]), /最多 3/);
    limits.inputs.reference_video.minSeconds = 4;
    limits.inputs.reference_video.maxSeconds = 30;
    limits.inputs.reference_video.maxTotalSeconds = 30;
    assert.equal(check([30000]), "");
    assert.match(check([30001]), /时长超出限制/);
});

test("enforces enabled roles, combinations, total counts and Wan input plus output budget", () => {
    const limits = rule();
    const check = (input, seconds = "6") => capability.videoCapabilityReferenceError(limits, input, seconds);
    assert.match(check({ audioReferences: [{}] }), /不支持参考音频/);
    assert.match(check({ lastFrame: {} }), /尾帧需要/);
    assert.match(check({ firstFrame: {}, references: [{}] }), /不能与普通参考素材/);
    limits.inputs.reference_audio.maxCount = 3;
    assert.match(check({ audioReferences: [{ durationMs: 4000 }] }), /需要同时提供/);
    limits.combinations.maxReferenceCount = 2;
    assert.match(check({ references: [{}], videoReferences: [{ durationMs: 2000 }, { durationMs: 2000 }] }), /合计不能超过/);
    limits.combinations.maxInputVideoAndOutputSeconds = 15;
    assert.equal(check({ videoReferences: [{ durationMs: 8000 }] }, "7"), "");
    assert.match(check({ videoReferences: [{ durationMs: 8000 }] }, "8"), /之和不能超过 15/);
    limits.inputs.reference_audio = { ...limits.inputs.reference_audio, minSeconds: 0, maxSeconds: 0, maxTotalSeconds: 0 };
    assert.equal(check({ references: [{}], audioReferences: [{ durationMs: 60000 }] }), "");
    assert.doesNotMatch(capability.videoInputLimitHint("reference_audio", limits.inputs.reference_audio), /秒/);
});

function requestBuilder(currentRule) {
    const file = new URL("../services/api/video.ts", import.meta.url);
    const source = readFileSync(file, "utf8");
    const ast = ts.createSourceFile("video.ts", source, ts.ScriptTarget.Latest, true);
    const names = ["createVideoRequestBody", "createCapabilityVideoRequestBody", "createDoubaoVideoRequestBody",
        "createWan3VideoRequestBody"];
    const functions = names.map((name) => {
        const fn = ast.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === name);
        assert.ok(fn, `${name} must exist`);
        return fn.getText(ast);
    }).join("\n");
    const compiled = ts.transpileModule(functions, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
    const deps = {
        ...capability, ...seedance, ...wan, videoCapabilityForModel: () => currentRule,
        VideoRequestError: Error, seedanceImageReferenceUrl: async (item) => item.url,
        seedanceMediaReferenceUrl: async (item) => item.url, wan3ImageReferenceUrl: async (item) => item.url,
        wan3MediaReferenceUrl: async (item) => item.url,
    };
    return new Function(...Object.keys(deps), `${compiled};return createVideoRequestBody;`)(...Object.values(deps));
}

test("Wangpai accepts directory duration stops and keeps every media reference in the shared request", async () => {
    const limits = rule("wangpai-wan3");
    limits.output = { ...limits.output, minSeconds: 5, maxSeconds: 15, secondsOptions: [5, 15] };
    limits.inputs.reference_audio.maxCount = 2;
    assert.deepEqual(capability.parseVideoCapability(JSON.stringify({ video: limits })), limits);
    assert.equal(capability.normalizeVideoCapabilityConfig({ videoSeconds: "9" }, limits).videoSeconds, "5");
    assert.equal(capability.normalizeVideoCapabilityConfig({ videoSeconds: "11" }, limits).videoSeconds, "15");
    const body = await requestBuilder(limits)({ videoSeconds: "11", size: "9:16", vquality: "720p" },
        "video-1", "@1 与 @2", {
            references: [], firstFrame: null, lastFrame: null,
            videoReferences: [{ url: "https://example.com/v1.mp4" }, { url: "https://example.com/v2.mp4" }],
            audioReferences: [{ url: "https://example.com/a1.mp3" }, { url: "https://example.com/a2.mp3" }],
        });
    assert.equal(body.seconds, "15");
    assert.deepEqual(body.metadata.input.media.map((item) => item.url), [
        "https://example.com/v1.mp4", "https://example.com/v2.mp4", "https://example.com/a1.mp3", "https://example.com/a2.mp3",
    ]);
    limits.output.omitResolution = true;
    limits.output.omitRatio = true;
    const minimal = await requestBuilder(limits)({ videoSeconds: "5" }, "video-1", "镜头", {
        references: [], videoReferences: [], audioReferences: [], firstFrame: null, lastFrame: null,
    });
    assert.deepEqual(minimal.metadata.parameters, {});
});

test("real shared request builder submits alias output exactly as displayed, including 2.5 durations", async () => {
    const limits = rule("seedance-2.5-metadata");
    limits.output.maxSeconds = 30;
    limits.output.resolutions = ["1080p"];
    limits.output.ratios = ["9:16"];
    const input = { references: [], videoReferences: [], audioReferences: [], firstFrame: null, lastFrame: null };
    const build = requestBuilder(limits);
    const body = await build({ videoSeconds: "30", size: "1:1", vquality: "480p", videoGenerateAudio: "true" },
        "platform-alias", "镜头", input);
    assert.deepEqual({ model: body.model, duration: body.duration, ratio: body.ratio,
        resolution: body.resolution, audio: body.generate_audio }, {
        model: "platform-alias", duration: 30, ratio: "9:16", resolution: "1080p", audio: false,
    });
    await assert.rejects(build({ videoSeconds: "6", vquality: "720p", size: "16:9" }, "alias", "镜头",
        { ...input, videoReferences: [{ durationMs: 9000 }] }), /时长超出限制/);
});

test("Wan builder preserves allowed adaptive ratio and smart duration and disables forbidden audio", async () => {
    const limits = rule("wan3.0-openai");
    limits.output.ratios = ["adaptive"];
    limits.output.smartDuration = true;
    const body = await requestBuilder(limits)({ videoSeconds: "-1", size: "auto", vquality: "720", videoGenerateAudio: "false" },
        "wan-alias", "镜头", { references: [], videoReferences: [], audioReferences: [], firstFrame: null, lastFrame: null });
    assert.equal(body.seconds, "-1");
    assert.equal(body.metadata.parameters.ratio, "adaptive");
    assert.equal(body.metadata.parameters.resolution, "720p");
    assert.equal(body.generate_audio, false);
});

test("explicit Seedance flat channel does not advertise an unsupported audio switch", () => {
    const limits = rule("seedance-2.5-openai");
    limits.output.generateAudio = true;
    const config = { model: "alias", videoModel: "alias", videoChannelId: "flat", videoSeconds: "6",
        size: "16:9", vquality: "720p", videoGenerateAudio: "true",
        publicChannels: [{ id: "flat", protocol: "openai-seedance-tun", models: ["alias"] }] };
    assert.equal(capability.videoCapabilityGeneratesAudio(config, limits), false);
    assert.equal(capability.normalizeVideoCapabilityConfig(config, limits).videoGenerateAudio, "false");
    const metadata = { ...config, publicChannels: [{ ...config.publicChannels[0], protocol: "openai-seedance" }] };
    assert.equal(capability.videoCapabilityGeneratesAudio(metadata, limits), true);
});

function pageFunction(path, name, deps) {
    const source = readFileSync(new URL(path, import.meta.url), "utf8");
    const ast = ts.createSourceFile("page.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    const fn = ast.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === name);
    assert.ok(fn, name);
    const compiled = ts.transpileModule(fn.getText(ast), {
        compilerOptions: { target: ts.ScriptTarget.ES2022 },
    }).outputText;
    return new Function(...Object.keys(deps), `${compiled};return ${name};`)(...Object.values(deps));
}

test("canvas configuration normalizes video node metadata but leaves image and audio settings alone", () => {
    const limits = rule();
    const defaults = { videoModel: "alias", imageModel: "image", audioModel: "audio", size: "1:1",
        videoSize: "16:9", videoSeconds: "30", vquality: "480p", seedAudio: {}, count: "1" };
    const build = pageFunction("../app/(user)/canvas/[id]/canvas-client-page.tsx", "buildGenerationConfig", {
        ...capability, defaultConfig: defaults, videoCapabilityForModel: () => limits,
        isPanoramaNodeType: () => false, resolveSeedAudioConfig: (value) => value,
    });
    const node = { metadata: { model: "alias", size: "9:16", seconds: "30", vquality: "1080p" } };
    const selected = build(defaults, node, "video");
    assert.deepEqual([selected.model, selected.videoSeconds, selected.size, selected.vquality],
        ["alias", "10", "9:16", "1080p"]);
    assert.equal(build(defaults, undefined, "image").size, "1:1");
    assert.equal(build(defaults, undefined, "audio").videoSeconds, "30");
    assert.equal(defaults.videoSeconds, "30");
});

test("workbench configuration keeps capability ratios and smart duration after legacy conversion", () => {
    const limits = rule("wan3.0-openai");
    limits.output.smartDuration = true;
    limits.output.ratios = ["16:9", "adaptive", "1:1"];
    const build = pageFunction("../app/(user)/video/page.tsx", "buildVideoConfig", {
        ...capability, ...seedance, videoCapabilityForModel: () => limits,
        isCogVideoX3Model: () => false, isAPIMartKlingV26Config: () => false,
        isAPIMartKlingV3Config: () => false, isGrokVideoModel: () => false,
        resolveVideoChannelId: () => "channel", normalizeVideoSize: () => "1280x720",
        normalizeVideoSeconds: () => "6", normalizeResolution: (value) => value.replace(/p$/, ""),
        defaultKlingMultiPrompts: () => [], defaultKlingElementList: () => [],
        normalizeCharacterOrientation: () => "image",
    });
    const config = { model: "alias", baseUrl: "", videoSeconds: "-1", size: "adaptive", vquality: "1080p" };
    assert.equal(build(config, "alias").videoSeconds, "-1");
    assert.equal(build(config, "alias").size, "adaptive");
    assert.equal(build({ ...config, size: "1:1" }, "alias").size, "1:1");
});
