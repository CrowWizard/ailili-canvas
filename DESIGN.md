---
name: Frontend Workspace Visual System
description: Reusable visual tokens and component patterns for the existing light/dark workspace UI.
colors:
  canvas-light: "#ffffff"
  canvas-dark: "#0a0a0a"
  surface-dark: "#181818"
  primary-light: "#171717"
  primary-dark: "#f5f5f5"
  text-muted-light: "#737373"
  text-muted-dark: "#a3a3a3"
  border-light: "#e5e5e5"
  border-dark: "#2d2d2d"
  status-success-light: "#16a34a"
  status-success-dark: "#4ade80"
  status-warning-light: "#d97706"
  status-warning-dark: "#fbbf24"
  status-danger-light: "#dc2626"
  status-danger-dark: "#f87171"
  status-info-light: "#2563eb"
  status-info-dark: "#60a5fa"
typography:
  body:
    fontFamily: "Inter Variable, Inter, PingFang SC, Hiragino Sans GB, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "14px"
    lineHeight: 1.5
    fontWeight: 400
  title:
    fontFamily: "Inter Variable, Inter, PingFang SC, Hiragino Sans GB, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "18px"
    lineHeight: 1.5
    fontWeight: 600
  caption:
    fontFamily: "Inter Variable, Inter, PingFang SC, Hiragino Sans GB, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "13px"
    lineHeight: 1.5
    fontWeight: 400
  button:
    fontFamily: "Inter Variable, Inter, PingFang SC, Hiragino Sans GB, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "14px"
    lineHeight: 1.5
    fontWeight: 500
  code:
    fontFamily: "JetBrains Mono Variable, JetBrains Mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontSize: "13px"
    lineHeight: 1.5
rounded:
  xs: "4px"
  sm: "6px"
  md: "8px"
  control: "12px"
  card: "16px"
  modal: "20px"
spacing:
  half: "2px"
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "20px"
  2xl: "24px"
components:
  control:
    backgroundColor: "{colors.canvas-light}"
    textColor: "{colors.primary-light}"
    typography: "{typography.body}"
    rounded: "{rounded.control}"
    height: "38px"
  tool-button:
    backgroundColor: "transparent"
    textColor: "{colors.text-muted-light}"
    typography: "{typography.button}"
    rounded: "{rounded.sm}"
    height: "32px"
  workspace-card:
    backgroundColor: "{colors.canvas-light}"
    textColor: "{colors.primary-light}"
    rounded: "{rounded.card}"
    padding: "16px"
  overlay:
    backgroundColor: "{colors.canvas-light}"
    textColor: "{colors.primary-light}"
    rounded: "{rounded.modal}"
    padding: "20px"
---

# Design System: Frontend Workspace Visual System

## Overview

**Creative North Star: "Quiet utility"**

“Quiet utility”是既有文档对界面的描述性简称，不是用户确认的品牌定位。本次是刷新与合并：保留中性表面、紧凑排版、柔和圆角与明确状态反馈，不引入新的品牌色或视觉方向。界面同时支持浅色与深色；classic 是黑白基线，自定义皮肤可以覆盖颜色、圆角、阴影、控件尺寸和动效。

普通工作区、管理后台、认证页与空间画布各有表面边界。工作区强调内容与操作，后台保持高密度；canvas/director 可以使用专属暗色层、停靠栏和网格，但不能反向定义全站配色。新增页面先复用现有主题和组件，再决定业务组合，避免另建一套视觉基础。

本文用【源码已见】标记可由实现确认的行为，用【建议约定】标记后续页面应遵守但尚未保证全站实现的目标。依据为静态源码阅读，不代表已经运行浏览器、测量最终级联样式或完成无障碍测试。

**Key Characteristics:**
- 中性明度分层承载内容，语义色只表达状态与信息。
- Inter 承担界面文字，JetBrains Mono 承担代码与技术值。
- 工作区控件柔和宽松，后台与工具控件保持独立密度。
- 悬停、按下、持久选中、焦点、禁用与加载分别表达。

### 来源与使用顺序
- `web/src/lib/skin-themes.ts`：classic 明暗基线、皮肤覆盖模型与阴影策略。
- `web/src/lib/app-theme.ts`：AntD 基础、工作区及后台主题；它不控制所有自研组件。
- `web/src/styles/globals.css`：基础变量、语义映射及多层工作区覆盖，不能只读文件开头。
- `web/src/styles/workspace-product.css`：集合页材质、封面、工具栏及 LibTV 专属覆盖。
- `web/src/components/layout/workspace-page.tsx`：页面容器、标题、列表工具栏、网格和分页的真实契约。
- `web/src/components/layout/workspace-state.tsx`：页面级空态、错误态和骨架加载。
- `web/src/components/ui/base/` 与 `ui/product/empty-state/`：下文逐项列出的可复用控件。
- 优先顺序：所属表面主题 → 已有组件 API → 页面组合 → 必要的局部样式；不从预览反推生产导出。

### 跨项目使用与材料交接
【建议约定】跨项目迁移只改前端视觉与布局，不把来源应用移植到目标项目。目标项目的业务流程、API 地址与请求/响应契约、数据模型、认证与权限校验、路由地址与参数、导航守卫必须保留；搜索、分页、表单、选择和弹窗继续使用目标已有的受控状态与业务回调。不得为展示效果用假数据替换真实功能，也不得迁移来源的身份、runtime 或桌面更新逻辑。

【建议约定】本文可用于重建相同的设计语言和结构，但不是页面截图或完整源码的替代品。只有文档时，不能保证像素级还原；缺少截图或源码时，应列出无法确认的页面结构、最终级联、资源和尺寸，先确认代表页再推广，不把推测写成实测结果。

| 材料 | 必要性 | 用法与边界 |
| --- | --- | --- |
| 本文（含 YAML frontmatter） | 必备 | 作为角色、层级、组件行为与迁移约束的基线 |
| 代表页面截图 | 强烈建议 | 提供明暗、宽窄屏及关键状态，注明视口、缩放、皮肤；用于确认布局而非推导业务 |
| 源主题、CSS、组件源码及相关资源 | 按需 | 对照最终覆盖、交互和局部例外；选择性翻译视觉职责，不整包搬运 |
| `.impeccable/design.json` sidecar | 可选 | 仅辅助预览，不是生产组件、完整页面或业务实现，也不要求目标安装对应工具 |

【建议约定】本文所有 `web/...`、`@/...` 与 `.impeccable/...` 路径都指向**来源仓库**。已有 TSX 配方用于说明来源契约，不是目标项目可直接粘贴的 import；目标开发者需改写为自己的路径、组件和路由调用。没有这些来源文件时仍可按本文适配，但必须记录未知项。

## Colors

【源码已见】classic 以黑白为主，绿、橙、红、蓝承担成功、警告、危险和信息；frontmatter 保留其已核实的默认值，作为文档的便携基线，而非每个 DOM 节点的最终计算颜色。

### Primary
- 浅色主色使用 `primary-light`，承担主操作和强前景；深色对应 `primary-dark`。
- 主按钮背景与文字必须成对使用；生产样式优先取 `--btn-solid-bg` / `--btn-solid-fg`。
- 工作区 AntD 主操作绑定 `--user-action-bg` / `--user-action-foreground`，并有独立 hover / active 值。
- 普通选中不等于实心主按钮；选中使用 selected 背景与前景，不能仅把整块背景涂成主色。
- Switch 的开启轨道另有 switchChecked 色对，不能因为 classic 主色为黑白就抹掉开启状态的区分。

