import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { createStore } from "zustand/vanilla";
import { persist } from "zustand/middleware";
import ts from "typescript";

const compiled = ts.transpileModule(readFileSync(new URL("./use-config-store.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;

async function setup() {
	let settings = { modelChannel: { availableModels: [], channels: [], defaultModel: "text-system", defaultTextModel: "text-system", defaultImageModel: "image-system", defaultVideoModel: "video-system", defaultAudioModel: "audio-first" } };
    const user = { token: "account-a", user: { id: "account-a", role: "user" }, sessionVersion: 1 };
    const dependencies = {
        react: { useMemo: (compute) => compute() },
        zustand: { create: () => (initializer) => {
            const store = createStore(initializer);
            return Object.assign((selector) => selector(store.getState()), store);
        } },
        "zustand/middleware": { persist },
        "@/lib/localforage-storage": { localForageStorage: { getItem: async () => null, setItem: async () => {}, removeItem: async () => {} } },
		"@/lib/seed-audio": { defaultSeedAudioConfig: { referenceMode: "free", speaker: "", format: "mp3", sampleRate: 0, speechRate: 0, loudnessRate: 0, pitchRate: 0, enableSubtitle: false, aigcWatermark: false, metadataWatermark: false } },
        "@/lib/user-scoped-storage": { isCurrentUserSession: (token, id) => token === user.token && id === user.user.id },
        "@/services/api/request": { apiGet: async () => settings },
        "@/lib/video-capability": { parseVideoCapability: (raw) => JSON.parse(raw || "{}").video || null },
        "@/stores/use-user-store": { useUserStore: { getState: () => user } },
    };
    const exports = {};
    new Function("require", "exports", compiled)((name) => {
        assert.ok(Object.hasOwn(dependencies, name), `Unexpected dependency: ${name}`);
        return dependencies[name];
    }, exports);
    await exports.useConfigStore.persist.rehydrate();
    const directory = Object.fromEntries(Object.entries({
        text: ["text-first", "gpt-5.5", "text-system", "text-personal"],
        image: ["image-first", "gpt-image-2", "image-system", "image-personal"],
        video: ["video-first", "grok-imagine-video", "video-system", "video-personal"],
        audio: ["audio-first", "gpt-4o-mini-tts"],
    }).map(([type, models]) => [type, models.map((modelId) => ({ modelId }))]));
    return { ...exports, directory, settings: (value) => { settings = value; }, user };
}

for (const order of ["directory-first", "settings-first"]) test(`new account inherits system defaults with ${order} loading`, async () => {
    const app = await setup();
    const store = app.useConfigStore.getState();
    if (order === "directory-first") store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
    if (order === "settings-first") store.setModelDirectory(app.directory);
	const effective = app.useEffectiveConfig();
	assert.deepEqual([effective.model, effective.textModel, effective.imageModel, effective.videoModel, effective.audioModel], ["text-system", "text-system", "image-system", "video-system", "audio-first"]);
	assert.deepEqual([effective.audioVoice, effective.audioFormat, effective.audioSpeed, effective.videoSeconds, effective.videoSize, effective.vquality, effective.videoGenerateAudio], ["alloy", "mp3", "1", "6", "1280x720", "720", "false"]);
});

test("saved personal selection wins while absent categories inherit system defaults", async () => {
    const app = await setup();
    const store = app.useConfigStore.getState();
    store.updateConfig("imageModel", "image-personal");
    store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
    const effective = app.useEffectiveConfig();
    assert.deepEqual([effective.imageModel, effective.textModel, effective.videoModel], ["image-personal", "text-system", "video-system"]);
});
	test("personal audio model and video preferences survive public model fallback until reset", async () => {
		const app = await setup();
		const store = app.useConfigStore.getState();
		store.setModelDirectory(app.directory);
		await store.loadPublicSettings();
		store.applyAccountConfig({ audioModel: "gpt-4o-mini-tts", videoSeconds: "8" }, 1, { audioModel: true });
		let effective = app.useEffectiveConfig();
		assert.deepEqual([effective.audioModel, effective.videoSeconds], ["gpt-4o-mini-tts", "8"]);
		store.resetAccountConfig();
		store.setModelDirectory(app.directory);
		await store.loadPublicSettings();
		effective = app.useEffectiveConfig();
		assert.deepEqual([effective.audioModel, effective.videoSeconds], ["audio-first", "6"]);
	});

test("unsaved defaults follow later system changes rather than becoming personal choices", async () => {
    const app = await setup();
    const store = app.useConfigStore.getState();
    store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
	app.settings({ modelChannel: { defaultModel: "text-personal", defaultTextModel: "text-personal", defaultImageModel: "image-personal", defaultVideoModel: "video-personal", defaultAudioModel: "gpt-4o-mini-tts" } });
	await store.loadPublicSettings();
    const effective = app.useEffectiveConfig();
	assert.deepEqual([effective.textModel, effective.imageModel, effective.videoModel, effective.audioModel], ["text-personal", "image-personal", "video-personal", "gpt-4o-mini-tts"]);
});

test("disabled personal models fall back to enabled system defaults and account switches clear preferences", async () => {
    const app = await setup();
    const store = app.useConfigStore.getState();
    store.updateConfig("imageModel", "removed-image");
    store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
    assert.equal(app.useEffectiveConfig().imageModel, "image-system");
    store.updateConfig("imageModel", "image-personal");
    store.resetAccountConfig();
    store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
    assert.equal(app.useEffectiveConfig().imageModel, "image-system");
});

test("confirmed absent or partial personal preferences discard cached model selections", async () => {
    const app = await setup();
    const store = app.useConfigStore.getState();
    store.setModelDirectory(app.directory);
    await store.loadPublicSettings();
    for (const [key, value] of Object.entries({ model: "gpt-5.5", textModel: "gpt-5.5", imageModel: "gpt-image-2", videoModel: "grok-imagine-video" })) store.updateConfig(key, value);
    store.applyAccountConfig({}, 0);
    let effective = app.useEffectiveConfig();
    assert.deepEqual([effective.model, effective.textModel, effective.imageModel, effective.videoModel], ["text-system", "text-system", "image-system", "video-system"]);
    store.updateConfig("videoModel", "video-personal");
    store.applyAccountConfig({ imageModel: "image-personal" }, 1);
    effective = app.useEffectiveConfig();
    assert.deepEqual([effective.imageModel, effective.videoModel, effective.textModel], ["image-personal", "video-system", "text-system"]);
});

test("model directory retains capability data by platform alias and clears it on account reset", async () => {
    const app = await setup();
    const video = { version: 1, template: "seedance-2.0-metadata", output: { maxSeconds: 10 } };
    app.directory.video[0].capabilities = JSON.stringify({ video });
    const store = app.useConfigStore.getState();
    store.setModelDirectory(app.directory);
    assert.equal(app.useConfigStore.getState().modelDirectory, app.directory);
    assert.deepEqual(app.videoCapabilityForModel("video-first"), video);
    assert.deepEqual(app.useVideoCapability("video-first"), video);
    assert.equal(app.videoCapabilityForModel("unknown-model"), null);
    store.resetAccountConfig();
    assert.equal(app.useConfigStore.getState().modelDirectory, null);
    assert.equal(app.videoCapabilityForModel("video-first"), null);
});
