import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import ts from "typescript";

const exports = {};
const source = readFileSync(new URL("./canvas-kinema-prompt.ts", import.meta.url), "utf8");
const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
new Function("exports", compiled)(exports);
const {
    IMAGE_PROMPT_VERSION, imagePromptKindLabels, imagePromptFields, compileImagePrompt,
    imagePromptAspect, imagePromptTemplate, imagePromptSemanticText,
    imagePromptResponseSchema, parseImagePromptResponse,
} = exports;
const parse = (value, kind = value.kind) => parseImagePromptResponse(JSON.stringify(value), kind);
const kinds = ["storyboard", "character", "prop", "scene", "topview"];

// These assertions exercise the real compiler rather than source-text implementation details.
test("character sheets preserve the portrait/front/back 40:30:30 identity contract", () => {
    const draft = {
        kind: "character", stylePrompt: "写实 3D CG 渲染", name: "守灯人", appearance: "高瘦成年人",
        silhouetteNotes: "不对称短披风", outfit: "蓝色高领外套", hair: "银色短发",
        role: "沉静守护者", visualRequirements: ["左眼琥珀色", "右手机械义肢"],
    };
    const prompt = compileImagePrompt(draft);
    for (const rule of ["40% : 30% : 30%", "锁骨以上正面肖像", "中区正面、右区背面", "嘴唇轻闭不露齿", "双手空手", "不佩戴", "等高等比例", "八头身", "单一纯色浅灰", "不出现色板色块", "不画任何竖向分隔线"]) {
        assert.ok(prompt.includes(rule), rule);
    }
    for (const authored of [draft.name, draft.appearance, draft.silhouetteNotes, draft.outfit, draft.hair, draft.role, ...draft.visualRequirements]) assert.ok(prompt.includes(authored));
    assert.ok(prompt.indexOf(draft.appearance) < prompt.indexOf("肖像与两个全身视图的五官"), "consistency tail follows author details");
    assert.ok(!prompt.includes("第一张是版式样板图"), "draft availability must not invent an attached template");
    assert.ok(!prompt.includes("纯机械构造"));
});

test("robot character sheets use mechanical identity instead of a human portrait", () => {
    const prompt = compileImagePrompt({ kind: "character", subjectKind: "robot", appearance: "白色流线机体" });
    for (const rule of ["头部正面大特写", "传感器视窗", "纯机械构造", "不是穿着装甲的人", "散热或推进构件", "头部结构、配色与装甲分件严格一致"]) assert.ok(prompt.includes(rule), rule);
    assert.ok(!prompt.includes("锁骨以上正面肖像"));
    assert.ok(!prompt.includes("发色瞳色与服装"));
});

test("layout templates are conditional and their medium never supplies project style", () => {
    for (const kind of ["character", "prop"]) {
        const draft = kind === "character"
            ? { kind, stylePrompt: "2D 手绘动画", name: "旅人" }
            : { kind, stylePrompt: "2D 手绘动画", name: "铜灯" };
        const without = compileImagePrompt(draft);
        const withTemplate = compileImagePrompt(draft, { hasTemplate: true, referenceRoles: [{ label: "@图片1", role: "版式样板" }] });
        assert.ok(!without.includes("第一张是版式样板图"));
        assert.ok(withTemplate.startsWith("2D 手绘动画，【参考图职责"));
        for (const rule of ["只准参考布局", "严禁参考、复刻或沿用", "素描不是本图媒介", "同一种媒介", "@图片1：版式样板"]) assert.ok(withTemplate.includes(rule));
        assert.ok(withTemplate.includes(kind === "character" ? "人台的脸型" : "下部三个细节框"));
    }
});

test("prop and weapon sheets retain three equal full views and three local details", () => {
    for (const propKind of ["prop", "weapon"]) {
        const prompt = compileImagePrompt({ kind: "prop", propKind, description: "细长铜制灯杖，磨损接缝与转轴清晰" });
        for (const rule of ["正面 / 侧面 / 背面", "等高等大横向并列", "横向一排三个局部细节框", "绝不被边缘裁切", "每个角度只画一次", "同一件物品", "细节框只画局部放大", "不模仿任何真实品牌", "不出现色板色块"]) assert.ok(prompt.includes(rule), rule);
        assert.ok(prompt.includes(propKind === "weapon" ? "武器设定图 weapon design sheet" : "道具设定图 prop design sheet"));
    }
});