### Neutral
- `canvas-light` 是 classic 浅色页面与基础表面的默认；深色分为 `canvas-dark` 与 `surface-dark`。
- `text-muted-light` / `text-muted-dark` 用于元数据、说明和低强调标签，不用于削弱必读错误信息。
- `border-light` / `border-dark` 表达普通分界；输入边框、浮层边界与焦点仍应使用各自语义变量。
- 工作区组件使用 `--user-page-bg`、`--user-surface`、`--user-surface-muted`、`--user-ink` 等角色。
- 自研基础控件常用 `--background`、`--foreground`、`--muted-foreground`、`--surface-hover`、`--surface-active`、`--border`、`--ring`。
- 不要将文件开头的 primitive OKLCH 色板视为 classic 工作区的最终值；后续选择器与皮肤覆盖会继续生效。

### Semantic
| 语义 | frontmatter 明暗 token | 用途与边界 |
| --- | --- | --- |
| 成功 | `status-success-light` / `status-success-dark` | 完成、可用；仍需“已完成”等文字 |
| 警告 | `status-warning-light` / `status-warning-dark` | 风险、待处理；不表示普通选中 |
| 危险 | `status-danger-light` / `status-danger-dark` | 失败、删除；组件 tone 使用 `error` 而非 `danger` |
| 信息 / 进行中 | `status-info-light` / `status-info-dark` | 信息提示、加载；不替换普通主操作 |

【建议约定】状态色不是无条件通过对比度的正文色。浅色成功、警告等尤其需要核对实际前景/背景组合；必要时保留色点而用正文色写标签，不以加深全局色板的方式修补单页。

### 主题边界与覆盖
【源码已见】`getWorkspaceAntThemeConfig` 提供工作区几何与柔和表面，`getAdminAntThemeConfig` 保持紧凑表格和无阴影卡片。皮肤模型分别保存 light / dark，支持 `none`、`soft`、`strong` 阴影策略。用户工作区 CSS 还有自己的语义层，不能把基础主题值当作所有控件的最终值。

【建议约定】新增 CSS 引用角色变量，预览用 `var(--token, fallback)` 保证无宿主主题时仍可读；fallback 仅用于示意。不要在业务组件中复制十六进制颜色，也不要强行覆盖现有主题边界。切换自定义皮肤时检查文字、主按钮前景、选中项、边框与焦点是否仍成对可读。

**The Skin Boundary Rule.** 以 classic 为黑白基线，按 workspace、admin、auth、canvas 和 director 的所属表面读取语义变量，不把专用暗色表面提升为全局配色。

### 跨项目命名空间与明暗语义适配
【建议约定】先建立“来源角色 → 目标主题 token / 局部变量 → 使用组件”的映射，优先使用目标组件库的主题 API。下面的 `--migration-*` 只是适配层局部别名，不是新增设计 token 或本仓库已有导出；数值只引用 frontmatter 已知基线，不代表目标最终计算样式。

| 目标语义角色 | 浅色来源 | 深色来源 | 适配边界 |
| --- | --- | --- | --- |
| 页面背景 / 正文前景 | `canvas-light` / `primary-light` | `canvas-dark` / `primary-dark` | 背景、文字必须一起切换 |
| 卡片、控件与浮层 / 正文 | `canvas-light` / `primary-light` | `surface-dark` / `primary-dark` | 浅色没有额外的 surface token，不杜撰；所属表面仍需确认 |
| 次要文字 / 所在背景 | `text-muted-light` / `canvas-light` | `text-muted-dark` / `canvas-dark` 或 `surface-dark` | 在实际承载面验证对比度 |
| 普通边界 | `border-light` | `border-dark` | 不等同焦点、错误或选中边界 |
| 实心主操作背景 / 前景 | `primary-light` / `canvas-light` | `primary-dark` / `canvas-dark` | 已有组件角色不变，hover / active 另映射目标主题 |
| 成功、警告、危险、信息 | 对应 `status-*-light` | 对应 `status-*-dark` | 搭配所在背景与可读文字，不直接生成未经验证的淡底 |
| hover / 按压 / 选中 / 焦点 / 禁用 | 来源各自语义角色 | 来源各自语义角色 | frontmatter 没有完整数值，按目标库主题与材料确认，不能合并成一个颜色 |

【建议约定】以下为无框架 scoped CSS 的最小配色示意；不是完整页面或交互控件实现。作用域根同时携带 `data-design` 与 `data-theme`，仅影响明确标记的适配元素，不设置 `:root`、`body` 或通用元素 reset。

```html
<section data-design="workspace" data-theme="light" aria-label="项目工作区">
  <article class="migration-card" aria-labelledby="migration-title">
    <h2 id="migration-title">项目概览</h2>
    <p class="migration-muted">在此保留目标项目的真实内容。</p>
  </article>
</section>
```

```css
[data-design="workspace"][data-theme="light"] {
  --migration-canvas: #ffffff; /* canvas-light */
  --migration-surface: #ffffff; /* canvas-light */
  --migration-ink: #171717; /* primary-light */
  --migration-muted: #737373; /* text-muted-light */
  --migration-border: #e5e5e5; /* border-light */
  color-scheme: light;
}
[data-design="workspace"][data-theme="dark"] {
  --migration-canvas: #0a0a0a; /* canvas-dark */
  --migration-surface: #181818; /* surface-dark */
  --migration-ink: #f5f5f5; /* primary-dark */
  --migration-muted: #a3a3a3; /* text-muted-dark */
  --migration-border: #2d2d2d; /* border-dark */
  color-scheme: dark;
}
[data-design="workspace"][data-theme] {
  background-color: var(--migration-canvas);
  color: var(--migration-ink);
}
[data-design="workspace"] .migration-card {
  background-color: var(--migration-surface);
  color: var(--migration-ink);
  border-color: var(--migration-border); /* 边框几何沿用目标组件 */
}
[data-design="workspace"] .migration-muted {
  color: var(--migration-muted);
}
```

【建议约定】不要整份导入来源 `globals.css` 覆盖目标项目，不添加全局 reset，也不要堆叠 `!important` 对抗组件库。局部变量名称要避开目标同名变量；用明确的样式加载顺序、库提供的插槽/类名和有限特异性解决覆盖，并确认未迁移页面不受影响。

【建议约定】下拉、Tooltip、菜单、Modal 等 portal 往往挂到 `body`，不会自动继承作用域变量或命中其后代选择器。优先通过目标库支持的容器 API 挂到合适的主题根，且避免被 overflow 裁切；必须挂到根外时，为独立浮层容器同步 `data-design="workspace"`、当前 `data-theme` 和局部变量，并验证层级与焦点。CSS 变量继承与组件库主题是两回事：AntD ConfigProvider、其他库的 provider 或主题配置须分别适配，不能只切换属性就宣称所有浮层已支持深色。

## Typography

【源码已见】界面字体为 Inter Variable，依次回退到 Inter、系统中文字体与 sans-serif；代码字体为 JetBrains Mono Variable，回退到 JetBrains Mono 与系统 monospace。完整字体栈见 frontmatter，与 CSS 字体角色保持一致。

