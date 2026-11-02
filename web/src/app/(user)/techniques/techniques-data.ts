import catalogData from "./catalog.json";

export type TechniqueMedium = "image" | "video";

export type TechniqueCategory =
    | "运镜与机位"
    | "光影与布光"
    | "构图与取景"
    | "剪辑与节奏"
    | "视听叙事"
    | "视效与画面特效"
    | "类型与风格";

export type Technique = {
    id: string;
    title: string;
    englishTitle: string;
    category: TechniqueCategory;
    summary: string;
    description: string;
    promptSuggestion: string;
    media: TechniqueMedium[];
    thumbnail: string;
    video?: string;
    sample: string;
    source: string;
};

export const techniqueCategories: TechniqueCategory[] = ["运镜与机位", "光影与布光", "构图与取景", "剪辑与节奏", "视听叙事", "视效与画面特效", "类型与风格"];

type CatalogEntry = {
    id: string;
    name_en: string;
    name_zh: string;
    category_zh: TechniqueCategory;
    slug: string;
    thumbnail: string;
    url: string;
    media: TechniqueMedium[];
};

const descriptions: Record<string, [string, string, string]> = {
    "close-up": ["突出表情、纹理或关键物件的细节。", "收紧取景范围，让主体最有信息量的细节成为画面焦点。", "电影感特写，主体细节清晰，背景适度虚化，保留自然质感。"],
    "dutch-angle": ["用倾斜地平线制造不安、速度或失衡感。", "让画面水平线偏离水平，适合表现紧张、混乱、危险或强烈动势。", "轻微倾斜的电影机位，主体清晰，背景线条形成动势，避免过度旋转。"],
    "dolly-in": ["逐渐靠近主体，把注意力推向画面中心。", "镜头平稳向主体靠近，让空间关系逐渐收紧，用于揭示细节或增强期待。", "镜头平稳缓慢向主体推进，保持身份与空间连续，结尾落在有表现力的近景。"],
    "aerial-view": ["从上方向下观察，呈现空间关系或角色处境。", "相机位于主体上方，适合交代环境、呈现秩序或强调角色的孤独与渺小。", "清晰的高机位俯拍，呈现主体与环境之间的空间关系。"],
    "rule-of-thirds": ["把主体放在视觉交点，让画面自然平衡。", "将画面划分为九宫格，把主体或重要线条放在交点附近。", "采用三分法构图，主体落在一侧视觉交点，另一侧保留有意义的环境空间。"],
    "negative-space": ["用主体周围的空白营造安静、孤独或高级感。", "减少画面干扰，让天空、墙面、雾气或虚化背景承担情绪和信息。", "采用克制留白构图，主体偏置且占比适中，让空白区域参与情绪表达。"],
    "leading-lines": ["用道路、建筑或光线把视线引向主体。", "利用有方向感的线条组织空间，引导观众看向主体或远方消失点。", "利用道路、建筑边缘或光线形成引导线，把视线引向主体。"],
    "silhouette": ["以明亮背景勾出主体轮廓，简化形体并强化情绪。", "让主光源位于主体背后，压低正面曝光并保留可辨识的轮廓。", "使用柔和逆光形成干净可辨的主体剪影，背景保留层次。"],
    "chiaroscuro": ["用强烈明暗关系塑造体积和戏剧张力。", "以方向明确的主光照亮局部，让其他区域沉入阴影，同时保留必要细节。", "采用戏剧性明暗对照，单一方向主光刻画体积，深邃阴影仍保留细节。"],
    "golden-hour": ["用日出或日落的暖色斜光营造柔和怀旧氛围。", "选择太阳高度较低时的暖色光线，配合长阴影与柔和高光。", "营造日落黄金时刻的暖色侧逆光，材质自然，阴影柔和且不过度橙黄。"],
    "shallow-focus": ["让主体从柔化背景中突出，集中观看注意力。", "使用较浅景深与自然散景，适合人像、特写和单一主体画面。", "主体清晰对焦，背景呈柔和自然散景，景深适度且主体边缘清楚。"],
    "cool-noir": ["用低饱和冷色、深阴影和局部高光构造悬疑气氛。", "整体色彩克制偏冷，以局部暖光或高光形成视觉焦点，避免无差别压黑。", "采用低饱和冷青蓝色调，阴影保留细节，以局部高光突出主体。"],
    "match-cut": ["让相邻镜头共享形状、动作或色彩，形成连贯转场。", "重复相邻镜头的构图、运动方向或视觉形状，用相似性连接场景与时间。", "设计便于匹配转场的画面，主体动作或形状明确、构图简洁并可与下一镜呼应。"],
};

const catalog = catalogData as CatalogEntry[];

export const techniques: Technique[] = catalog.map((item) => {
    const known = descriptions[item.slug];
    const generic = [
        `运用${item.name_zh}组织画面信息与观看重点。`,
    ];
    return {
        id: item.slug,
        title: item.name_zh,
        englishTitle: item.name_en,
        category: item.category_zh,
        summary: known?.[0] || generic[0],
        description: known?.[1] || `以${item.name_zh}为主要视觉手法，结合主体、空间关系与叙事目的安排画面；具体做法请结合场景调整。`,
        promptSuggestion: known?.[2] || `电影感画面，运用${item.name_zh}，主体明确，构图服务叙事，光线与色彩自然统一，保留真实材质细节，避免文字、水印和重复主体。`,
        media: item.media,
        thumbnail: item.thumbnail,
        video: item.media.includes("video") ? `/techniques/videos/${item.slug}.mp4` : undefined,
        sample: item.name_zh,
        source: item.url,
    };
});

export const techniqueById = (id: string) => techniques.find((technique) => technique.id === id);
