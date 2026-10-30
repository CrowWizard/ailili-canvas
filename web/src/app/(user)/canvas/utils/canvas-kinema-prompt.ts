// Adapted from Kinema by BladeX (https://bladex.cn), Copyright (C) 2018-2099.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Sources: engine/kinema/sheets.py and engine/kinema/pipeline/prompts.py.
// Attribution and license: web/public/kinema/ATTRIBUTION.txt and LICENSE.

export type CanvasImagePromptKind = "storyboard" | "character" | "prop" | "scene" | "topview";

export interface CanvasImagePromptDraft {
    kind: CanvasImagePromptKind;
    stylePrompt?: string;
    subject?: string;
    action?: string;
    expression?: string;
    composition?: string;
    framing?: string;
    angle?: string;
    lens?: string;
    lighting?: string;
    creativeNotes?: string;
    negative?: string;
    appearance?: string;
    silhouetteNotes?: string;
    role?: string;
    outfit?: string;
    hair?: string;
    name?: string;
    description?: string;
    sceneDescription?: string;
    sceneAspect?: string;
    visualRequirements?: string[];
    subjectKind?: "human" | "animal" | "robot" | "creature" | "other";
    propKind?: "prop" | "weapon";
    templateIds?: string[];
}

export interface CanvasImagePromptContext {
    hasTemplate?: boolean;
    includeTypeRules?: boolean;
    referenceRoles?: { label: string; role: string }[];
    hasSceneReference?: boolean;
}

type TextField = { key: keyof CanvasImagePromptDraft; label: string };
export const IMAGE_PROMPT_VERSION = "kinema-1";
export const imagePromptKindLabels: Record<CanvasImagePromptKind, string> = {
    storyboard: "分镜画面", character: "角色设定图", prop: "道具／武器设定图", scene: "场景基准图", topview: "场景俯视布局图",
};
const commonFields: readonly TextField[] = [
    { key: "stylePrompt", label: "画风与媒介" },
];
const tailFields: readonly TextField[] = [
    { key: "creativeNotes", label: "创作补充" }, { key: "negative", label: "避免出现" },
];
const fields: Record<CanvasImagePromptKind, readonly TextField[]> = {
    storyboard: [...commonFields,
        { key: "subject", label: "主体" }, { key: "sceneDescription", label: "场景" },
        { key: "action", label: "动作瞬间" }, { key: "expression", label: "情绪与神态" },
        { key: "composition", label: "构图" }, { key: "framing", label: "景别" },
        { key: "angle", label: "机位角度" }, { key: "lens", label: "焦段" },
        { key: "lighting", label: "光线" }, ...tailFields],
    character: [...commonFields,
        { key: "name", label: "角色名称" }, { key: "appearance", label: "外观" },
        { key: "silhouetteNotes", label: "剪影辨识度要点" }, { key: "role", label: "角色定位与气质" },
        { key: "outfit", label: "服装／登记穿戴" }, { key: "hair", label: "发型／头部特征" }, ...tailFields],
    prop: [...commonFields, { key: "name", label: "物件名称" }, { key: "description", label: "形制、材质与工艺" }, ...tailFields],
    scene: [...commonFields, { key: "name", label: "场景名称" }, { key: "sceneDescription", label: "空间与陈设" },
        { key: "lighting", label: "主光方向与时段氛围" }, ...tailFields],
    topview: [...commonFields, { key: "name", label: "场景名称" }, { key: "sceneDescription", label: "空间与陈设" }, ...tailFields],
};

export function imagePromptFields(kind: CanvasImagePromptKind): readonly TextField[] {
    return fields[kind];
}

const templates = {
    character: { id: "kinema-character-v1", url: "/kinema/char_template.png", label: "角色三区版式样板" },
    prop: { id: "kinema-prop-v1", url: "/kinema/prop_template.png", label: "道具三视版式样板" },
} as const;

