import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

test("showcase API exposes price and account clone destination", () => {
    const api = read("./showcase.ts");
    assert.match(api, /price\??:\s*number/);
    assert.match(api, /clonedProjectId\??:\s*string/);
    const input = api.slice(api.indexOf("export type PublishShowcaseInput"));
    assert.match(input, /price\??:\s*number/);
});

test("gallery no longer owns the publish dialog", () => {
    const page = read("../../app/(user)/showcase/page.tsx");
    assert.doesNotMatch(page, /PublishShowcaseDialog|openPublish|publishOpen/);
});

test("public personalized query caches are account scoped", () => {
    const gallery = read("../../app/(user)/showcase/components/ShowcaseGallery.tsx");
    const detail = read("../../app/(user)/showcase/page.tsx");
    for (const source of [gallery, detail]) {
        const key = source.slice(source.indexOf("queryKey:"), source.indexOf("queryFn:"));
        assert.match(key, /user\??\.id|userId/);
        assert.match(key, /sessionVersion/);
    }
});

test("publish dialog carries source media and an explicit zero-default price", () => {
    const dialog = read("../../app/(user)/showcase/components/PublishShowcaseDialog.tsx");
    assert.match(dialog, /\[price,\s*setPrice\]\s*=\s*useState(?:<number>)?\(0\)/);
    assert.match(dialog, /InputNumber/);
    assert.match(dialog, /source\??\s*:/);
    assert.match(dialog, /source\??\.objectId/);
});

test("creative surfaces expose publish actions for their current source", () => {
    for (const path of ["image/page.tsx", "video/page.tsx", "canvas/[id]/canvas-client-page.tsx"]) {
        const source = read(`../../app/(user)/${path}`);
        assert.ok(source.includes("<PublishShowcaseButton"), `${path} lacks publish action`);
    }
});