### 层级与密度
| 角色 | 已见尺度 | 使用方式 |
| --- | --- | --- |
| Display | 72 / 56 / 44 / 32 / 24px | 已有展示表面；不要给普通列表页新增巨型标题 |
| Title | 18px / 600，另有 16px 小标题 | 区块与组件标题；页面标题交给 PageHeader 所属样式 |
| Body | 14px / 400，另有 16px body-md | 工作区正文与表单内容，默认行高基线 1.5 |
| Caption | 13px / 400 的 typ-caption | 元数据与辅助说明，不承担唯一的操作名称 |
| Button / Nav | 14px / 500 的语义角色 | 按钮、导航文字；具体组件可有独立密度 |
| Code | 13px 的 typ-code | 路径、标识符、代码；不把普通数字全部等宽化 |

【源码已见】`--fs-caption` 为 12px，而 `--typ-caption` 为 13px；两套尺度并存。ToolButton 默认使用 caption 密度，AntD 基础主题默认字号为 13px；工作区按钮还可使用 550 字重。frontmatter 的 14px button 是语义基线，不是强制所有按钮计算字号相同。

【建议约定】新内容优先选择 `typ-body-sm`、`typ-caption`、`typ-button`、`typ-nav-link` 等已有角色；不要通过任意字号修补容器问题。中文标题简洁，说明用自然句，操作以“新建项目”“重新加载”等动宾短语表达。

### 长文本与可读性
- 【源码已见】PageHeader 主标题会截断，description 是独立段落；不要将说明拼进 title。
- 【建议约定】关键名称应有可访问的完整文本入口；不要仅靠鼠标悬停 tooltip 才能读全。
- 【建议约定】弹性子项保留 `min-width: 0`；标题可省略，错误原因和操作步骤应换行。
- 【建议约定】长篇帮助可限制阅读宽度，但表格、素材网格与画布不套用统一窄栏。
- 【建议约定】检查中文、英文长串、空格、放大文字与缺字回退；不以缩小字体避免溢出。

**The Utility Scale Rule.** 优先复用既有 typ-* 排版角色；区分语义排版与基础 fs 尺度，不为单页另造字号体系。

### 跨项目字体加载与 fallback
【建议约定】frontmatter 的 `fontFamily` 是候选字体栈，**声明字体栈不等于字体已加载**。目标项目保留自身的字体加载方式（本地资源、构建器字体模块或既有样式入口），不复制来源入口或引入整个字体依赖包；需要增加资源时先核对字体文件来源、授权、分发及子集许可，并检查 CSP、资源路径与离线部署条件。

【建议约定】可在命名空间内映射 body / title / caption / button / code 字体角色，沿用本文完整 fallback 栈；Inter 缺失时允许系统 UI 与中文字体回退，代码角色允许系统 monospace 回退。不要为视觉迁移强改目标全站字体。使用目标现有加载与显示策略避免不可读的空白文字，并检查实际加载成功的字族、字重、中文缺字、数字宽度和换行；fallback 的字面不同会影响行高与截断，应记录差异而非承诺像素一致。

## Layout

### 外壳、留白与滚动归属
【源码已见】AppWorkspaceShell 使用 `h-dvh`、flex 与 `overflow-hidden` 分开导航和内容舞台，子舞台保留 `min-h-0` / `min-w-0`。基础侧栏变量为展开 250px、折叠 67px，外壳 gutter 为 6px、卡片间隙为 4px；产品层还会通过 reference 变量覆盖尺寸，调用方不应重复硬编码这些宽度。

【源码已见】小于 1024px 时侧栏开关走移动展开状态，显示遮罩，导航后收起；桌面折叠状态单独保存。1024px 是壳层逻辑阈值，不代表每一个产品组件都使用同一个断点。

| WorkspacePage 参数 | 默认 | 已见效果与选择依据 |
| --- | --- | --- |
| `grid` | `false` | 加工作区网格背景类，不是集合列布局开关 |
| `fluid` | `false` | 为 true 时内层 `h-full w-full`，绕过默认 padding 与 section 内容类 |
| `scroll` | `true` | 滚动类与 `overflow-y-auto` 属于外层 main，不是内层 div |
| `sectionPage` | `true` | 为 main 加 section 页类；非 fluid 时内层也加对应内容类 |
| `className` | 无 | 传给 main；业务专属类可能触发后续 CSS 覆盖 |

- 【源码已见】普通内层 padding 为 12px，`sm` 为 16px，`xl` 横向为 20px；源码的 `xl:px-5` 不改变纵向 padding。
- 【源码已见】产品集合页另有居中宽度与上 24px / 下 48px 节奏；LibTV 项目库改为全宽、横向 40px，不能推广给所有列表。
- 【建议约定】普通列表保留外层 main 滚动；不要再给每个卡片区、工具栏父级添加纵向滚动。
- 【建议约定】全高编辑器使用 `fluid scroll={false}` 后，必须明确一个有界内部滚动区；`fluid` 本身不关闭外层滚动。
- 【建议约定】表格横向滚动只归表格区域，纵向仍优先归页面；滚动容器不可裁掉焦点环、弹层或底部操作。

### 配方 A：集合 / 项目列表
顺序为 PageHeader → ListToolbar → 内容状态或 CollectionGrid → PaginationBar。主操作放 actions，统计/状态放 meta，搜索与主要筛选同一基线，批量操作作为单独可识别区域。

【源码已见】CollectionGrid 初始单列，`sm` 起为 `repeat(auto-fill,minmax(248px,1fr))`，间距 `gap-4`，上距 `mt-4`。产品 CSS 的 canvas 集合另有 244px 最小列与专属间距；LibTV 封面为 16:9，普通 canvas 集合可为 16:10，二者不要混用。

以下为可组合 TSX，所有业务回调由 props 提供；`items` / `total` 代表调用方完成查询与分页后的结果，示例不伪造请求或静默筛选。

```tsx
import { Button, Input } from "antd";
import { Plus } from "lucide-react";
import {
  WorkspacePage, PageHeader, ListToolbar, CollectionGrid, PaginationBar,
} from "@/components/layout/workspace-page";
import { EmptyState } from "@/components/ui/product/empty-state/empty-state";

type Project = { id: string; name: string; href: string };
type ProjectListProps = {
  items: Project[];
  query: string;
  current: number;
  pageSize: number;
  total: number;
  onQueryChange: (value: string) => void;
  onPageChange: (page: number, pageSize: number) => void;
  onCreate: () => void;
};

export function ProjectList(props: ProjectListProps) {
  const { items, query, current, pageSize, total } = props;
  return (
    <WorkspacePage>
      <PageHeader title="项目" description="管理已有项目或开始新的创作"
        meta={<span className="typ-caption">共 {total} 项</span>}
        actions={<Button type="primary" icon={<Plus aria-hidden />}
          onClick={props.onCreate}>新建项目</Button>} />
      <ListToolbar active={query.length > 0}
        onReset={() => { props.onQueryChange(""); props.onPageChange(1, pageSize); }}>
        <Input aria-label="搜索项目" placeholder="搜索项目" value={query}
          onChange={(event) => {
            props.onQueryChange(event.target.value);
            props.onPageChange(1, pageSize);
          }} />
      </ListToolbar>
      {items.length === 0 ? (
        <EmptyState title={query ? "没有匹配的项目" : "还没有项目"}
          description={query ? "尝试其他关键词，或清除搜索。" : "创建第一个项目开始创作。"}
          action={query
            ? <Button onClick={() => { props.onQueryChange(""); props.onPageChange(1, pageSize); }}>清除搜索</Button>
            : <Button onClick={props.onCreate}>新建项目</Button>} />
      ) : (
        <CollectionGrid>
          {items.map((item) => (
            <article key={item.id} className="min-w-0 rounded-2xl bg-surface p-4">
              <h2 className="typ-title-sm"><a href={item.href}>{item.name}</a></h2>
            </article>
          ))}
        </CollectionGrid>
      )}
      <PaginationBar current={current} pageSize={pageSize} total={total}
        onChange={props.onPageChange} itemLabel="项" />
    </WorkspacePage>
  );
}
```

