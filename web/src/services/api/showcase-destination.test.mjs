import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

test("cloned destinations and labels follow the published work type", () => {
    const source = ts.transpileModule(readFileSync(new URL("./showcase.ts", import.meta.url), "utf8"), {
        compilerOptions: { module: ts.ModuleKind.CommonJS },
    }).outputText;
    const api = {};
    new Function("require", "exports", source)(() => ({}), api);
    for (const type of ["image", "video", "canvas"]) {
        assert.equal(api.showcaseCloneDestination(type, "a b"), `/${type}?id=a%20b`);
        const work = { type, clonedProjectId: type === "canvas" ? "p" : undefined,
            clonedLogId: type === "canvas" ? undefined : "log" };
        assert.equal(api.showcaseCloneLabel(work), type === "canvas" ? "打开已克隆画布"
            : type === "image" ? "打开已克隆图片" : "打开已克隆视频");
    }
});
