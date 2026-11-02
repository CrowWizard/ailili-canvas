export type TechniqueCategory = "镜头与运动" | "构图" | "光线" | "色彩与风格" | "叙事";
export type TechniqueMedium = "image" | "video";

export type Technique = {
    id: string;
    title: string;
    category: TechniqueCategory;
    summary: string;
    description: string;
    promptSuggestion: string;
    media: TechniqueMedium[];
    cover: string;
    accent: string;
    sample: string;
};

export const techniqueCategories: TechniqueCategory[] = ["镜头与运动", "构图", "光线", "色彩与风格", "叙事"];

export const techniques: Technique[] = [
    { id: "close-up", title: "特写镜头", category: "镜头与运动", summary: "让表情、纹理或关键物件成为视觉中心。", description: "收紧取景范围，突出主体最有信息量的细节。适合情绪表达、产品细节与画面转折。", promptSuggestion: "采用电影感特写，主体细节清晰，背景适度虚化，保留自然质感。", media: ["image", "video"], cover: "radial-gradient(ellipse at 54% 40%, #f2c18e 0 8%, transparent 9%), radial-gradient(ellipse at 52% 46%, #71463c 0 18%, transparent 19%), linear-gradient(135deg,#182c3b,#476b76 48%,#d59a69)", accent: "#f2c18e", sample: "主体细节" },
    { id: "dutch-angle", title: "倾斜构图", category: "镜头与运动", summary: "用倾斜的地平线制造不安、速度或失衡感。", description: "让画面水平线偏离水平，适合表现紧张、混乱、危险或强烈动势。", promptSuggestion: "采用轻微倾斜的电影机位，保留主体清晰，背景线条形成动势，不要过度旋转。", media: ["image", "video"], cover: "linear-gradient(155deg, transparent 0 44%, #efb866 45% 48%, transparent 49%), radial-gradient(ellipse at 35% 62%, #d68b52 0 12%, transparent 13%), linear-gradient(130deg,#111827,#334e68 54%,#9c5d43)", accent: "#efb866", sample: "倾斜机位" },
    { id: "dolly-in", title: "推进镜头", category: "镜头与运动", summary: "逐渐靠近主体，把注意力和情绪推向画面中心。", description: "镜头平稳向主体靠近，空间关系逐渐收紧；用于揭示细节、建立亲近感或增强期待。", promptSuggestion: "镜头平稳缓慢向主体推进，保持主体身份和空间连续，结尾落在有表现力的近景。", media: ["video"], cover: "radial-gradient(ellipse at 50% 46%, #f4c083 0 8%, transparent 9%), radial-gradient(ellipse at 50% 52%, #d58048 0 18%, transparent 19%), repeating-radial-gradient(ellipse at 50% 50%, transparent 0 24px, #ffffff22 25px 27px), linear-gradient(135deg,#14202c,#31536b)", accent: "#f4c083", sample: "靠近主体" },
    { id: "aerial-view", title: "俯拍视角", category: "镜头与运动", summary: "从上方向下观察，呈现空间关系或角色处境。", description: "相机位于主体上方，适合交代环境、呈现秩序，或让角色显得孤独、渺小。", promptSuggestion: "采用清晰的高机位俯拍视角，呈现主体与环境之间的空间关系。", media: ["image", "video"], cover: "radial-gradient(ellipse at 50% 50%, #e7bc83 0 8%, transparent 9%), repeating-radial-gradient(ellipse at 50% 50%, transparent 0 20px, #c9e1d266 21px 23px), linear-gradient(135deg,#12465a,#26736c 52%,#d69a63)", accent: "#e7bc83", sample: "空间秩序" },
    { id: "rule-of-thirds", title: "三分法构图", category: "构图", summary: "把主体放在视觉交点，让画面自然、平衡且有呼吸感。", description: "将画面划分为九宫格，把主体或重要线条放在交点附近，适合风景、人像和叙事画面。", promptSuggestion: "采用三分法构图，主体落在画面一侧的视觉交点，另一侧保留有意义的环境空间。", media: ["image", "video"], cover: "linear-gradient(90deg,transparent 32%,#ffffff66 33% 34%,transparent 35% 65%,#ffffff66 66% 67%,transparent 68%),linear-gradient(0deg,transparent 32%,#ffffff66 33% 34%,transparent 35% 65%,#ffffff66 66% 67%,transparent 68%),radial-gradient(ellipse at 34% 34%,#f4cd91 0 8%,transparent 9%),linear-gradient(135deg,#1d374b,#54828b 55%,#d18e5b)", accent: "#f4cd91", sample: "视觉交点" },
    { id: "negative-space", title: "留白构图", category: "构图", summary: "在主体周围留出空间，营造安静、孤独或高级感。", description: "减少画面干扰，让空白区域也承担情绪和信息。留白可以是天空、墙面、雾气或虚化背景。", promptSuggestion: "采用克制的留白构图，主体偏置且占比适中，让空白区域参与情绪表达。", media: ["image"], cover: "radial-gradient(ellipse at 72% 67%,#d5aa7d 0 8%,transparent 9%),linear-gradient(180deg,#a9c9d0 0 58%,#58777b 59% 100%)", accent: "#e8c69d", sample: "安静留白" },
    { id: "leading-lines", title: "引导线构图", category: "构图", summary: "用道路、建筑或光线把视线引向主体。", description: "利用画面中有方向感的线条组织空间，让观众自然地看向主体或远方消失点。", promptSuggestion: "利用场景中的道路、建筑边缘或光线形成清晰引导线，把视线引向主体。", media: ["image", "video"], cover: "linear-gradient(155deg,transparent 0 46%,#f3d19b99 47% 49%,transparent 50%),linear-gradient(25deg,transparent 0 46%,#f3d19b99 47% 49%,transparent 50%),radial-gradient(ellipse at 50% 43%,#f0b674 0 6%,transparent 7%),linear-gradient(180deg,#2b4a5a,#10212c)", accent: "#f3d19b", sample: "视线引导" },
    { id: "silhouette", title: "剪影逆光", category: "光线", summary: "以明亮背景勾出主体轮廓，简化形体并强化情绪。", description: "让主要光源位于主体背后，压低主体正面曝光，保留可辨识的边缘轮廓。", promptSuggestion: "使用强烈但柔和的逆光，让主体形成干净可辨的轮廓剪影，背景保持层次。", media: ["image", "video"], cover: "radial-gradient(ellipse at 70% 35%,#ffe4a1 0 12%,#f3a565 26%,transparent 52%),linear-gradient(90deg,#101b2c 0 46%,transparent 74%),linear-gradient(135deg,#1c3447,#be6d52)", accent: "#ffe4a1", sample: "轮廓光" },
    { id: "chiaroscuro", title: "明暗对照", category: "光线", summary: "用强烈明暗关系塑造体积、戏剧张力与神秘感。", description: "让方向明确的主光照亮局部，其他区域自然沉入阴影，仍保留必要细节。", promptSuggestion: "采用戏剧性的明暗对照照明，单一方向主光刻画主体体积，阴影深邃但保留细节。", media: ["image", "video"], cover: "linear-gradient(110deg,#090e19 0 38%,#b96a45 39% 48%,#f2c181 49% 54%,#1a2531 55% 100%),radial-gradient(ellipse at 52% 45%,#f8d8aa 0 7%,transparent 8%)", accent: "#f2c181", sample: "明暗塑形" },
    { id: "golden-hour", title: "黄金时刻", category: "光线", summary: "用日出或日落的暖色斜光，给画面柔和、怀旧的氛围。", description: "选择太阳高度较低时的暖色光线，配合较长阴影和柔和高光，适合人像与户外场景。", promptSuggestion: "营造日落黄金时刻的暖色侧逆光，皮肤与材质自然，阴影柔和且不过度橙黄。", media: ["image", "video"], cover: "radial-gradient(ellipse at 71% 40%,#ffe6a8 0 9%,#f5af6e 23%,transparent 48%),linear-gradient(180deg,#e48b68 0,#5a5265 61%,#253e46 62%)", accent: "#ffe6a8", sample: "暖色斜光" },
    { id: "shallow-focus", title: "浅景深", category: "色彩与风格", summary: "让主体从柔化背景中突出，集中观看注意力。", description: "使用较浅的景深与自然散景，适合人像、特写和需要突出单一主体的画面。", promptSuggestion: "主体清晰对焦，背景呈柔和自然散景，景深效果适度，避免主体边缘被过度虚化。", media: ["image", "video"], cover: "radial-gradient(circle at 28% 35%,#f6d599 0 6%,transparent 7%),radial-gradient(circle at 74% 65%,#f19b71 0 13%,transparent 14%),radial-gradient(circle at 45% 73%,#8ac2b2 0 10%,transparent 11%),linear-gradient(135deg,#29465a,#4e7180)", accent: "#f6d599", sample: "焦点分离" },
    { id: "cool-noir", title: "冷调黑色电影", category: "色彩与风格", summary: "以低饱和冷色、深阴影和局部高光构造悬疑气氛。", description: "让整体色彩克制偏冷，以局部暖光或高光形成视觉焦点；避免无差别压黑。", promptSuggestion: "采用低饱和冷青蓝电影色调，深色阴影保留细节，用克制的局部高光突出主体。", media: ["image", "video"], cover: "radial-gradient(ellipse at 66% 43%,#cb9669 0 7%,transparent 8%),linear-gradient(90deg,#080d18 0 35%,transparent 60%),linear-gradient(135deg,#122738,#41616d 55%,#111723)", accent: "#c99a70", sample: "冷色悬疑" },
    { id: "match-cut", title: "匹配转场", category: "叙事", summary: "让两个镜头共享形状、动作或色彩，形成连贯转场。", description: "在相邻镜头间重复构图、运动方向或视觉形状，用相似性连接不同场景与时间。", promptSuggestion: "设计一个可用于匹配转场的镜头，主体动作或画面形状明确，构图简洁，便于与下一镜呼应。", media: ["video"], cover: "radial-gradient(circle at 34% 52%,#f5c17a 0 13%,transparent 14%),radial-gradient(circle at 70% 52%,#f5c17a 0 13%,transparent 14%),linear-gradient(90deg,#214153 0 50%,#52394b 51% 100%)", accent: "#f5c17a", sample: "形状呼应" },
];

export const techniqueById = (id: string) => techniques.find((technique) => technique.id === id);