【建议约定】`href` 使用应用认可的内部目的地址；示例 article 是静态容器，真正的导航入口是链接。卡片有更多菜单或复选框时，不把整个容器做成嵌套交互的按钮。

### 配方 B：数据表 / 管理列表
- 使用 PageHeader → ListToolbar → TableSurface → PaginationBar，表格列、选择与请求状态由业务页面拥有。
- 【源码已见】TableSurface 只负责外框、上距、`min-w-0` 与裁切，不提供列定义、数据请求或分页状态。
- 【建议约定】表格数据与分页作为受控业务状态传入；若使用 AntD Table，关闭其内建分页以免双分页。
- 【源码已见】PaginationBar 接收 `current`、`pageSize`、`total`、`onChange(page,pageSize)`；默认每页选项为 20 / 50 / 100。
- 【源码已见】`total <= pageSize && current === 1` 时默认隐藏；`alwaysShow` 可保留。修改每页数量回调第 1 页。
- 【建议约定】搜索、筛选和删除后由调用方校正页码与 total；分页组件不会自动请求或修复过期页码。
- 【建议约定】数值、日期和状态列保持扫描对齐；横向溢出交给表格本身，不让整页被宽列撑开。

### 配方 C：全高详情 / 双区编辑
```tsx
import type { ReactNode } from "react";
import { WorkspacePage, PageHeader } from "@/components/layout/workspace-page";

type DetailFrameProps = { title: string; actions?: ReactNode; children: ReactNode };
export function DetailFrame({ title, actions, children }: DetailFrameProps) {
  return (
    <WorkspacePage fluid scroll={false} sectionPage={false}>
      <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden">
        <div className="shrink-0 p-4"><PageHeader title={title} actions={actions} /></div>
        <div className="min-h-0 min-w-0 flex-1 overflow-y-auto p-4">{children}</div>
      </div>
    </WorkspacePage>
  );
}
```

【建议约定】该配方只有正文区拥有纵向滚动，标题保持在布局中而非额外 fixed。双区详情在现有断点下先纵向堆叠，空间足够才并排；保留 DOM 阅读顺序。空间画布应沿用已有画布框架，不拿此配方替换其缩放、停靠与手势体系。

### 响应式检查顺序
1. 【源码已见】PageHeader 初始纵向，`sm` 起横向对齐；actions 可换行，主内容可收缩。
2. 【源码已见】ListToolbar 初始纵向，`lg` 起主区和尾部操作横向分布；内部筛选可换行。
3. 【建议约定】复用源文件里的 `sm` / `lg` / `xl` 条件，不另宣布一套全站像素断点。
4. 【建议约定】窄屏先保留标题、搜索和主操作，把次要操作换行或收进已存在的菜单，而不是缩小文字。
5. 【建议约定】核对长名称、放大文字、软键盘出现与内容不足一屏时的布局；确认仅预期区域出现滚动条。
6. 【源码已见】700px 等阈值只出现在特定项目库/弹窗规则；sidecar 记录的是局部来源，不是新增通用断点。

### 跨项目框架无关结构与路由边界
【建议约定】下列是结构伪代码，不依赖 React、AntD、Tailwind 或 `@/` 路径，不新增固定尺寸。每个页面只选择一个 main；若目标壳层已有 main，页面内容改用 section。`migration-*` 为建议局部类名，均限制在命名空间内。

```text
section[data-design="workspace"][data-theme="light|dark"] 适配根
├─ header.migration-topbar：目标已有身份入口与工具（保留真实回调）
├─ nav[aria-label="工作区导航"]：目标路由链接、当前页 aria-current
└─ main#workspace-content.migration-stage：标题关联、min-width/min-height 可收缩
   ├─ 普通列表（main 负责纵向滚动）
   │  ├─ header：h1 + 说明 + 元信息 + 主操作 button
   │  ├─ form[role="search"]：label + 受控搜索 + 业务筛选
   │  ├─ section[aria-label="项目列表"]：article + 标题链接，或真实加载/空/错误态
   │  └─ nav[aria-label="分页"]：受控页码与真实翻页回调
   ├─ 数据表（替代列表内容，不额外嵌套 main）
   │  └─ 有名称的表格横向滚动区 → table + caption + th[scope] + tbody
   │     分页仍位于表格之外；纵向优先归 main
   └─ 全高详情（替代普通列表，main 不滚动）
      ├─ header：h1 + 返回链接 + 保存等真实操作
      └─ 有界正文滚动区：section 编辑内容 + aside[aria-label="详情信息"]
         窄屏按阅读顺序堆叠，只有明确需要时才分别滚动
```

【建议约定】适配根与舞台使用目标布局机制实现 flex/grid 收缩链；固定视口壳层中传递 `min-width: 0`、`min-height: 0`，普通文档流则不强加全高。列表/表格避免双重纵向滚动；全高详情明确正文滚动边界，表格只在自身区域横向溢出，必要时按目标无障碍方案让该滚动区可键盘访问。不要用 overflow 裁掉焦点或浮层，也不照搬来源侧栏宽度和局部断点。

【建议约定】导航菜单从目标原路由与权限结果构建，保留深链接、参数、返回、刷新和移动端收起逻辑。沿用目标路由组件，不能把来源路由名或菜单数据硬贴进去，更不能用隐藏菜单代替权限校验。壳层仅适配布局插槽与视觉，身份、守卫、请求和持久化仍由目标原实现拥有。

## Elevation & Depth

【源码已见】系统以明度分层、细边界和选择性软阴影共同表达层级。普通工作区卡片多为平面材质，后台卡片明确无阴影；浮层需要不透明背景，避免下层内容透出影响文字可读性。canvas/director 的 z-index 与暗色浮层只属于专用空间。

### 阴影词汇
- classic 卡片软影：浅色 `0 2px 7px #0f172a14`，深色 `0 2px 7px #00000061`。
- classic 悬停软影：浅色 `0 12px 30px #0f172a24`，深色 `0 12px 30px #0000007a`。
- classic 浮层软影：浅色 `0 26px 72px #0f172a33`，深色 `0 26px 72px #0000009e`。
- 以上是既有 skin 阴影词汇，不表示所有卡片必须启用；产品表面可能明确绑定 `none`。
- 【建议约定】引用 `--elevation-card`、`--elevation-card-hover`、`--elevation-overlay` 或所属产品变量，不把阴影复制到每层容器。