test("scene keyframes are continuous empty establishing frames in default static state", () => {
    const prompt = compileImagePrompt({ kind: "scene", name: "旧站台", sceneDescription: "长凳与铁门", lighting: "傍晚左侧暖光" }, { hasTemplate: true });
    for (const rule of ["environment key frame", "广角建立镜头，无人物", "single full-bleed frame", "no inset panels", "no thumbnail strip", "前中远三层", "门窗关合", "可开合物件闭合", "无人无动作", "傍晚左侧暖光"]) assert.ok(prompt.includes(rule), rule);
    assert.ok(!prompt.includes("sheet"), "scene naming must not invite asset-sheet panels");
    assert.ok(!prompt.includes("版式样板图"));
});

test("topviews require the real scene reference and separate projection from style", () => {
    const draft = { kind: "topview", stylePrompt: "电影级 PBR 3D 渲染与浅景深", sceneDescription: "北侧入口，中央木桌，东侧双窗" };
    assert.throws(() => compileImagePrompt(draft), /必须附上对应场景基准图/);
    assert.throws(() => compileImagePrompt(draft, { referenceRoles: [{ label: "@图片1", role: "场景" }] }), /必须附上/);
    const prompt = compileImagePrompt(draft, { hasSceneReference: true, referenceRoles: [{ label: "@图片1", role: "选定场景基准图" }] });
    assert.ok(prompt.startsWith(`${draft.stylePrompt}，【画风职责`));
    for (const rule of ["只决定线条质感", "画风绝不决定观察方式", "第一张图是本场景基准图", "种类数量与相对方位", "不把构图旋转成俯视", "orthographic", "not isometric", "roofless cutaway", "1.2 米", "四分之一圆弧", "半米", "不画通行路径", "不画机位", "人物站位标记", "无文字、字母、数字", "北侧入口", "@图片1：选定场景基准图"]) assert.ok(prompt.includes(rule), rule);
    assert.ok(!prompt.includes("版式样板图"));
});

test("storyboards are one cinematic moment with all camera and performance fields", () => {
    const draft = {
        kind: "storyboard", stylePrompt: "胶片质感", subject: "守灯人", sceneDescription: "旧站台",
        action: "手指即将碰到铜灯", expression: "惊惧", composition: "门框引导视线",
        framing: "中近景", angle: "低机位", lens: "50mm", lighting: "左侧逆光", creativeNotes: "尘埃悬浮",
    };
    const prompt = compileImagePrompt(draft);
    for (const value of Object.values(draft).filter((value) => value !== "storyboard")) assert.ok(prompt.includes(value), value);
    for (const rule of ["单帧剧情画面", "不添加正文之外的人物", "角色设定表", "白底立绘拼贴", "多画格拼贴排版", "字幕", "画面文字", "水印"]) assert.ok(prompt.includes(rule), rule);
    assert.ok(!prompt.includes("以所附设定图为外观基准"));
    const referenced = compileImagePrompt(draft, { referenceRoles: [{ label: "@图片2", role: "守灯人角色设定" }, { label: "@图片4", role: "旧站台空间" }] });
    for (const rule of ["以所附设定图为外观基准", "绝不照搬排版版式", "同一个对象", "至多出现一次", "未出场角色与物件不要画入", "@图片2：守灯人角色设定", "@图片4：旧站台空间"]) assert.ok(referenced.includes(rule), rule);
    assert.ok(!referenced.includes("@图片1："), "actual numbering is not reconstructed or guessed");
});

test("author negatives precede safety floors and text terms deduplicate independently", () => {
    const prompt = compileImagePrompt({ kind: "storyboard", subject: "无人海岸", negative: "失焦、watermark、字幕" });
    const negative = prompt.split("。避免出现：")[1];
    assert.ok(negative.startsWith("失焦、watermark、字幕"));
    assert.equal((negative.match(/字幕/gu) || []).length, 1);
    assert.ok(!negative.includes("水印"), "English watermark already supplies its own term");
    assert.ok(negative.includes("画面文字"), "other missing terms must remain protected");
    assert.ok(negative.indexOf("画面文字") < negative.indexOf("角色设定表"));
    const customSheet = compileImagePrompt({ kind: "storyboard", subject: "海岸", negative: "不要 design sheet" });
    assert.ok(!customSheet.split("。避免出现：")[1].includes("角色设定表"));
});

