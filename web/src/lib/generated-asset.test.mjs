import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

test("generated assets match result identity or stable media without matching unrelated results", () => {
    const api = {};
    const source = ts.transpileModule(readFileSync(new URL("./generated-asset.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS },
    }).outputText;
    new Function("exports", source)(api);
    const asset = { kind: "image", metadata: { generationResultId: "result" }, data: { storageKey: "server:file", dataUrl: "/file" } };
    assert.equal(api.isGeneratedAssetSaved([asset], "image", { id: "result" }), true);
    assert.equal(api.isGeneratedAssetSaved([asset], "image", { id: "other", storageKey: "server:file" }), true);
    assert.equal(api.isGeneratedAssetSaved([asset], "video", { id: "result" }), false);
    assert.equal(api.isGeneratedAssetSaved([asset], "image", { id: "other" }), false);
    assert.equal(api.isGeneratedAssetSaved([asset], "image", { id: "other", dataUrl: "/file" }), true);
});

test("workbench actions remove manual sync and expose tooltips and duplicate guards", () => {
    for (const kind of ["image", "video"]) {
        const source = readFileSync(new URL(`../app/(user)/${kind}/page.tsx`, import.meta.url), "utf8");
        assert.equal(source.includes('aria-label="同步到云端存储"'), false);
        assert.equal(source.includes('<Tooltip title="下载"'), true);
        for (const line of source.split("\n").filter((line) => line.includes('<Tooltip title="下载"'))) {
            assert.equal(line.trim().endsWith("/></Tooltip>"), true);
            assert.equal(line.includes("/></Tooltip>}"), false);
        }
        assert.equal(source.includes("SaveGeneratedAssetButton"), true);
        assert.equal(source.includes("generationResultId:"), true);
        assert.equal(source.includes("onSync"), false);
    }
    const store = readFileSync(new URL("../stores/use-asset-store.ts", import.meta.url), "utf8");
    assert.equal(store.includes("isGeneratedAssetSaved(assets"), true);
});