### 动效与反馈
- 【源码已见】classic 快速反馈为 120ms，常规反馈为 180ms；工作区 easing 为 `cubic-bezier(0.16, 1, 0.3, 1)`。
- 【源码已见】IconButton 按压缩放用 motion-safe；自研 Select 的过渡与箭头旋转有 motion-reduce 分支。
- 【建议约定】hover 只做轻微色调变化、已有封面的轻抬升或图像缩放，不新增弹跳、持续闪烁或逐卡片入场。
- 【建议约定】补齐 reduced-motion 时关闭非必要位移与缩放，保留状态文字；这里不保证所有既有动效都已覆盖。
- 【建议约定】不要把加载完成与过渡结束绑定；动画不能阻挡操作或延后呈现错误。

**The Flat-at-Rest Rule.** 普通工作区卡片静止时保持克制的明度层次；只有所属表面明确要求时，才使用悬停抬升或更强浮层深度。

## Shapes

【源码已见】classic 基础按钮圆角为 6px，基础 Input 还可采用更小的独立圆角；产品工作区 AntD 控件常用 12px、卡片 16px、Modal 20px。已有 4 / 6 / 8 / 12 / 16 / 20px 等尺度，不把所有控件拉成同一轮廓。frontmatter 的 control 指产品工作区几何，不是全局替换规则。

| 家族 | 已见默认几何 | 不应推导的结论 |
| --- | --- | --- |
| 工作区 AntD | 标准高度 38px，小号 30px，大号 44px | 自研 Select 也必须 38px |
| 基础 AntD | 主题标准高度 36px，小号 30px，大号 42px，可被皮肤覆盖 | 后台和产品工作区同密度 |
| ToolButton | xs / sm / default / lg 为 24 / 28 / 32 / 36px | 可以用 children 当文字标签 |
| IconButton | xs / sm / default / lg 为 24 / 28 / 32 / 36px 正方形 | 图标按钮天然有可访问名称 |
| 自研 Select | md 为 32px，sm 为 28px，rounded-md | 它继承工作区 AntD Select 的全部属性 |

【建议约定】封面圆角负责裁切图像，外框保留焦点可见空间。LibTV 封面使用 16:9 与 12px 圆角，不强改所有普通集合封面的比例。图标尺寸交给组件档位，不用调用方的 icon className 覆盖它。

【源码已见】工作区与画布的 AntD 输入、选择控件及基础 Radix Select 使用单层边框表达焦点，不叠加外圈阴影；错误／警告保留状态边框。按钮、链接及画布复选框／单选框继续保留独立键盘焦点提示，首页和画布主编辑区沿用其既有无聚焦亮边约定。

## Components

### 选择与复用表
路径均相对 `web/src/`；示例使用项目 `@/` 别名，保持实际模块路径，不假设存在统一 barrel 导出。

| 场景 | 优先组件 / 来源 | 真实契约与边界 |
| --- | --- | --- |
| 普通提交、创建、重试 | `Button` from `antd` | 继承所在 ConfigProvider；没有本文杜撰的通用 Button 导出 |
| 图标触发、关闭、刷新 | `ui/base/buttons/icon-button` | `icon={RefreshCw}` 传 Lucide 引用，必须 `aria-label` |
| 持久工具 / 展开面板 | `ui/base/buttons/tool-button` | `icon={<SlidersHorizontal />}`，文字走 `label`，`active` 与 `expands` 决定语义 |
| 字符串单选 | `ui/base/select/select` | `value` / `onChange` / `options`，命名为 `ariaLabel`，默认 md |
| 搜索、多选或复杂既有表单 | 沿用页面的 AntD 控件 | 自研 Select 无 search / multi，不做机械替换 |
| 补充短提示 | `ui/base/tooltip/tooltip` | `title` / `placement` / `delay` / `children`；不替代标签 |
| 实体状态 | `ui/base/badges/status-badge` | `tone`、`variant`、`size`、`label`；不是筛选按钮 |
| 面板 / 列表局部空态 | `ui/product/empty-state/empty-state` | `icon` 是 Lucide 引用；`size="compact"` 用于紧凑区域 |
| 页面级空态 / 错误 / 加载 | `layout/workspace-state` | WorkspaceState 的 icon 是 variant 字符串，不是 Lucide 引用 |
| 页面与标题 | `layout/workspace-page` | WorkspacePage + PageHeader；避免复制壳层 |
| 筛选、网格、表格框、分页 | `layout/workspace-page` | ListToolbar / CollectionGrid / TableSurface / PaginationBar，各司其职 |

### 标题、工具栏与容器
- 【源码已见】PageHeader 的 `title` / `description` 是字符串，`meta` / `actions` / `leading` 为 ReactNode；leading 放返回入口等前置内容。
- 【源码已见】ListToolbar 的 `children` 必填；`filters` 是筛选区，`activeFilters` 是已应用条件，`trailing` 是右侧附加操作。
- 【源码已见】`filtersAlwaysVisible` 跳过筛选开关；`active=true` 的 effect 会打开筛选区，但随后仍可由用户关闭。
- 【源码已见】只有 `active && onReset` 才显示重置；active 不计算条件，也不执行过滤，业务方维护真实筛选状态。
- 【建议约定】列表框只包内容，不包整个页面；静态卡片没有 pointer 光标或伪点击效果，导航用链接，动作使用 button。
- 【建议约定】弹窗沿用页面已有浮层体系；本文没有新的 Dialog 导出。焦点圈定、Escape、关闭后恢复焦点是目标约定，不能由圆角或组件名称推断已实现。

### ToolButton / IconButton：相似外观，不同 API
```tsx
import { useState } from "react";
import { Grid2X2, RefreshCw, SlidersHorizontal } from "lucide-react";
import { ToolButton } from "@/components/ui/base/buttons/tool-button";
import { IconButton } from "@/components/ui/base/buttons/icon-button";
import { Tooltip } from "@/components/ui/base/tooltip/tooltip";

type ViewToolsProps = { refreshing: boolean; onRefresh: () => void };
export function ViewTools({ refreshing, onRefresh }: ViewToolsProps) {
  const [grid, setGrid] = useState(true);
  const [filtersOpen, setFiltersOpen] = useState(false);
  return (
    <div className="flex flex-wrap items-center gap-2">
      <ToolButton icon={<Grid2X2 aria-hidden />} label="网格视图"
        active={grid} aria-pressed={grid} onClick={() => setGrid((value) => !value)} />
      <ToolButton icon={<SlidersHorizontal aria-hidden />} label="筛选" expands
        active={filtersOpen} aria-expanded={filtersOpen} aria-controls="view-tools-filters"
        onClick={() => setFiltersOpen((value) => !value)} />
      <Tooltip title="刷新列表" placement="bottom">
        <IconButton icon={RefreshCw} aria-label="刷新列表" loading={refreshing}
          onClick={onRefresh} />
      </Tooltip>
      <div id="view-tools-filters" hidden={!filtersOpen}>在此组合业务筛选控件</div>
    </div>
  );
}
```