export function imagePromptTemplate(kind: CanvasImagePromptKind): { id: string; url: string; label: string } | null {
    return kind === "character" || kind === "prop" ? templates[kind] : null;
}

export function imagePromptAspect(kind: CanvasImagePromptKind, projectAspect: string): string {
    if (kind === "character" || kind === "topview") return "16:9";
    if (kind === "prop") return "1:1";
    return projectAspect.trim() || "16:9";
}

function join(parts: (string | undefined | false)[]): string {
    return parts.map((part) => (part || "").trim().replace(/[，、；;,]+$/u, "")).filter(Boolean).join("，");
}

function authorParts(draft: CanvasImagePromptDraft, includeStyle: boolean, includeNegative: boolean): string[] {
    const parts: string[] = [];
    for (const field of fields[draft.kind]) {
        if ((!includeStyle && field.key === "stylePrompt") || (!includeNegative && field.key === "negative")) continue;
        const value = draft[field.key];
        if (typeof value === "string" && value.trim()) parts.push(`${field.label}：${value.trim()}`);
    }
    if (draft.kind === "character" && draft.visualRequirements?.length) {
        parts.push(`必须画出的视觉特征：${draft.visualRequirements.map((value) => value.trim()).filter(Boolean).join("；")}`);
    }
    return parts;
}

/** Author text only: stable for applying a draft and detecting subsequent manual edits. */
export function imagePromptSemanticText(draft: CanvasImagePromptDraft): string {
    return authorParts(draft, true, true).join("\n");
}

function templateRole(kind: "character" | "prop"): string {
    return join([
        "【参考图职责·务必严格区分】所附参考图中的第一张是版式样板图，唯一用途是对齐版面分区、各区的位置与比例关系——只准参考布局",
        "样板的画风、笔触、上色方式、配色、人物与物件一律与本图无关，严禁参考、复刻或沿用；本图画风只以开头的风格描述为准，内容只以下文描述的对象为准",
        kind === "character" && "尤其是样板上人台的脸型、五官、发型、性别、年龄感、体型胖瘦，一律只按下文角色描述画，一笔都不许从样板取材；可以且只可以对齐其水平定位线高度：胯线落在头顶到脚底的正中或略高于正中",
        "样板中的线稿轮廓、空框与占位图形只是纯图形版式占位，不是成品内容，绝不原样复刻",
        kind === "character"
            ? "左区肖像槽位填入该角色的锁骨以上正面特写，中区与右区分别填入他的正面与背面全身立像"
            : "上部三视槽位填入该物件摆正的整体全貌，下部三个细节框填入它的局部放大",
        "整张图不生成标题、简介、信息栏、编号、尺寸数字、色号或任何其他文字；样板是纯图片版面结构示意图，不是画风垫图或内容参考",
        "尤其是媒介维度：样板是黑白铅笔素描，素描不是本图媒介，绝不把成品画成线稿、素描、涂鸦或未上色草图；本图媒介只由开头风格描述里的媒介词决定，与项目其余角色、场景、道具、分镜和封面保持同一种媒介与同一套画风语言，绝不一张 2D 一张 3D",
    ]);
}

const figureProportions = "全身立像按八头身标准人体比例绘制（eight-head canon）：头顶到下巴 1 头，下巴到乳线 1 头，乳线到脐 1 头，脐到胯线 1 头，胯线到膝 2 头，膝到脚底 2 头；胯线正落在全高正中，可略高绝不可低，肩线在头顶下约一又四分之一头，颈根到胯线的躯干与腿长约 3:4，腿长占全高一半，绝不画成长躯干短腿（角色显式设定儿童、Q 版等特殊体型时按设定执行）";

