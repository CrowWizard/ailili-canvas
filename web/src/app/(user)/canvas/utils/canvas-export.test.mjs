import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const state = {}, graph = {};
new Function("exports", ts.transpileModule(readFileSync(new URL("./canvas-project-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(state);
new Function("exports", "require", ts.transpileModule(readFileSync(new URL("./canvas-graph-state.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText)(graph, () => state);

const compiled = ts.transpileModule(readFileSync(new URL("./canvas-export.ts", import.meta.url), "utf8"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;

function setup({ missingMedia = false, onDownload = () => {} } = {}) {
    const downloads = [], uploads = [];
    let entries;
    const session = { token: "t", user: { id: "u" }, sessionId: "s", sessionVersion: 1,
        requireLogin: () => "t" };
    const deps = {
        "file-saver": { saveAs() {} }, "@/lib/auth-required": { StaleSessionError: class extends Error {} },
        "@/stores/use-user-store": { useUserStore: { getState: () => session } },
        "@/lib/zip": { createZip: async (files) => { entries = files; return new Blob(); } },
        "./canvas-graph-state": graph,
        "@/services/file-storage": {
            getMediaBlob: async (key) => { downloads.push(key); onDownload(session);
                return missingMedia ? null : new Blob([key], { type: "audio/mpeg" }); },
            uploadMediaFile: async () => { const id = `uploaded-${uploads.length}`; uploads.push(id);
                return { storageKey: `server:${id}`, url: `/api/files/${id}/content` }; },
        },
        "@/services/image-storage": { getImageBlob() { throw new Error("unexpected local image"); },
            uploadImage: async () => { const id = `uploaded-${uploads.length}`; uploads.push(id);
                return { storageKey: `server:${id}`, url: `/api/files/${id}/content` }; } },
        "@/lib/storage-media": { stableStorageMedia: (value) => value,
            storageMediaId: (_key, value) => value?.startsWith("/api/files/") ? value.split("/")[3] : "" },
    };
    const api = {};
    new Function("require", "exports", compiled)((name) => { assert.ok(deps[name], name); return deps[name]; }, api);
    return { api, downloads, uploads, entries: () => entries };
}

function fixture() {
    return { id: "p", graphVersion: 1, nodes: [{ id: "n", type: "image", metadata: {
        content: "/api/files/displayed/content", storageKey: "server:displayed" } }], connections: [],
        graphState: { nodes: [{ id: "n", contentJson: "{}" }], edges: [],
            configJson: '{"reference":"server:config","prompt":"unchanged"}',
            attempts: [{ id: "paid-task", billingId: "bill" }], outputs: [{ id: "output", storageObjectId: "displayed" }] } };
}

test("relational archive includes config media but excludes authoritative task and graph row snapshots", async () => {
    const harness = setup();
    const project = fixture();
    const before = structuredClone(project);
    await harness.api.exportCanvasProjects([project]);
    assert.deepEqual(harness.downloads.sort(), ["server:config", "server:displayed"]);
    const data = JSON.parse(harness.entries().find((entry) => entry.name === "projects.json").data);
    assert.equal(data.projects[0].project.graphState.attempts, undefined);
    assert.equal(data.projects[0].project.graphState.outputs, undefined);
    assert.equal(data.projects[0].project.graphState.nodes, undefined);
    assert.equal(data.projects[0].project.graphState.configJson, project.graphState.configJson);
    assert.deepEqual(project, before);
});

test("relational archives remove projected task pointers, sessions and pending execution but retain confirmed files", async () => {
    const harness = setup();
    const project = fixture();
    Object.assign(project, { runtimeRevision: 12, chatSessions: [{ lastRunId: "run" }],
        activeChatId: "chat", pendingAgentRequest: { prompt: "must not execute" } });
    Object.assign(project.nodes[0], { currentAttemptId: "paid-task" });
    Object.assign(project.nodes[0].metadata, { status: "loading", imageTaskId: "paid-task",
        imageOperation: { taskId: "operation-task" }, naturalWidth: 640, naturalHeight: 480 });
    await harness.api.exportCanvasProjects([project]);
    const archive = JSON.parse(harness.entries().find((entry) => entry.name === "projects.json").data).projects[0].project;
    assert.equal(archive.nodes[0].currentAttemptId, undefined);
    assert.equal(archive.nodes[0].metadata.status, undefined);
    assert.equal(archive.nodes[0].metadata.imageTaskId, undefined);
    assert.equal(archive.nodes[0].metadata.imageOperation, undefined);
    assert.equal(archive.nodes[0].metadata.storageKey, "server:displayed");
    assert.equal(archive.nodes[0].metadata.naturalWidth, 640);
    assert.equal(archive.runtimeRevision, 0);
    assert.deepEqual(archive.chatSessions, []);
    assert.equal(archive.activeChatId, null);
    assert.equal(archive.pendingAgentRequest, undefined);
});

test("archive export fails instead of silently producing an incomplete media package", async () => {
    const harness = setup({ missingMedia: true });
    await assert.rejects(harness.api.exportCanvasProjects([fixture()]), /媒体/);
    assert.equal(harness.entries(), undefined);
});

test("archive export never publishes a package after an account session change", async () => {
    const harness = setup({ onDownload: (session) => session.sessionVersion++ });
    await assert.rejects(harness.api.exportCanvasProjects([fixture()]));
    assert.equal(harness.entries(), undefined);
});

test("archive media in edge config JSON is collected and remapped without interpreting prompt JSON", async () => {
    const harness = setup();
    const project = fixture();
    project.connections = [{ id: "edge", fromNodeId: "n", toNodeId: "other",
        configJson: '{"storageKey":"server:edge","prompt":"server:edge"}' }];
    await harness.api.exportCanvasProjects([project]);
    assert.ok(harness.downloads.includes("server:edge"));
    const data = JSON.parse(harness.entries().find((entry) => entry.name === "projects.json").data);
    const zip = new Map(data.projects[0].files.map((file) => [file.path, new Blob(["media"])]));
    const [restored] = await harness.api.restoreCanvasArchiveMedia(data, zip);
    const edge = JSON.parse(restored.connections[0].configJson);
    assert.ok(edge.storageKey.startsWith("server:uploaded-"));
    assert.equal(edge.prompt, "server:edge");
});

test("relational archive restore rewrites media inside config JSON without changing prompt text", async () => {
    const harness = setup();
    const data = { projects: [{ project: fixture(), files: [{ storageKey: "server:config", path: "config.mp3",
        mimeType: "audio/mpeg", bytes: 1 }, { storageKey: "server:displayed", path: "image.png", mimeType: "image/png", bytes: 1 }] }] };
    const zip = new Map([["config.mp3", new Blob(["a"])], ["image.png", new Blob(["b"])]]);
    const [project] = await harness.api.restoreCanvasArchiveMedia(data, zip);
    const config = JSON.parse(project.graphState.configJson);
    assert.equal(config.reference, "server:uploaded-0");
    assert.equal(config.prompt, "unchanged");
    assert.equal(project.nodes[0].metadata.storageKey, "server:uploaded-1");
    assert.equal(project.nodes[0].metadata.content, "/api/files/uploaded-1/content");
    assert.equal(project.graphState.attempts, undefined);
    assert.equal(project.graphState.outputs, undefined);
});

test("archive restore rejects missing referenced media before uploading any file", async () => {
    const harness = setup();
    const data = { projects: [{ project: fixture(), files: [{ storageKey: "server:displayed", path: "image.png",
        mimeType: "image/png", bytes: 1 }] }] };
    await assert.rejects(harness.api.restoreCanvasArchiveMedia(data,
        new Map([["image.png", new Blob(["image"])]])), /媒体/);
    assert.deepEqual(harness.uploads, []);
});

test("archive restore rejects malformed config JSON before uploading media", async () => {
    const harness = setup();
    const project = fixture();
    project.graphState.configJson = "{";
    const data = { projects: [{ project, files: [{ storageKey: "server:displayed", path: "image.png",
        mimeType: "image/png", bytes: 1 }] }] };
    await assert.rejects(harness.api.restoreCanvasArchiveMedia(data,
        new Map([["image.png", new Blob(["image"])]])));
    assert.deepEqual(harness.uploads, []);
});

test("archive restores subtitle and download URLs together with their independent storage keys", async () => {
    const harness = setup();
    const project = fixture();
    Object.assign(project.nodes[0].metadata, {
        subtitleUrl: "/api/files/subtitle/content", subtitleStorageKey: "server:subtitle",
        downloadUrl: "/api/files/download/content", downloadStorageKey: "server:download",
    });
    await harness.api.exportCanvasProjects([project]);
    const data = JSON.parse(harness.entries().find((entry) => entry.name === "projects.json").data);
    const zip = new Map(data.projects[0].files.map((file) => [file.path, new Blob(["media"])]));
    const [restored] = await harness.api.restoreCanvasArchiveMedia(data, zip);
    const metadata = restored.nodes[0].metadata;
    assert.equal(metadata.subtitleUrl, `/api/files/${metadata.subtitleStorageKey.slice(7)}/content`);
    assert.equal(metadata.downloadUrl, `/api/files/${metadata.downloadStorageKey.slice(7)}/content`);
    assert.notEqual(metadata.subtitleStorageKey, metadata.downloadStorageKey);
});