【源码已见】ToolButton 渲染 `label`，不把 children 作为标签输出；loading 替换图标并禁用。`expands=false` 时 active 对应 pressed，`expands=true` 时对应 expanded；未激活时实现默认省略 false 属性，上例显式提供布尔语义。图标 JSX 不必自行指定尺寸。

【源码已见】IconButton 的 active 只设置 `data-active` 装饰，不自动产生 `aria-pressed`。若用于切换，调用方同时传 `active={selected}`、`aria-pressed={selected}`；若展开面板则传 expanded / controls，不混用两套含义。纯触发操作无需 pressed。

【源码已见】Tooltip 默认 delay 为 350ms，title 为空则直接返回 children。它用 inline-flex span 包裹触发器；实际键盘 focus 是否能触发当前包装组合仍需验证，不能宣称此示例已经通过测试。关键名称在 IconButton 的 aria-label 中独立存在；不要把必需说明只放在 tooltip 里。

### Select / 输入：控制值与标签
```tsx
import { useState } from "react";
import { Select } from "@/components/ui/base/select/select";

type SortKey = "updated" | "name";
export function SortControl() {
  const [sort, setSort] = useState<SortKey>("updated");
  return (
    <Select<SortKey> ariaLabel="项目排序" size="md" value={sort}
      onChange={setSort} options={[
        { value: "updated", label: "最近更新" },
        { value: "name", label: "名称" },
      ]} />
  );
}
```

- 【源码已见】自研 Select 只接受字符串值，options 的 label 为 ReactNode，可设 disabled / title；外层默认占满可用宽度。
- 【源码已见】无远程搜索、多选、loading 或 `labelInValue` API；数值 pageSize 的 PaginationBar 内部使用的是 AntD Select，不是此组件。
- 【源码已见】`allowClear` 当前会发出 undefined，但回调类型仍为 `(value: V) => void`；上例有意不启用。启用前必须显式处理这项实现/类型不一致，不能假设清空仍返回字符串。
- 【源码已见】清空入口是 `tabIndex={-1}` 的内部 span；不要据此宣称清空路径已经覆盖键盘访问。
- 【建议约定】输入要有可见 label 或可靠可访问名称；placeholder 只是示例内容，不是标签。错误说明与字段关联，保留用户输入。
- 【建议约定】需要搜索、多选或复杂表单联动时保留已验证的 AntD API，不给自研 Select 塞入未支持 props。

### StatusBadge：文字承担含义
```tsx
import { StatusBadge } from "@/components/ui/base/badges/status-badge";

export function SyncStatus({ syncing }: { syncing: boolean }) {
  return <StatusBadge tone={syncing ? "loading" : "success"} variant="outline"
    label={syncing ? "正在同步" : "已同步"} />;
}
```

【源码已见】tone 为 `neutral | success | warning | error | loading`；outline 默认是淡底、色点与文字，filled 为语义色淡底胶囊，不带圆点；size 为 default / sm。`label` 承担文本，不能只留色点让用户猜。组件本身不自动提供 live region；【建议约定】需要播报异步更新时由稳定父区域以合适频率提供 `aria-live="polite"`，避免每个列表项同时播报。

### 空 / 加载 / 错误不是同一种占位
| 场景 | 选择 | 文案与动作（建议约定） |
| --- | --- | --- |
| 首次没有资源 | EmptyState 或页面级 WorkspaceState | “还没有项目”，解释下一步，提供创建 |
| 搜索 / 筛选零结果 | EmptyState | “没有匹配结果”，保留条件，提供清除而非强推创建 |
| 首次加载 | WorkspaceLoadingState | 使用有内容结构的骨架，不先闪现空态 |
| 已有内容正在刷新 | 原内容 + 局部 busy 提示 | 尽量保留上下文，禁止重复提交相关动作，不遮掉全部导航 |
| 请求失败 | WorkspaceErrorState | 说明可恢复原因，提供真实 onRetry；失败不伪装为空列表 |
| 无权限 / 不可用 | 业务明确说明 | 不鼓励无意义重试，不把授权失败隐藏为零结果 |

```tsx
import { Button } from "antd";
import { Inbox } from "lucide-react";
import {
  WorkspaceState, WorkspaceErrorState, WorkspaceLoadingState,
} from "@/components/layout/workspace-state";
import { EmptyState } from "@/components/ui/product/empty-state/empty-state";

type ContentStateProps = {
  state: "loading" | "error" | "empty" | "no-results";
  onRetry: () => void;
  onCreate: () => void;
  onClear: () => void;
};
export function ContentState({ state, onRetry, onCreate, onClear }: ContentStateProps) {
  if (state === "loading") return <WorkspaceLoadingState label="正在加载项目" rows={3} />;
  if (state === "error") return <WorkspaceErrorState onRetry={onRetry}
    description="无法获取项目列表，请稍后重试。" />;
  if (state === "no-results") return <EmptyState icon={Inbox} size="compact"
    title="没有匹配结果" description="调整关键词或清除筛选。"
    action={<Button onClick={onClear}>清除筛选</Button>} />;
  return <WorkspaceState icon="empty" title="还没有项目"
    description="创建一个项目开始创作。"
    action={<Button type="primary" onClick={onCreate}>新建项目</Button>} />;
}
```

【源码已见】WorkspaceState 的 icon 是 WorkspaceSignalIconVariant 字符串，示例使用已见的 `empty`，错误/加载封装使用 `error` / `loading`；EmptyState 则传 `Inbox` 这类 Lucide 引用。前者有 compact 布尔值，后者是 size 档位，不能互换。

【源码已见】WorkspaceLoadingState 提供 `aria-busy="true"` 与 `aria-live="polite"`、默认 3 行骨架；WorkspaceErrorState 只有传入 onRetry 才产生重试按钮。其默认“当前内容不会被覆盖”是文案，不是数据保留机制；页面须真正保留数据，或像示例一样提供准确说明。

### 交互状态矩阵
| 状态 | 源码已见 | 新组合的建议约定 / 验收点 |
| --- | --- | --- |
| Default | ToolButton 透明或弱底，文字低强调 | 仍可识别入口；不要全部做成主操作 |
| Hover | surface-hover 与强前景，封面可有轻缩放 | 键盘和触屏也能找到关键动作，不只在 hover 暴露 |
| Active 按压 | IconButton 有按压反馈，主按钮有 active 色 | 只是瞬时反馈，不等同业务选中 |
| Selected / active 持久态 | ToolButton 用 surface-active + foreground | aria-pressed 或 aria-expanded 与业务状态一致 |
| Focus-visible | 输入与选择控件采用单层焦点边框，按钮保留可见焦点提示 | 焦点不被裁切，顺序符合阅读与操作顺序 |
| Disabled | 按钮 disabled + 降低不透明度 | 解释禁用原因；不能只靠颜色或 pointer-events 禁用 |
| Loading | 两类按钮 spinner + disabled + aria-busy | 文案描述进行中操作，避免重复提交，结束后解除 |
| Error | WorkspaceErrorState 可提供重试 | 表单错误贴近字段且可读；不清空用户编辑 |
| Empty | 空态有标题、说明和可选 action | 区分未创建与零结果，动作可达且有意义 |
| Overlay open | Select 有受控 open、外部 pointerdown 关闭 | 针对实际触发器核验焦点、Escape、关闭后返回位置 |