function characterRules(robot: boolean): string[] {
    return [
        "角色设定图 character model sheet，动画工业定稿版式，一张表锁死同一角色全部视觉锚点",
        figureProportions,
        "横向三个内容区，宽度比例约 40% : 30% : 30%，三区各自居中、内容互不重叠，只由统一留白与对齐关系分区，不画任何竖向分隔线、竖线或实线栏框",
        robot
            ? "左区约四成：头部正面大特写，正对镜头、左右严格对称，不做四分之三侧转、不俯不仰，朝向与中区一致；头部、颈部机械关节与肩甲上缘完整可见，肩甲上缘以下不出现躯干或完整臂部，头顶留约本区高度一成空白；放大展示头部装甲分件、传感器视窗或光学件、接缝、材质与磨损；整台机体是纯机械构造，头部是机体本身的一部分，没有皮肤、头发或人类五官，不是穿着装甲的人"
            : "左区约四成：锁骨以上正面肖像大特写，中性自然表情、嘴唇轻闭不露齿、不做夸张笑容；头部、颈部与锁骨完整可见，锁骨以下不出现胸部、躯干或完整肩臂；肖像与全身像穿相同服装，领口、衣领与截到的肩线照常入画，绝不裸肩、裸上身或只悬一圈衣领；头顶留约本区高度一成空白，放大展示五官结构、眼型、瞳色高光、眉形、发际线、发流与肤质",
        "中区正面、右区背面，各居中放同一角色的一个全身立像；两像同一地平线、底部对齐、等高等比例，高度约占本区八成五，脚底留地面空白；两像之间间距与各自到画面外缘留白目视相等，不加竖线、分割线或标题文字",
        robot
            ? "中性 A 字站姿，双臂微离躯干露出完整剪影；机体完整、双手空手，不持握、不背挂任何武器或外挂装备，武器与外挂走独立设定图；装甲分件、配色与体积结构逐视图完整交代，背面如实交代后背装甲、散热或推进构件与管线"
            : "中性 A 字站姿，双臂微离躯干露出完整剪影，面部与肖像同为中性放松表情；仅穿戴完整服装、双手空手，不持握、不佩戴、不背挂任何武器或道具，武器与随身物件走独立设定图；服装衣纹、配色与体积结构逐视图交代完整，背面如实交代后背服装结构、发型背面与披风等背部服饰",
    ];
}

function characterTail(robot: boolean): string[] {
    return [
        robot
            ? "肖像与两个全身视图的头部结构、配色与装甲分件严格一致，两个全身视图头身比与体型完全一致"
            : "肖像与两个全身视图的五官、发色瞳色与服装（含衣领与领口）严格一致，两个全身视图头身比与体型完全一致",
        "线条干净利落，上色平整考究；正交平视，均匀漫射柔光无投影，单一纯色浅灰无缝底、无渐变，不加地台、投影盘、网格或标尺；疏朗留白，信息密度高而不乱，无场景干扰",
        "不出现色板色块、细节小格或任何局部放大小图；完整纯图片设定图，禁止任何文字、标题、简介、信息栏、编号、数字、logo、水印或签名",
    ];
}

function propRules(weapon: boolean): string[] {
    return [
        weapon ? "武器设定图 weapon design sheet" : "道具设定图 prop design sheet",
        "结构三视式：上部约三分之二为正面 / 侧面 / 背面三视，等高等大横向并列；下部约三分之一为横向一排三个局部细节框；换物件只替换主体，版面骨架不变，各槽位规整、不重叠、均匀留白",
        "完整视图一律摆正，竖直或水平对齐、不倾斜，各自完整置于槽位正中，整体全貌完整入画、四周留白，绝不被边缘裁切或挤压相邻槽位",
        "三个视图是同一件物品，长宽比例、各部位相对尺寸与结构比例严格一致，只改变观察角度；每个角度只画一次，绝不重复同一角度，不把长剑画成短剑或细长器物画成粗短器物",
        "结构与工艺细节清晰（纹理、磨损、接缝、机构）；下部三个等大细节框，每框一个关键局部放大（材质、接缝、机构、铭纹），完整容纳、不跨框不压线、不与整体重叠；细节框只画局部放大，完整视图只画整体全貌，两者职责不混淆",
        "物品标识、印花与包装文字一律为虚构的中性图形，不模仿任何真实品牌商标、名称或标志，标识不含可读文字或字母",
        "不出现色板色块、颜色条带或颜色索引行，配色由主体本身呈现；均匀漫射光无投影，纯色浅灰底；纯图片设计稿，禁止任何文字、标题、简介、信息栏、编号、数字、logo、水印或签名",
    ];
}