test("type rules can be disabled without dropping authored image semantics", () => {
    const draft = { kind: "character", name: "守灯人", appearance: "银色短发", stylePrompt: "水彩" };
    const compiled = compileImagePrompt(draft, { includeTypeRules: false });
    assert.ok(compiled.includes("守灯人"));
    assert.ok(compiled.includes("银色短发"));
    assert.ok(compiled.includes("水彩"));
    assert.ok(!compiled.includes("40% : 30% : 30%"));
    assert.ok(compileImagePrompt(draft).includes("40% : 30% : 30%"));
});

test("semantic text retains author intent without compiler boilerplate or template state", () => {
    const draft = { kind: "character", name: "旅人", appearance: "红发", stylePrompt: "2D", negative: "模糊", visualRequirements: ["断眉"] };
    const semantic = imagePromptSemanticText(draft);
    for (const value of ["旅人", "红发", "2D", "模糊", "断眉"]) assert.ok(semantic.includes(value));
    for (const rule of ["40%", "八头身", "第一张", "角色设定图", "画面文字"]) assert.ok(!semantic.includes(rule));
    assert.equal(semantic, imagePromptSemanticText({ ...draft, templateIds: [imagePromptTemplate("character").id] }));
    assert.ok(compileImagePrompt(draft).includes("40%"));
});

test("aspect ratios and template availability follow Kinema's per-kind contracts", () => {
    assert.ok(IMAGE_PROMPT_VERSION);
    for (const kind of kinds) assert.ok(imagePromptKindLabels[kind]);
    assert.equal(imagePromptAspect("character", "9:16"), "16:9");
    assert.equal(imagePromptAspect("topview", "9:16"), "16:9");
    assert.equal(imagePromptAspect("prop", "9:16"), "1:1");
    assert.equal(imagePromptAspect("scene", "9:16"), "9:16");
    assert.equal(imagePromptAspect("storyboard", "9:16"), "9:16");
    assert.equal(imagePromptAspect("scene", ""), "16:9");
    for (const kind of ["storyboard", "scene", "topview"]) assert.equal(imagePromptTemplate(kind), null);
    for (const kind of ["character", "prop"]) {
        const template = imagePromptTemplate(kind);
        const bytes = readFileSync(new URL(`../../../../../public${template.url}`, import.meta.url));
        assert.deepEqual([...bytes.subarray(0, 8)], [137, 80, 78, 71, 13, 10, 26, 10]);
        assert.ok(bytes.readUInt32BE(16) > 256 && bytes.readUInt32BE(20) > 256, "real reference-sized PNG templates");
        assert.ok(template.id && template.label);
    }
    const attribution = readFileSync(new URL("../../../../../public/kinema/ATTRIBUTION.txt", import.meta.url), "utf8");
    assert.match(attribution, /BladeX/);
    assert.match(attribution, /AGPL-3\.0-or-later/);
    assert.match(readFileSync(new URL("../../../../../public/kinema/LICENSE", import.meta.url), "utf8"), /GNU AFFERO GENERAL PUBLIC LICENSE/);
});

test("per-kind assistant schemas and editable fields exclude unrelated concepts", () => {
    for (const kind of kinds) {
        const schema = imagePromptResponseSchema(kind);
        assert.equal(schema.additionalProperties, false);
        assert.equal(schema.properties.kind.const, kind);
        assert.deepEqual(schema.required, Object.keys(schema.properties));
        for (const field of imagePromptFields(kind)) assert.ok(schema.properties[field.key]);
    }
    assert.ok(!imagePromptResponseSchema("scene").properties.appearance);
    assert.ok(!imagePromptResponseSchema("topview").properties.lighting);
    assert.ok(!imagePromptResponseSchema("storyboard").properties.templateIds);
    assert.deepEqual(imagePromptResponseSchema("character").properties.subjectKind.enum, ["human", "animal", "robot", "creature", "other", null]);
});