### 预览与生产的边界
`.impeccable/design.json` 的 HTML / CSS 是无框架、shadow DOM 可展示的示意 primitive，不是新的生产组件库。预览包含工具按钮、主按钮、静态卡片、语义封面链接、导航、输入框与状态徽章共 7 项；都用 ds- 前缀和带 fallback 的语义变量。预览仅演示 CSS 状态，不模拟请求、路由、选择状态机或 React Aria 行为。

### 跨栈组件映射与依赖边界
【建议约定】先用目标库的主题能力，再补少量适配组件与 scoped CSS；不为视觉迁移更换框架或安装来源项目全部依赖。下表的 **target adapter** 指建议在目标项目新增的薄适配层，不是本仓库已有模块、导出或可直接导入的包。

| 视觉职责 / 来源参考 | React + AntD 目标 | 其他 React 库目标 | Vue / 其他技术栈目标 |
| --- | --- | --- | --- |
| 壳层、PageHeader、工具栏 | 原目标壳层 + 主题配置 + 布局 adapter | 原路由壳层 + 库布局插槽 / adapter | 原布局组件或语义 HTML + 局部样式 |
| Button、Input、Select、表单 | 保留目标 AntD 控件及表单校验，按所属表面配置主题 | 保留目标库控件、provider 与验证 API | 保留目标库或原生控件及绑定/校验方式 |
| 工具按钮、图标按钮、徽章 | 用目标按钮和图标封装 label、状态语义 | 用目标库相应组件；不要求 Lucide | 用目标组件 / 原生 button 与文本状态 |
| 集合网格、TableSurface、分页 | 保留 Table 列定义和受控分页，adapter 只管框架 | 目标表格/分页继续拥有原契约 | 保留原表格与分页事件；布局用 grid/flex |
| 空态、错误、加载 | 目标状态组件 + 真实重试/清除回调 | 沿用目标异步状态模型 | 沿用目标数据流与状态组件 |
| Tooltip、菜单、弹窗 | 目标浮层 API + 独立主题 / portal 配置 | 目标库 overlay 与焦点机制 | 目标库浮层或已有可访问实现，不手搓视觉替代行为 |

【建议约定】适配层只接收目标已有的值、事件和内容插槽；保留值类型、清空语义、选中键、校验时机、loading/disabled 行为及回调参数，不因外观相似机械重命名 API。没有等价组件时先做小范围包装，不迁移来源 store、网络层或状态机。

#### 源码参考清单：只提取视觉职责
| 来源仓库路径 | 可参考部分 | 不可直接搬运 / 依赖边界 |
| --- | --- | --- |
| `web/src/lib/skin-themes.ts`、`web/src/lib/app-theme.ts` | 已有皮肤角色与所属表面主题 | 前者皮肤模型、后者 AntD 配置不等于目标已有主题 API |
| `web/src/styles/globals.css`、`web/src/styles/workspace-product.css` | 变量角色、层叠顺序与产品局部覆盖 | 不能整文件覆盖目标样式；局部产品例外不提升为通用规则 |
| `web/src/components/layout/app-top-nav.tsx` | 顶栏分区、导航和工具入口的视觉组织 | 混有 user store、runtime、local-mode、desktop update、command palette；禁止整文件复制或迁移这些业务副作用 |
| `web/src/components/layout/workspace-page.tsx` | WorkspacePage、PageHeader、ListToolbar、网格、表格框与分页职责 | 有 AntD、Lucide、`cn` 与 Tailwind 依赖；不能只复制 TSX 后假设目标自动支持 |
| `web/src/components/layout/workspace-state.tsx` 与上文 `ui/base/` / empty-state 路径 | 状态区结构、标签与交互语义 | 图标、样式、类型和组件 API 需按目标能力翻译，不照搬别名导入 |
| `web/package.json` | 来源依赖背景，按需核对版本与实现条件 | 不是目标安装清单，也不是要求保持相同依赖版本 |

【建议约定】维护目标映射表与不一致记录：每项记录来源角色/组件、目标路径与组件 API、明暗主题入口、portal 方案、保留的业务回调/受控状态、已知差异、证据与待确认项。字体 fallback、局部密度、目标库不可覆盖的几何或缺少截图的布局都应如实记录，不能以禁用真实功能换取外观一致。

## Do's and Don'ts

### Do:
- Do 保留浅色与深色，并通过现有皮肤模型处理自定义覆盖。
- Do 使用 Inter 界面字体与 JetBrains Mono 代码字体，复用既有排版角色。
- Do 沿用 4px 间距网格与页面既有留白，确认所属产品覆盖后再组合布局。
- Do 明确页面、表格和编辑区的滚动归属，保留 min-width: 0 与 min-height: 0 的收缩链。
- Do 按真实 API 复用 AntD 与自研组件，区分图标引用、JSX 图标与 variant 字符串。
- Do 分别表达悬停、按下、选中、焦点、禁用、加载、空态与错误。
- Do 让状态文字、操作标签与键盘焦点独立可用，再把 tooltip 当作补充。
- Do 保留 LibTV 的 16:9 封面与克制反馈，不把局部比例推广到所有集合。

### Don't:
- Don't 把 Quiet utility 写成已经由用户确认的品牌承诺。
- Don't 把 director/canvas 暗色 token 或 primitive OKLCH 值当作全局工作区最终配色。
- Don't 把 38px、12px 圆角或单一字体尺寸强制应用到所有控件。
- Don't 发明通用 Button / Dialog 导出，或给自研 Select 添加未支持的搜索、多选属性。
- Don't 用可聚焦 article 模拟链接，或把菜单与复选框嵌套进整卡按钮。
- Don't 移除焦点、只靠颜色传达状态，或只靠 hover 暴露关键操作。
- Don't 用空列表掩盖请求失败，或把确认、数据保留和焦点管理的建议写成已实现事实。
- Don't 把预览 CSS 当作生产源码，也不要宣称完成了未执行的浏览器或无障碍验证。

### 无障碍交付清单（建议约定，逐页验证）
- [ ] 页面有清晰主标题，分区标题层级合理；main 不重复嵌套，导航与动作使用正确语义。
- [ ] 纯图标按钮有 aria-label；可见标签与可访问名称一致，不依赖 tooltip 命名。
- [ ] Tab 顺序合理，Enter / Space 可触发原生按钮，焦点始终可见且不被 overflow 裁切。
- [ ] 切换与展开语义正确，aria-pressed / aria-expanded / aria-controls 对应真实状态与目标。
- [ ] 实际 Tooltip 包装组合可由键盘触发；不能触发时关键说明仍有非悬停入口。
- [ ] Select 可完成键盘选择与关闭；如使用清空，额外处理 undefined 与键盘清空入口。
- [ ] 每个字段有标签；错误与说明关联，提交失败保留输入并引导到可修复位置。
- [ ] 普通文字对比度达到 4.5:1，大字及必要非文本边界达到适用的 3:1，覆盖明暗与自定义皮肤。
- [ ] 色点、警告和失败有文字含义；动态结果适度播报，不造成整页重复朗读。
- [ ] 弹窗有可访问名称、合适的初始焦点、焦点圈定、Escape 策略和关闭后焦点恢复；逐个验证既有实现。
- [ ] 破坏性操作在确有风险时提供明确对象、后果与确认/撤销路径；这是目标约定，不是全站现状保证。
- [ ] reduced-motion 下去掉非必要位移和缩放；加载、成功与失败仍能通过文字区分。
- [ ] 窄屏、放大文字、长名称与触屏操作不会遮挡主操作；只有有意设计的表格区域横向滚动。
- [ ] 骨架、零结果、初始空态、权限失败和网络错误分别可达，重试与清除操作使用真实业务回调。

