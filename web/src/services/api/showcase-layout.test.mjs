import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("showcase details give the viewer full space and float metadata and actions inside it", () => {
    const base = new URL("../../app/(user)/showcase/", import.meta.url);
    const page = readFileSync(new URL("page.tsx", base), "utf8");
    const css = readFileSync(new URL("showcase.module.css", base), "utf8");
    const section = page.indexOf('<section className={styles.viewerSection}');
    assert.ok(section >= 0 && section < page.indexOf('<header className={styles.detailHeader}'));
    assert.ok(page.includes('data-detail={Boolean(id && work)}'));
    assert.match(css, /\.detailHeader\s*\{[^}]*position:\s*absolute/s);
    assert.match(css, /\.page\[data-detail="true"\] \.pageContent\s*\{[^}]*height:\s*100%/s);
    assert.match(css, /\.returnButton\s*\{[^}]*pointer-events:\s*auto/s);
});

test("return stays above metadata and all actions share the canvas bottom dock", () => {
    const base = new URL("../../app/(user)/", import.meta.url);
    const page = readFileSync(new URL("showcase/page.tsx", base), "utf8");
    const viewer = readFileSync(new URL("canvas/components/read-only-canvas.tsx", base), "utf8");
    assert.ok(page.includes('className={styles.returnButton}'));
    assert.ok(!page.includes('返回首页'));
    assert.ok(page.includes('footerActions={'));
    assert.ok(viewer.includes('className={styles.bottomDock}'));
    assert.ok(viewer.includes('{footerActions}'));
});