const sceneRules = [
    "场景基准图 environment key frame，广角建立镜头，无人物",
    "整幅是一个连续画面，单幅满幅构图 single full-bleed frame，不切分、不加边框、不留分格；不出现任何局部特写小图、细节放大框、底部缩略图带、多格版面或拼贴（no inset panels, no detail crops, no thumbnail strip, no multi-panel layout, no collage）；材质与工艺只在这一幅中呈现",
    "明确主光方向与时段氛围，后续分镜以此为光线与陈设基准；空间纵深清晰，前中远三层分明；关键陈设、地面墙面与标志性物件材质可辨，整体色调统一可作全片色彩基准，无文字标注",
    "陈设取默认静止状态：门窗关合、可开合物件闭合、无人无动作，动作态留给各镜自行描述",
];
const topviewStyle = "【画风职责·务必严格区分】以上画风只决定线条质感、上色方式与配色语言，与场景基准图一眼可辨是同一套视觉语言；画风绝不决定观察方式，三维渲染、材质、布光、景深与镜头词均不适用于本图，本图恒是没有透视的正交平面制图，不是渲染的三维空间或照片";
const topviewReference = "【参考图职责·务必严格区分】所附第一张图是本场景基准图；墙体与出入口的位置关系、窗的朝向、主要家具与地标陈设的种类数量与相对方位，以及画风、笔触、配色语言以它为准；唯独视角不许取，绝不复刻它的机位、透视、景深与光影投射方向，不重画该画面、不把构图旋转成俯视；被前景遮住或超出画幅的部分按空间逻辑合理补全";
const topviewMedium = "场景俯视布局图 set floor plan / blocking diagram，正交平面制图图纸，线条稿配平涂色块，无三维渲染、无材质贴图、无投影、无景深";
const topviewRules = [
    "九十度正上方垂直俯视 nadir view，正交投影 orthographic，无透视收敛、无消失点、无镜头畸变，现实平行边在图上平行（not isometric, not axonometric, not a 3D bird's-eye render, not a tilted aerial photo, no perspective, no vanishing point）",
    "掀顶 roofless cutaway，屋顶、天花板与顶棚整体移除；离地约 1.2 米水平剖切，该高度以下墙体、门窗洞口、家具与地面如实可见，之上吊灯、横梁与阁楼不画；室外无遮挡正上方，树冠与雨棚半透明不遮地面",
    "剖切墙体为真实厚度、首尾闭合的实心深色断面，空间边界完整；门为墙上缺口加四分之一圆弧表示开启方向，窗为两条细平行线，台阶与高差为等距条纹配一个指向高处的箭头",
    "主要家具与地标一律为正上方真实轮廓（桌面矩形、椅子坐面与椅背朝向、床的枕头端、柜子的开门面），按真实相对尺寸与方位放置；不画立面图标、透视小图或斜视角家具",
    "画面正上方恒为主入口方向，无明确入口取主景一侧；一角放直径约合半米的实心圆作人体占地尺度参照，其余大小与之可比",
    "可通行地面与陈设占地区域用深浅平涂区分，不画通行路径、路线、动线或其箭头",
    "满幅单张平面图，不分格、不加边框、不加图签栏或标题栏、不画指北针玫瑰或比例尺条；全图无文字、字母、数字、图例、房间名、尺寸标注或色号，只靠颜色、线型与图标区分；墙体断面最重、陈设次之、地面色块最轻，线条干净、留白充足",
    "只画空间本身，不画任何拍摄或调度信息：不画机位、相机图标、视野锥或视线扇形、镜头标注、动作轴线（180° 线）、人物站位标记、走位或通行路线与箭头，不画写实人物；这些属于每场戏，不属于空间本身",
];
const storyFrame = "电影级单帧剧情画面：定格一个正在发生的瞬间，主体与视线焦点明确，前后景有层次，只描绘正文点名的人物与事物，不添加正文之外的人物，人物的动作与情绪神态只按正文执行，画面讲述此刻的故事";
const storyReference = "以所附设定图为外观基准：角色外观、体态与登记特征、场景空间结构与道具造型以对应设定图为准；只取外观信息，绝不照搬排版版式；多视图是同一个对象的不同角度，每个具名角色与物件在画面中至多出现一次，绝不重复同一人物，未出场角色与物件不要画入";
const sheetFloor = "角色设定表、三视图排版、多视图转台、细节宫格、色板色块、白底立绘拼贴、肖像与全身立像并排分区、多画格拼贴排版";
const textFloor: readonly [string, readonly string[]][] = [
    ["字幕", ["字幕", "subtitle", "caption"]],
    ["画面文字", ["画面文字", "文字", "on-screen text", "onscreen text", "text overlay"]],
    ["水印", ["水印", "watermark"]],
];

