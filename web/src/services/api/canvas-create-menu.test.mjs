import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("canvas creation options use standard compact menu density", () => {
    const source = readFileSync(new URL("../../app/(user)/canvas/[id]/canvas-client-page.tsx", import.meta.url), "utf8");
    const option = source.slice(source.indexOf("function ConnectionCreateOption("), source.indexOf("function NodeCreateMenu("));
    assert.match(option, /flex h-8 w-full/);
    assert.match(option, /text-xs/);
    assert.doesNotMatch(option, /h-16|size-11|text-base|mt-1 block/);
    assert.match(option, /title=\{description\}/);
    const menus = source.slice(source.indexOf("function ConnectionCreateMenu("), source.indexOf("function InfiniteCanvasPage("));
    assert.equal((menus.match(/w-52 rounded-lg border p-1\.5/g) || []).length, 2);
});