test("parser accepts complete JSON or one fenced object and normalizes author whitespace", () => {
    const value = { kind: "character", name: "  旅人  ", subjectKind: "human", visualRequirements: [" 断眉 "], templateIds: [imagePromptTemplate("character").id] };
    const expected = { ...value, name: "旅人", visualRequirements: ["断眉"] };
    assert.deepEqual(parse(value), expected);
    assert.deepEqual(parseImagePromptResponse(`\n\`\`\`json\n${JSON.stringify(value)}\n\`\`\`\n`, "character"), expected);
    for (const value of [
        { kind: "storyboard", subject: "  海边  " }, { kind: "prop", description: "铜灯", propKind: "weapon" },
        { kind: "scene", sceneDescription: "旧站台", sceneAspect: "9:16" }, { kind: "topview", name: "旧站台" },
    ]) assert.equal(parse(value).kind, value.kind);
});

test("strict response schemas require all fields while nullable values normalize to omission", () => {
    const semanticFields = { storyboard: "subject", character: "appearance", prop: "description", scene: "sceneDescription", topview: "sceneDescription" };
    for (const kind of kinds) {
        const schema = imagePromptResponseSchema(kind);
        assert.equal(Object.hasOwn(schema, "anyOf"), false);
        const response = { kind };
        for (const [key, property] of Object.entries(schema.properties)) {
            assert.ok(schema.required.includes(key));
            if (key === "kind") {
                assert.equal(property.type, "string");
                continue;
            }
            assert.ok(Array.isArray(property.type) && property.type.includes("null"), `${kind}.${key} must allow null`);
            if (property.enum) assert.ok(property.enum.includes(null));
            response[key] = null;
        }
        assert.throws(() => parse(response), /缺少主体或场景描述/);
        response[semanticFields[kind]] = "  铜灯与旧站台  ";
        assert.deepEqual(parse(response), { kind, [semanticFields[kind]]: "铜灯与旧站台" });
        assert.throws(() => parse({ ...response, unknown: null }), /不支持/);
        assert.throws(() => parse({ ...response, [semanticFields[kind]]: " " }), /非空字符串/);
    }
    assert.throws(() => parse({ kind: "character", name: "旅人", action: null }), /不支持/);
    assert.throws(() => parse({ kind: "storyboard", subject: "海岸", templateIds: null }), /不支持/);
});

test("parser rejects unknown, cross-kind, mistyped, empty and invalid enum fields", () => {
    const invalid = [
        { kind: "character" }, { kind: "character", stylePrompt: "2D" },
        { kind: "character", appearance: " " }, { kind: "character", appearance: null },
        { kind: "character", appearance: 7 }, { kind: "character", name: "旅人", unknown: "x" },
        { kind: "character", name: "旅人", action: "跑步" }, { kind: "character", name: "旅人", lighting: "逆光" },
        { kind: "character", name: "旅人", negative: "" }, { kind: "character", name: "旅人", subjectKind: "android" },
        { kind: "character", name: "旅人", visualRequirements: "断眉" },
        { kind: "character", name: "旅人", visualRequirements: [] },
        { kind: "character", name: "旅人", visualRequirements: ["断眉", " "] },
        { kind: "character", name: "旅人", visualRequirements: ["断眉", " 断眉 "] },
        { kind: "character", name: "旅人", templateIds: [] },
        { kind: "character", name: "旅人", templateIds: [imagePromptTemplate("prop").id] },
        { kind: "prop", name: "铜灯", propKind: "sword" }, { kind: "prop", name: "铜灯", subjectKind: "human" },
        { kind: "scene", name: "站台", sceneAspect: "16:0" }, { kind: "scene", name: "站台", templateIds: ["x"] },
        { kind: "topview", name: "站台", sceneAspect: "9:16" }, { kind: "topview", name: "站台", lighting: "硬光" },
        { kind: "storyboard", subject: "海岸", appearance: "红发" },
    ];
    for (const value of invalid) assert.throws(() => parse(value), JSON.stringify(value));
    assert.throws(() => parseImagePromptResponse('{"kind":"prop","name":"铜灯"}', "character"));
    assert.throws(() => parseImagePromptResponse('{"name":"旅人"}', "character"));
    for (const raw of ["", " ", "null", "[]", "true", "\"旅人\"", "{", 'Here is JSON: {"kind":"character","name":"旅人"}', '```json\n{"kind":"character","name":"旅人"}\n```\nextra']) {
        assert.throws(() => parseImagePromptResponse(raw, "character"), raw);
    }
});