function negativeText(draft: CanvasImagePromptDraft): string {
    const negative = draft.negative?.trim() || "";
    const lower = negative.toLowerCase();
    const parts = [negative];
    for (const [term, aliases] of textFloor) {
        if (!aliases.some((alias) => lower.includes(alias))) parts.push(term);
    }
    if (draft.kind === "storyboard" && !/设定表|design sheet/iu.test(negative)) parts.push(sheetFloor);
    return join(parts);
}

/** Compile exactly once at the generation boundary, using only actually attached references. */
export function compileImagePrompt(draft: CanvasImagePromptDraft, context: CanvasImagePromptContext = {}): string {
    if (draft.kind === "topview" && !context.hasSceneReference) {
        throw new Error("场景俯视布局图必须附上对应场景基准图");
    }
    const includeTypeRules = context.includeTypeRules !== false;
    const parts: (string | undefined | false)[] = [draft.stylePrompt];
    if (includeTypeRules && draft.kind === "topview") parts.push(topviewStyle, topviewMedium, topviewReference);
    else if (includeTypeRules && context.hasTemplate && (draft.kind === "character" || draft.kind === "prop")) parts.push(templateRole(draft.kind));
    if (includeTypeRules && draft.kind === "storyboard") {
        parts.push(storyFrame);
        if (context.referenceRoles?.length) parts.push(storyReference);
    }
    if (context.referenceRoles?.length) {
        parts.push(`参考图对应职责：${context.referenceRoles.map(({ label, role }) => `${label}：${role}`).join("；")}`);
    }
    if (includeTypeRules && draft.kind === "character") parts.push(...characterRules(draft.subjectKind === "robot"));
    parts.push(...authorParts(draft, false, false));
    if (includeTypeRules && draft.kind === "character") parts.push(...characterTail(draft.subjectKind === "robot"));
    if (includeTypeRules && draft.kind === "prop") parts.push(...propRules(draft.propKind === "weapon"));
    if (includeTypeRules && draft.kind === "scene") parts.push(...sceneRules);
    if (includeTypeRules && draft.kind === "topview") parts.push(...topviewRules);
    return `${join(parts)}。避免出现：${negativeText(draft)}`;
}

const semanticKeys: Record<CanvasImagePromptKind, readonly (keyof CanvasImagePromptDraft)[]> = {
    storyboard: ["subject", "sceneDescription", "action"], character: ["appearance", "name"],
    prop: ["description", "name"], scene: ["sceneDescription", "name"], topview: ["sceneDescription", "name"],
};
const subjectKinds = ["human", "animal", "robot", "creature", "other"] as const;

