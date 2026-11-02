import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

test("visitor pages keep their content and intercept interactions instead of replacing the page", () => {
    const layout = read("../../app/(user)/layout.tsx");
    assert.equal(layout.includes("请先登录后使用此功能"), false);
    assert.ok(layout.includes("onPointerDownCapture"));
    assert.ok(layout.includes("onKeyDownCapture"));
    assert.ok(layout.includes("onBeforeInputCapture"));
    assert.ok(layout.includes("sessionVersion"));
});

test("video cards do not display storage source tags", () => {
    const video = read("../../app/(user)/video/page.tsx");
    assert.equal(video.includes("VideoSourceTag"), false);
    assert.equal(video.includes("本地缓存"), false);
});

test("history delete buttons use solid primary styling", () => {
    for (const kind of ["image", "video"]) {
        const page = read(`../../app/(user)/${kind}/page.tsx`);
        const history = page.slice(page.indexOf("function HistoryLogCard"));
        const button = history.slice(history.indexOf('<Button aria-label="删除"'), history.indexOf('<Button aria-label="删除"') + 400);
        assert.ok(button.includes('type="primary"'));
        assert.equal(button.includes("danger"), false);
        assert.equal(button.includes("!bg-transparent"), false);
    }
});
