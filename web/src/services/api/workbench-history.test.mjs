import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const video = read("../../app/(user)/video/page.tsx");
const image = read("../../app/(user)/image/page.tsx");

test("initial history uses cache while refresh and business events fetch current server data", () => {
    for (const [page, kind] of [[image, "Image"], [video, "Video"]]) {
        assert.match(page, new RegExp(`loadAccount${kind}History\\(token, userId, true\\)`));
        assert.match(page, /preferCache = false/);
        assert.match(page, /currentToken, !preferCache/);
        assert.match(page, /active \|\| selected/);
        assert.match(page, /selected \? "opacity-100"/);
        assert.match(page, /--user-action-bg/);
    }
    const api = read("./generation-logs.ts");
    assert.match(api, /readHistoryCache/);
    assert.match(api, /invalidateHistoryCache/);
});

test("history record requests do not require a revision", () => {
    const api = read("./generation-logs.ts");
    assert.doesNotMatch(api, /Versioned|revision/);
    assert.match(api, /apiGet<T\[\]>/);
    assert.match(api, /apiPost<T\[\]>/);
    assert.match(api, /apiDelete</);
    const config = read("./user-config.ts");
    const history = config.slice(config.indexOf("export async function fetchUserImageHistory"),
        config.indexOf("export async function fetchUserAssetData"));
    assert.doesNotMatch(history, /Versioned|revision/);
});

test("workbenches have no global revision gate", () => {
    for (const page of [video, image]) {
        assert.doesNotMatch(page, /historyRevisionRef|historyNeedsRefresh|丢弃.*刷新|确认刷新后再生成/);
        assert.match(page, /assertHistorySession/);
        assert.match(page, /saveLogChainRef/);
    }
});

test("refresh does not reset the video editor or replace draft results", () => {
    const refresh = video.slice(video.indexOf("const loadAccountVideoHistory ="),
        video.indexOf("const historyErrorMessage ="));
    assert.doesNotMatch(refresh, /createSession\(|setPrompt\(|setReferences\(|setResults\(/);
    assert.match(refresh, /restorePendingLogResults\(normalizedLogs\)/);
    const imageRefresh = image.slice(image.indexOf("const loadAccountImageHistory ="),
        image.indexOf("const syncBackendImageTasks ="));
    assert.doesNotMatch(imageRefresh, /setHistoryEditorVersion|setPrompt\(|setReferences\(|confirmHistoryAction/);
    assert.match(imageRefresh, /item\.unsavedLog/);
});

test("history routes keep transactions without client CAS", () => {
    const routes = read("../../../../router/router.go");
    assert.doesNotMatch(routes, /BusinessRevision\("(?:image|video)-history"/);
    assert.equal((routes.match(/HistoryRecords\("(?:image|video)-history"/g) || []).length, 10);
    const handler = read("../../../../handler/business_revision.go");
    assert.match(handler, /businessResource\(resource, next, false\)/);
    assert.match(handler, /if write && versioned/);
    assert.match(handler, /repository\.BusinessResourceTransaction/);
});

test("task synchronization submits changed records rather than whole snapshots", () => {
    assert.match(video, /saveVideoGenerationLogs\(currentToken, changedLogs\.map\(serializeLog\)\)/);
    assert.match(image, /persistImageLogs\(changedLogs\)/);
});

test("persisted cards use selectable history cards and multi-image tasks keep one record", () => {
    assert.match(image, /const visibleResults = results.filter/);
    assert.match(video, /const visibleResults = results.filter/);
    const multi = image.slice(image.indexOf("function imageLogsFromTask("), image.indexOf("function imageLogFromTask("));
    assert.doesNotMatch(multi, /parentTaskId|urls.map/);
    assert.match(multi, /return \[imageLogFromTask/);
});

test("both direct and backend image requests save pending history before calling providers", () => {
    const direct = image.slice(image.indexOf("const runGenerationBatch ="), image.indexOf("const addResultsToReferences ="));
    assert.ok(direct.indexOf("persistImageLogs(pendingLogs)") >= 0);
    assert.ok(direct.indexOf("persistImageLogs(pendingLogs)") < direct.indexOf("await requestEdit"));
});