### 分阶段跨项目迁移（建议约定）
1. **盘点与留基线**：在目标项目确认技术栈、组件库、样式入口、主题、路由、权限、数据流、字体资源和现有测试。列出不可改的业务/API/数据/权限/路由契约；保留原页面基线、可回退版本及目标原有验证方式。材料不足先记录未知项。
2. **建立映射与隔离**：在目标项目维护角色/组件映射表与不一致记录，配置命名空间、明暗前景/背景色对、目标库独立主题和 portal；暂不批量覆盖页面。
3. **只做一个代表页**：选择具有标题、搜索/筛选、真实列表或表格、分页及浮层的现有页面，以真实接口和受控状态完成纵向切片。先确认浅深色、关键状态、宽窄屏、滚动和交互；没有截图则确认结构与设计语言，并标明不能保证像素一致。
4. **确认后推广**：由用户/维护者确认代表页与差异，再复用薄适配层逐页迁移；每页核对回调、状态、权限与路由，避免批量替换 props 或迁移来源运行时。
5. **验收与交付**：按下列清单实际验证，记录执行环境、证据、未通过项和回滚方式；未执行保持未勾选。交付变更范围、目标映射表、不一致记录与剩余问题，不以预览代替真实页面验收。

### 跨项目验收清单（建议约定，全部未执行）
以下为目标项目待执行项，不表示本文已完成截图对比、浏览器、功能或无障碍验证；已有无障碍清单继续适用。

- [ ] **视觉**：代表页已获确认再推广；明暗的背景/前景、标题层级、控件密度、留白、状态、浮层一致，未迁移区域无样式污染；有截图时按相同视口/缩放对照，没有时记录还原边界。
- [ ] **功能**：真实 API、参数、响应处理与数据模型未变；搜索、筛选、排序、分页、选择、编辑、提交、重试保留原受控状态与回调，无假数据或空处理器替换。
- [ ] **权限与路由**：登录态、授权失败、路由守卫、深链接、参数、返回与刷新保持原契约；未引入来源身份、runtime、local-mode 或更新逻辑。
- [ ] **主题与浮层**：组件库主题独立生效；根内外 portal 在切换明暗后均可读，层级、焦点、关闭与恢复行为正常，无全局 reset 或 `!important` 堆叠。
- [ ] **可访问性**：完成上文逐页清单，覆盖键盘、可访问名称、焦点、实际色对对比度、错误关联、异步播报与 reduced-motion；不能仅凭组件库名称判断通过。
- [ ] **响应式**：在目标支持的手机、平板、桌面视口及文字放大下核对换行、触屏和软键盘；滚动仅在预期区域发生，主操作、导航与表格信息仍可达。
- [ ] **资源与依赖**：字体确实加载或 fallback 可接受，授权与部署路径已确认；未换框架、未安装来源全部依赖，未导入来源别名或全局样式。
- [ ] **回归与回滚**：执行目标已有的相关测试与构建检查，记录结果；验证可撤销局部样式、主题和 adapter 并恢复原页，业务与数据无需迁移，未迁移页面仍正常。
- [ ] **交付记录**：目标映射表、不一致记录、缺失材料、未验证项及分阶段回滚步骤已交接，未把建议或未知项标为已验证事实。

### 可复制给目标项目 AI 的完整中文提示词
【建议约定】将下列提示词与本文一起交给目标项目 AI；截图、来源源码和 sidecar 按材料清单补充即可，不能假设它们已经存在。

```text
你正在一个已有项目中做前端视觉迁移。请阅读随附 DESIGN.md 全文（含 frontmatter），把它作为来源设计语言与组件职责参考，而不是要求安装来源依赖或复制应用。本文中的 web/...、@/...、.impeccable/... 均为来源仓库路径，不是本项目可直接导入的模块。sidecar 如果提供，仅用于预览。

先检查本项目实际框架、组件库、构建与样式入口、主题/字体加载、路由/权限、数据流、受控状态、业务回调和现有测试。说明拟修改范围与实现依据；材料不足请列出未知项并询问必要信息，不要虚构截图、源码或测量。只有文档时能重建设计语言与结构，不能承诺像素级还原，也不能宣称已做未执行的浏览器验证。

硬约束：仅改前端视觉与布局。保留业务流程、真实 API 及请求/响应契约、数据模型、身份认证、权限与守卫、路由地址/参数/深链接、受控状态和回调参数。不得用假数据、空回调或禁用真实功能换外观。不得迁移来源 user store、runtime、local-mode、desktop update 或 command palette 业务；app-top-nav.tsx 只能参考视觉分区，不能整文件复制。workspace-page.tsx 依赖 AntD、Lucide、cn、Tailwind，不可假设本项目具有这些依赖。

优先本项目组件库主题、组件与样式机制；不更换框架，不安装来源全部依赖，不复制整份 globals.css，不新增全局 reset，不堆叠 !important。建立来源角色/组件到本项目 token、路径、组件 API 的映射表，以及差异/未知项记录。target adapter 只是建议你在本项目新增的薄适配层，不是来源已有导出；只封装视觉插槽，继续调用本项目真实业务逻辑。

以 [data-design="workspace"] + data-theme 或本项目等效的局部隔离机制实现；避免变量名冲突。按 DESIGN.md 的已知角色/数值映射明暗背景与前景，不造新品牌或未经验证的最终尺寸；hover、按压、选中、焦点、禁用和加载分别处理。组件库 provider/主题独立配置，portal 浮层要继承或同步主题并核对层级与焦点。保留本项目字体加载方式，字体栈不等于已加载；新增字体前检查资源授权，允许并记录 fallback 差异。

布局按壳层、标题、工具栏、列表/表格、分页或详情滚动区分工实现，不复制来源导航数据；沿用本项目原路由和权限。每页只有一个 main，使用语义链接/按钮、表单标签与表头；保留 min-width/min-height 收缩链，明确唯一主要纵向滚动区，表格横向滚动只属于表格。不得破坏键盘、可访问名称、可见焦点、弹层关闭/恢复或响应式阅读顺序。

分阶段实施：先保留原基线与回滚方案，只选择一个有真实搜索/筛选、列表或表格、分页和浮层的代表页，完成主题与适配的最小纵向切片。提交映射、差异与代表页结果，先获得确认再推广其他页面；不要先批量重写所有页面。

验收按 DESIGN.md 的无障碍与跨项目清单进行：覆盖明暗、宽窄屏、文字放大、真实加载/空/零结果/错误/权限态，以及业务、路由、回调、状态和未迁移页面回归。按本项目既有方式运行获准的测试和检查，有截图时在相同视口/缩放对比。所有未执行项保留未勾选，区分源码事实、建议与实际验证。最终交付修改范围、目标映射表、不一致记录、已执行验证及证据、未验证/缺失材料、回滚步骤；不要把静态预览当作功能验收。
```
