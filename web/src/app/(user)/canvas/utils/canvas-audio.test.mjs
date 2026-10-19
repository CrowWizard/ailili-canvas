import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const root = new URL("../../../../", import.meta.url);
const compilerOptions = { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX };
const compile = (text) => ts.transpileModule(text, { compilerOptions }).outputText;
function load(path, dependencies = {}) {
    const exports = {};
    new Function("require", "exports", "window", compile(readFileSync(new URL(path, root), "utf8")))((name) => {
        assert.ok(Object.hasOwn(dependencies, name), `Unexpected dependency: ${name}`);
        return dependencies[name];
    }, exports, { location: { origin: "https://canvas.test" } });
    return exports;
}
const types = load("app/(user)/canvas/types.ts");
const { CanvasNodeType } = types;
const edgeRules = load("app/(user)/canvas/utils/canvas-edge-rules.ts", { "../types": types });
const storageMedia = load("lib/storage-media.ts");
const { resolveCanvasVideoAudioSource } = load("app/(user)/canvas/utils/canvas-video-source.ts", {
    "@/lib/storage-media": storageMedia, "../types": types, "./canvas-edge-rules": edgeRules,
});
const timeout = load("lib/request-timeout.ts");
const pageText = readFileSync(new URL("../[id]/canvas-client-page.tsx", import.meta.url), "utf8");
const page = ts.createSourceFile("canvas-client-page.tsx", pageText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function findNode(predicate, node = page) {
    if (predicate(node)) return node;
    return ts.forEachChild(node, (child) => findNode(predicate, child));
}
// Execute the real page callback and toolbar availability expression in an isolated editor.
// Only side-effect boundaries are replaced; extraction/source selection are production modules.
const callback = findNode((node) => ts.isVariableDeclaration(node) && node.name.getText(page) === "extractAudioFromVideo").initializer.arguments[0];
const availability = findNode((node) => ts.isJsxAttribute(node) && node.name.getText(page) === "canExtractAudio").initializer.expression;
function evaluate(node, bindings) {
    const exports = {};
    new Function(...Object.keys(bindings), "exports", compile(`exports.value = ${node.getText(page)};`))(...Object.values(bindings), exports);
    return exports.value;
}
function deferred() {
    let resolve;
    const promise = new Promise((done) => { resolve = done; });
    return { promise, resolve };
}
const settle = () => new Promise((resolve) => setImmediate(resolve));
function video(id, metadata = {}, type = CanvasNodeType.Video) {
    return { id, type, title: id, width: 420, height: 236, position: { x: 0, y: 0 }, metadata };
}
function wav() {
    const bytes = Buffer.alloc(204);
    bytes.write("RIFF", 0); bytes.writeUInt32LE(196, 4); bytes.write("WAVEfmt ", 8);
    bytes.writeUInt32LE(16, 16); bytes.writeUInt16LE(1, 20); bytes.writeUInt16LE(1, 22);
    bytes.writeUInt32LE(8000, 24); bytes.writeUInt32LE(16000, 28); bytes.writeUInt16LE(2, 32); bytes.writeUInt16LE(16, 34);
    bytes.write("data", 36); bytes.writeUInt32LE(160, 40);
    return bytes;
}
function setup(initialNodes) {
    let state = { token: "token-a", sessionId: "session-a", sessionVersion: 0, user: { id: "user-a" } };
    const calls = [], originals = [], resolutions = [], proxies = [], uploads = [], errors = [], successes = [];
    const nodesRef = { current: initialNodes };
    const editorEpochRef = { current: 0 };
    const extraction = {}, upload = {};
    const input = new Blob(["local video bytes"], { type: "video/mp4" });
    const useUserStore = { getState: () => state };
    class StaleSessionError extends Error {}
    const api = load("services/api/media.ts", {
        "@/lib/request-timeout": timeout,
        "@/services/api/request": { authenticatedFetch: async (url, init, timeoutMs) => {
            calls.push({ url, init, timeoutMs });
            if (extraction.wait) await extraction.wait.promise;
            if (extraction.error) return Response.json({ msg: extraction.error }, { status: 422 });
            return new Response(wav(), { headers: { "Content-Type": "audio/wav", "X-Audio-Duration-Ms": "10" } });
        } },
    });
    const audio = load("app/(user)/canvas/utils/canvas-audio.ts", {
        "@/lib/auth-required": { StaleSessionError },
        "@/lib/storage-media": storageMedia,
        "@/services/api/media": api,
        "@/stores/use-user-store": { useUserStore },
        "@/services/file-storage": {
            resolveMediaUrl: async (key, url) => { resolutions.push({ key, url }); return key === "local:video" ? "blob:local-video" : url; },
            downloadRemoteMedia: async (url) => { proxies.push(url); return input; },
        },
        "@/services/media-access": { fetchStorageMedia: async (url) => {
            originals.push(url);
            if (extraction.readWait) await extraction.readWait.promise;
            if (extraction.readError) throw extraction.readError;
            return new Response(input);
        } },
    });
    let connections = [], selected = new Set(), sequence = 0;
    const extract = evaluate(callback, {
        resolveCanvasVideoAudioSource, nodesRef, useUserStore, editorEpochRef,
        message: { loading: () => () => {}, error: (text) => errors.push(text), success: (text) => successes.push(text) },
        ...audio,
        uploadMediaFile: async (blob, prefix) => {
            uploads.push({ blob, prefix });
            if (upload.wait) await upload.wait.promise;
            if (upload.error) throw new Error(upload.error);
            return { url: "/api/files/saved-audio/content", storageKey: "server:saved-audio", bytes: blob.size };
        },
        NODE_DEFAULT_SIZE: { [CanvasNodeType.Audio]: { width: 340, height: 160 } },
        CanvasNodeType, NODE_STATUS_SUCCESS: "success", nanoid: () => `created-${++sequence}`,
        setNodes: (update) => { nodesRef.current = update(nodesRef.current); },
        setConnections: (update) => { connections = update(connections); },
        setSelectedNodeIds: (value) => { selected = value; }, setSelectedConnectionId: () => {},
        editorWriteRef: { current: Promise.resolve() }, getErrorMessage: (error) => error.message,
    });
    return {
        extract, audio, calls, originals, resolutions, proxies, uploads, errors, successes, extraction, upload, nodesRef, editorEpochRef,
        get connections() { return connections; }, get selected() { return selected; },
        switchSession(patch = {}) { state = { ...state, token: "token-b", sessionId: "session-b", sessionVersion: 1, user: { id: "user-b" }, ...patch }; },
        canExtract(node) { return evaluate(availability, { toolbarNode: node, nodes: nodesRef.current, resolveCanvasVideoAudioSource }); },
    };
}
function toolbarAction(node, canExtractAudio, onExtractAudio) {
    const jsx = (type, props) => ({ type, props });
    const toolbar = load("app/(user)/canvas/components/canvas-node-hover-toolbar.tsx", {
        react: { useEffect: () => {}, useMemo: (fn) => fn(), useState: (initial) => [typeof initial === "function" ? initial() : initial, () => {}] },
        "react/jsx-runtime": { jsx, jsxs: jsx, Fragment: "fragment" },
        antd: { App: { useApp: () => ({ message: {} }) } },
        "lucide-react": new Proxy({}, { get: (_target, name) => name }),
        "@/lib/canvas-theme": { canvasThemes: { test: { toolbar: {}, overlay: {} } } },
        "@/lib/error-message": {}, "@/lib/image-utils": {},
        "@/hooks/use-copy-text": { useCopyText: () => () => {} },
        "@/stores/use-theme-store": { useThemeStore: (select) => select({ theme: "test" }) },
        "../types": types,
        "../utils/canvas-panorama": { isPanoramaNodeType: () => false, isCanvasImageNodeType: () => false },
        "./canvas-image-toolbar-settings-modal": {},
        "./canvas-image-toolbar-tools": { IMAGE_QUICK_TOOLS_STORAGE_KEY: "image", PANORAMA_QUICK_TOOLS_STORAGE_KEY: "panorama", defaultImageQuickToolIds: [], defaultPanoramaQuickToolIds: [], buildImageToolbarTools: () => [] },
    });
    const tree = toolbar.CanvasNodeHoverToolbar({ node, canExtractAudio, onExtractAudio, viewport: { x: 0, y: 0, k: 1 } });
    function find(element) {
        if (!element || typeof element !== "object") return;
        if (element.props?.id === "extractAudio") return element.props;
        const children = element.props?.children;
        for (const child of [children].flat(Infinity)) { const found = find(child); if (found) return found; }
    }
    return find(tree);
}

test("stored videos with only a poster or storage key extract without original requests or access tickets", async () => {
    for (const metadata of [
        { storageKey: "server:video", thumbnailUrl: "data:image/png;base64,cG9zdGVy" },
        { storageKey: "server:video", content: "/api/files/video/content", thumbnailUrl: "/api/files/poster/content" },
        { content: "/api/files/video/content?ticket=expired" },
    ]) {
        const node = video("ordinary", metadata);
        const app = setup([node]);
        const action = toolbarAction(node, app.canExtract(node), app.extract);
        assert.ok(action, "poster-only stored video exposes extraction before playback");
        await action.onClick();
        assert.equal(app.calls.length, 1);
        assert.deepEqual(JSON.parse(app.calls[0].init.body), { storageKey: "server:video" });
        assert.equal(app.calls[0].init.headers["Content-Type"], "application/json");
        assert.equal(app.calls[0].timeoutMs, timeout.REQUEST_TIMEOUT_MS.compose);
        assert.deepEqual([app.originals, app.resolutions, app.proxies], [[], [], []]);
        const child = app.nodesRef.current.find((item) => item.type === CanvasNodeType.Audio);
        assert.equal(child.metadata.storageKey, "server:saved-audio");
        assert.equal(child.metadata.content, "/api/files/saved-audio/content");
        assert.equal(child.metadata.durationMs, 10);
        assert.equal(child.metadata.mimeType, "audio/wav");
        assert.deepEqual(Buffer.from(await app.uploads[0].blob.arrayBuffer()), wav());
        assert.equal(app.connections[0].fromNodeId, node.id);
        assert.ok(app.selected.has(child.id));
    }
});

test("composition controls use the actual finished output and preserve graph restrictions", async () => {
    const shot = video("shot", { storageKey: "server:shot" });
    const output = video("finished", { sequenceOutput: true, thumbnailUrl: "data:image/png;base64,cG9zdGVy" });
    const control = video("composer", { composeOutputNodeId: output.id, composeOutputStorageKey: "server:composed", content: "data:image/png;base64,cG9zdGVy" }, CanvasNodeType.VideoCompose);
    for (const clicked of [control, output]) {
        const app = setup([shot, control, output]);
        const action = toolbarAction(clicked, app.canExtract(clicked), app.extract);
        assert.ok(action);
        await action.onClick();
        assert.deepEqual(JSON.parse(app.calls[0].init.body), { storageKey: "server:composed" });
        assert.deepEqual([app.originals, app.resolutions, app.proxies], [[], [], []]);
        const audio = app.nodesRef.current.find((item) => item.type === CanvasNodeType.Audio);
        assert.equal(app.connections[0].fromNodeId, output.id);
        assert.equal(edgeRules.canConnectCanvasNodes(control, audio), false);
        assert.equal(edgeRules.canConnectCanvasNodes(output, audio), true);
        assert.equal(audio.title, "finished 音频");
    }
    const missing = setup([control]);
    assert.equal(missing.canExtract(control), false);
    assert.equal(toolbarAction(control, missing.canExtract(control), missing.extract), undefined);
    await missing.extract(control);
    assert.equal(missing.calls.length, 0);
});

test("legacy composed output and ordinary stored output keep their own actual file references", async () => {
    const legacy = video("legacy", { composeOutputStorageKey: "server:legacy" }, CanvasNodeType.VideoCompose);
    const app = setup([legacy]);
    await app.extract(legacy);
    assert.deepEqual(JSON.parse(app.calls[0].init.body), { storageKey: "server:legacy" });
    assert.equal(app.connections[0].fromNodeId, legacy.id);
    const output = video("finished", { sequenceOutput: true, storageKey: "server:current-output" });
    const control = video("composer", { composeOutputNodeId: output.id, composeOutputStorageKey: "server:old-output" }, CanvasNodeType.VideoCompose);
    const current = setup([output, control]);
    await current.extract(control);
    assert.deepEqual(JSON.parse(current.calls[0].init.body), { storageKey: "server:current-output" });
});

test("local keys, blobs, data URLs and external videos still send real multipart input", async () => {
    for (const metadata of [{ storageKey: "local:video" }, { content: "blob:local-video" }, { content: "data:video/mp4;base64,dmlkZW8=" }, { content: "https://external.test/video.mov" }]) {
        const node = video("local", metadata);
        const app = setup([node]);
        await app.extract(node);
        assert.equal(app.calls.length, 1);
        assert.ok(app.calls[0].init.body instanceof FormData);
        assert.equal(await app.calls[0].init.body.get("file").text(), "local video bytes");
        assert.equal(app.originals.length, 1);
        assert.equal(app.nodesRef.current.filter((item) => item.type === CanvasNodeType.Audio).length, 1);
    }
});

test("extraction and upload failures never fall back or create an audio node", async () => {
    for (const stage of ["extraction", "upload"]) {
        const node = video("stored", { storageKey: "server:video" });
        const app = setup([node]);
        app[stage].error = stage === "extraction" ? "视频中没有音轨" : "音频上传失败";
        await app.extract(node);
        assert.deepEqual(app.nodesRef.current, [node]);
        assert.deepEqual(app.connections, []);
        assert.deepEqual(app.errors, [app[stage].error]);
        assert.deepEqual([app.originals, app.resolutions, app.proxies], [[], [], []]);
        assert.equal(app.uploads.length, stage === "extraction" ? 0 : 1);
    }
});

test("audio nodes are added only after the WAV upload has succeeded", async () => {
    const node = video("stored", { storageKey: "server:video" });
    const app = setup([node]);
    app.upload.wait = deferred();
    const pending = app.extract(node);
    await settle();
    assert.equal(app.uploads.length, 1);
    assert.deepEqual(app.nodesRef.current, [node]);
    assert.deepEqual(app.connections, []);
    app.upload.wait.resolve();
    await pending;
    assert.equal(app.nodesRef.current.length, 2);
    assert.equal(app.connections.length, 1);
});

test("account/session switches and canvas changes ignore late extraction and upload results", async () => {
    for (const stage of ["extraction", "upload"]) {
        for (const change of ["account", "same-account-session", "canvas"]) {
            const node = video("stored", { storageKey: "server:video" });
            const app = setup([node]);
            app[stage].wait = deferred();
            const pending = app.extract(node);
            await settle();
            if (change === "canvas") app.editorEpochRef.current += 1;
            else app.switchSession(change === "same-account-session" ? { token: "token-a", sessionVersion: 0, user: { id: "user-a" } } : {});
            app[stage].wait.resolve();
            await pending;
            assert.deepEqual(app.nodesRef.current, [node]);
            assert.deepEqual(app.connections, []);
            assert.deepEqual(app.errors, []);
            assert.deepEqual(app.successes, []);
            assert.equal(app.uploads.length, stage === "extraction" ? 0 : 1);
        }
    }
});

test("local file reads cannot upload an earlier session's bytes into a new session", async () => {
    const node = video("local", { content: "blob:local-video" });
    const app = setup([node]);
    app.extraction.readWait = deferred();
    const pending = app.extract(node);
    await settle();
    app.switchSession();
    app.extraction.readWait.resolve();
    await pending;
    assert.equal(app.calls.length, 0);
    assert.equal(app.uploads.length, 0);
    assert.deepEqual(app.nodesRef.current, [node]);
    assert.deepEqual(app.errors, []);
});