/** Strict structured output requires every property; null represents an omitted author field. */
export function imagePromptResponseSchema(kind: CanvasImagePromptKind) {
    const properties: Record<string, object> = { kind: { type: "string", const: kind } };
    for (const { key } of fields[kind]) properties[key] = { type: ["string", "null"], minLength: 1, pattern: "\\S" };
    if (kind === "character") {
        properties.subjectKind = { type: ["string", "null"], enum: [...subjectKinds, null] };
        properties.visualRequirements = { type: ["array", "null"], minItems: 1, items: { type: "string", minLength: 1, pattern: "\\S" } };
    }
    if (kind === "prop") properties.propKind = { type: ["string", "null"], enum: ["prop", "weapon", null] };
    if (kind === "scene") properties.sceneAspect = { type: ["string", "null"], pattern: "^[1-9][0-9]*:[1-9][0-9]*$" };
    const template = imagePromptTemplate(kind);
    if (template) properties.templateIds = { type: ["array", "null"], minItems: 1, maxItems: 1, items: { type: "string", const: template.id } };
    return { type: "object", additionalProperties: false, properties, required: Object.keys(properties) };
}

/** Accept a JSON object or a single JSON fence, never prose, coercions or unrelated fields. */
export function parseImagePromptResponse(raw: string, kind: CanvasImagePromptKind): CanvasImagePromptDraft {
    if (typeof raw !== "string" || !raw.trim()) throw new Error("提示词响应不能为空");
    const text = raw.trim();
    const fenced = /^```(?:json)?\s*\n?([\s\S]*?)\n?```$/iu.exec(text);
    let parsed: unknown;
    try { parsed = JSON.parse(fenced ? fenced[1] : text); }
    catch { throw new Error("提示词响应必须是完整 JSON 对象"); }
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error("提示词响应必须是 JSON 对象");
    const object = parsed as Record<string, unknown>;
    const schema = imagePromptResponseSchema(kind);
    if (object.kind !== kind) throw new Error(`提示词类型必须为 ${kind}`);
    const draft: Record<string, unknown> = { kind };
    for (const [key, value] of Object.entries(object)) {
        if (!Object.hasOwn(schema.properties, key)) throw new Error(`不支持的${imagePromptKindLabels[kind]}字段：${key}`);
        if (key === "kind") continue;
        if (value === null) continue;
        if (key === "visualRequirements" || key === "templateIds") {
            if (!Array.isArray(value) || !value.length || value.some((item) => typeof item !== "string" || !item.trim())) {
                throw new Error(`${key} 必须是非空字符串数组`);
            }
            const items = value.map((item: string) => item.trim());
            if (new Set(items).size !== items.length) throw new Error(`${key} 不允许重复项`);
            if (key === "templateIds" && (items.length !== 1 || items[0] !== imagePromptTemplate(kind)?.id)) throw new Error("版式样板与提示词类型不匹配");
            draft[key] = items;
            continue;
        }
        if (typeof value !== "string" || !value.trim()) throw new Error(`${key} 必须是非空字符串`);
        const cleaned = value.trim();
        if (key === "subjectKind" && !subjectKinds.includes(cleaned as typeof subjectKinds[number])) throw new Error("无效主体类型");
        if (key === "propKind" && cleaned !== "prop" && cleaned !== "weapon") throw new Error("无效道具类型");
        if (key === "sceneAspect" && !/^[1-9][0-9]*:[1-9][0-9]*$/u.test(cleaned)) throw new Error("场景比例必须为正整数宽:高");
        draft[key] = cleaned;
    }
    if (!semanticKeys[kind].some((key) => typeof draft[key] === "string" && draft[key])) throw new Error("缺少主体或场景描述");
    return draft as unknown as CanvasImagePromptDraft;
}
