import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("./wan3-video.ts", import.meta.url), "utf8").replace(/^import \{ normalizeSeedanceRatio \} from "@\/lib\/seedance-video";\n/m, "");
const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const exports = {};
new Function("exports", "normalizeSeedanceRatio", compiled)(exports, (value) => (value === "auto" ? "adaptive" : value));

test("Wan 3.0 resolution options are limited to 480p, 720p and 1080p", () => {
    assert.deepEqual(
        exports.wan3VideoResolutionOptions.map(({ value }) => value),
        ["480", "720", "1080"],
    );
    assert.equal(exports.isWan3VideoModel("wan3.0-video"), true);
    assert.equal(exports.isWan3VideoModel("wan3.0-video-prime"), true);
});

test("Wan 3.0 normalizes supported values and falls back for unsupported legacy values", () => {
    for (const [input, expected] of [
        ["480p", "480"],
        ["720", "720"],
        ["1080P", "1080"],
        ["2k", "720"],
        ["4K", "720"],
    ]) {
        assert.equal(exports.normalizeWan3ResolutionValue(input), expected);
        assert.equal(exports.normalizeWan3Resolution(input), `${expected}P`);
    }
});

test("video settings choose the restricted Wan 3.0 resolution options", () => {
    const settings = readFileSync(new URL("../components/video-settings-panel.tsx", import.meta.url), "utf8");
    const workbench = readFileSync(new URL("../app/(user)/video/page.tsx", import.meta.url), "utf8");
    assert.match(settings, /wan3Video \? wan3VideoResolutionOptions : resolutionButtonOptions/);
    assert.match(workbench, /isWan3VideoModel\(model\) \? wan3VideoResolutionOptions/);
});
