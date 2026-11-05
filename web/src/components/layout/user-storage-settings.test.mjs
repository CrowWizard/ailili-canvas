import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const source = readFileSync(new URL("./user-storage-settings.tsx", import.meta.url), "utf8");
const ast = ts.createSourceFile("storage.tsx", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const functions = ["StorageFiles", "StorageProjects", "UserStorageSettings", "StorageTotal", "CanvasStorageFiles"];
const declarations = ast.statements.filter((node) => ts.isFunctionDeclaration(node) && functions.includes(node.name?.text));
const tabs = ast.statements.find((node) => ts.isVariableStatement(node) && node.getText(ast).includes("const storageTabs"));
const code = ts.transpileModule(`${tabs.getText(ast)}\n${declarations.map((node) => node.getText(ast)).join("\n")}
exports.components = { StorageFiles, StorageProjects, UserStorageSettings };`, { compilerOptions: {
    module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX,
} }).outputText;
const jsx = (type, props, key) => ({ type, props, key });
function setup(active = "canvas") {
    const queries = [];
    const account = { token: "token", user: { id: "owner" }, sessionVersion: 7 };
    const deps = {
        useState: (value) => [typeof value === "string" ? active : value, () => {}], useEffect() {},
        useQuery: (query) => { queries.push(query); return { isPending: false, data: [] }; },
        useQueryClient: () => ({}), useRouter: () => ({}),
        useUserStore: (select) => select(account), useUserSettingsStore: (select) => select({ close() {} }),
        useStorageUsageStore: (select) => select({ load() {}, cleanupOrphans() {} }),
        useThemeStore: (select) => select({ theme: "light" }), canvasThemes: { light: { node: {} } },
        App: { useApp: () => ({ message: {} }) }, Button: "button", Modal: "modal", Tabs: "tabs",
        Pagination: "pagination", Table: "table", Link: "link", Popconfirm: "confirm",
        StorageFileTable: "files", StorageFilePreview: "preview", sizeLabel: String,
        getStorageCategories() {}, getStorageFiles() {}, getStorageProjects() {},
    };
    const result = {};
    new Function("require", "exports", ...Object.keys(deps), code)(() => ({ jsx, jsxs: jsx, Fragment: "fragment" }),
        result, ...Object.values(deps));
    return { ...result.components, queries };
}
function find(node, type) {
    if (!node || typeof node !== "object") return undefined;
    if (node.type === type) return node;
    const children = node.props?.children;
    for (const child of Array.isArray(children) ? children : [children]) {
        const match = find(child, type);
        if (match) return match;
    }
}

test("storage tabs render detail components for only the active category", () => {
    for (const active of ["canvas", "assets", "images", "videos", "showcase", "other", "orphans"]) {
        const h = setup(active);
        const tree = h.UserStorageSettings();
        const tabs = find(tree, "tabs");
        assert.deepEqual(tabs.props.items.filter((item) => item.children).map((item) => item.key), [active]);
        assert.deepEqual(h.queries.map((query) => query.queryKey), [["storage-categories", "owner", 7]]);
    }
});

test("collapsed project rows unmount file readers and every query includes account, session and page", () => {
    const h = setup();
    const table = h.StorageProjects({ onPreview() {}, onNavigate() {} });
    const render = table.props.expandable.expandedRowRender;
    assert.equal(render({ id: "project" }, 0, 0, false), null);
    const expanded = render({ id: "project" }, 0, 0, true);
    assert.equal(expanded.props.projectId, "project");
    assert.equal(h.queries.length, 1);
    h.StorageFiles(expanded.props);
    assert.deepEqual(h.queries.map((query) => query.queryKey), [
        ["storage-details", "owner", 7, "projects", 1],
        ["storage-details", "owner", 7, undefined, "project", 1],
    ]);
});
