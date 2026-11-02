# 首页 New Task 风格改造计划（最终边界版）

## 1. 用户最终约束

本次不是把业务首页改造成独立的视频任务系统，而是：

- 保留当前根路径 `/` 作为首页；
- 保留当前首页已有的业务内容和交互逻辑；
- 使用更新后的 `docs/DESIGN.md` 作为视觉、布局、间距、背景和响应式参考；
- 不把 DESIGN.md 中的 Migoo 业务文案、模板 API 或视频任务协议直接替换进当前项目。

首页内容映射保持不变：

```text
New Task 风格首页
├── 内容类型选择 → 当前已有模块
├── 推荐模板     → 功能演示
├── 最近画布     → 当前最近画布
└── 固定任务输入栏 → 画布助手
```

这是本计划的最高优先级约束。后续实现不得将其改成六个视频类型卡片、真实 Featured templates 或新的统一视频任务提交页。

## 2. 目标页面结构

当前 `/` 首页调整为以下组织方式：

```text
现有应用壳
├── 左侧导航：保持不变
├── 顶部账户状态：保持不变
└── 首页主内容
    ├── DESIGN.md 风格的主背景和暗色氛围
    ├── New Task 风格标题区
    ├── 当前已有创作模块卡片
    ├── 功能演示区
    ├── 登录后的最近画布区
    └── 底部固定／停靠画布助手
```

### 2.1 内容类型选择

内容仍然使用当前已有模块，不改成 DESIGN.md 中的六种 Migoo 视频类型：

```text
我的画布       /canvas
生图工作台     /image
视频创作台     /video
交互图解       /anatomy
创作工作流     /workflows
```

实现要求：

- 保留现有模块路由；
- 保留当前中文文案和真实业务入口；
- 使用 DESIGN.md 的类型卡片视觉语言：媒体感、圆角、低对比度边框、hover 上移、焦点状态、窄屏横向滚动；
- 不增加 `CreationDraft`、`typeId` 或视频类型业务状态；
- 点击模块仍直接进入已有页面。

### 2.2 推荐模板区

页面位置和视觉职责对应 DESIGN.md 的 `Featured templates`，但业务内容保持当前的：

```text
功能演示
```

继续使用已有：

```text
HomeBannerCarousel
HOME_BANNERS
```

保留：

- 图片／视频功能演示；
- 播放预览；
- 现有链接行为；
- 现有弹窗预览；
- 登录和未登录均可查看。

不实现：

- `/api/templates`；
- `VideoTemplate`；
- 模板分页；
- 模板 Use；
- 模板参数合并；
- 模板素材数量校验；
- 新的视频任务 API。

也就是说：**使用 Featured templates 的视觉位置和样式，不改变“功能演示”的真实业务内容。**

### 2.3 最近画布

保留当前最近画布：

- 登录后显示；
- 使用当前账号的数据；
- 保留新建画布；
- 保留画布预览、更新时间、空状态和加载状态；
- 保留查看全部入口；
- 不修改 `useCanvasStore`、`createProject`、账号隔离和同步逻辑。

只迁移 DESIGN.md 的：

- 区块标题层级；
- 卡片圆角和间距；
- 卡片 hover；
- 响应式栅格；
- 与底部画布助手的安全间距。

### 2.4 固定任务输入栏

固定任务输入栏继续使用当前画布助手：

```text
web/src/app/(user)/canvas/components/canvas-assistant-composer.tsx
```

当前业务能力保持不变：

- 提示词输入；
- 图片、视频、音频上传；
- 我的素材；
- 语音输入；
- Agent Skill；
- 文本模型；
- 图片和视频参数；
- 自动提交；
- 推理开关；
- 创建画布并进入画布。

本次只调整其首页容器和视觉表现：

- 使用 DESIGN.md 的底部 Composer Dock 视觉；
- 主区底部停靠；
- 添加透明到不透明的底部渐变遮罩；
- 预留内容底部空间；
- 移动端接近全宽并避开安全区；
- 不覆盖侧栏和顶部状态区；
- 不改为 `VideoTaskDraft`；
- 不改为新的 `POST /api/tasks`；
- 不改现有 Canvas Agent 提交流程。

## 3. 不修改范围

以下应用壳和全局业务边界保持不变：

```text
web/src/components/layout/app-workspace-shell.tsx
web/src/components/layout/workspace-page.tsx
web/src/app/(user)/layout.tsx
```

保持不变：

- 左侧导航项目和路由；
- 侧栏折叠；
- 移动端导航抽屉；
- 顶部账户信息和可用算力点；
- 用户菜单；
- 登录拦截；
- 主题 Provider；
- 账号数据同步；
- 画布 Store；
- 现有素材和画布业务 API。

`docs/DESIGN.md` 中 Migoo 的导航文案、积分 `1,000`、`3-day trial`、`Migoo` 模型和英文免责声明，只作为视觉参考，不替换当前项目真实业务文案和数据。

## 4. 主要修改文件

```text
web/src/app/(user)/page.tsx
web/src/app/(user)/home.module.css
```

允许按需要调整首页使用的现有组件，但不为简单转发新增无意义的组件层。

不新增：

```text
/new-task
/api/templates
/api/tasks
VideoTaskComposer
VideoTaskDraft
```

如果后续用户另行要求真实视频任务页，再单独制定计划。

## 5. DESIGN.md 样式迁移范围

### 5.1 背景层

按 DESIGN.md 的星云工作台方向调整首页主内容：

- 深色宇宙／星云氛围；
- 背景位于主内容后方；
- `pointer-events: none`；
- 深色遮罩保证文本对比度；
- 不阻塞首屏；
- 使用本项目自有、授权或已有资源；
- 不复制 Migoo 远程资源；
- 浅色主题必须有安全退化，不把页面强制锁死为黑色。

如项目现有资源不足，先使用现有本地／授权视觉资源或 CSS 氛围层，不下载或嵌入未授权远程资源。

### 5.2 标题区

保留当前产品中文内容和真实业务语义，只迁移 DESIGN.md 的布局特征：

- 主标题居中或视觉中心突出；
- 副标题弱化；
- 上方留白约 64px 级别；
- 进入页面有轻微上浮渐入；
- `prefers-reduced-motion` 时关闭动画。

不强制替换为：

```text
Turn ideas into videos
```

因为本次内容文案保持当前项目业务内容不变。

### 5.3 模块卡片

使用 DESIGN.md 类型卡片的视觉语言，但内容仍是当前模块：

- 约 108px 以上的稳定卡片高度；
- 约 16px 内边距；
- 约 20px 圆角；
- 约 16px 间距；
- 横向 CSS Grid 或窄屏横向滚动；
- hover 轻微上移和阴影；
- 不改变卡片尺寸导致布局跳动；
- 支持键盘焦点和 reduced motion。

### 5.4 功能演示区

按 DESIGN.md 模板区的视觉密度和媒体展示方式调整当前功能演示：

- 标题和辅助说明分层；
- 媒体缩略图使用服务端缩略图和渐进加载；
- 图片和视频预览不直接加载原始大媒体；
- 播放标识只表示可预览；
- 卡片 hover 不改变尺寸；
- 移动端改为横向滚动或稳定的单列／双列布局。

不把功能演示数据改名为模板，也不伪造模板字段。

### 5.5 最近画布

按 DESIGN.md 的卡片圆角、间距、悬停、滚动节奏调整，不改变当前数据行为：

- 卡片保留当前画布预览；
- 新建画布卡片保留；
- 登录后显示；
- 画布助手停靠时不遮挡最后一排；
- 移动端两列或单列。

### 5.6 画布助手 Dock

按 DESIGN.md `ComposerDock` 规则改造首页私有容器：

- 桌面端宽度约 `min(800px, calc(100% - 48px))`；
- 底部透明渐变遮罩；
- 固定／sticky 在主内容容器底部；
- 内容区预留 dock 高度；
- 移动端保留约 8px 外边距和安全区；
- 不能覆盖左侧导航、顶部状态和最后一排内容。

组件内部的 Canvas Assistant 控件、文案和业务动作不改。

## 6. 首页 JSX 目标结构

目标结构保持当前业务内容，仅调整层级和样式类：

```tsx
<main className={styles.page}>
    <div className={styles.background} aria-hidden />
    <div className={styles.pageContent}>
        <section className={styles.hero} aria-label="创作入口">
            <header className={styles.heroHeader}>
                当前首页中文标题和副标题
            </header>

            <section className={styles.creationTypes} aria-label="创作模块">
                当前已有模块卡片
            </section>
        </section>

        <section className={styles.section} aria-label="功能演示">
            当前 HomeBannerCarousel
        </section>

        {loggedIn ? (
            <section className={styles.section} aria-label="最近画布">
                当前最近画布
            </section>
        ) : null}
    </div>

    <section className={styles.assistantDock} aria-label="画布助手">
        当前 CanvasAssistantComposer
    </section>
</main>
```

这只是结构目标，不要求机械复制；必须沿用当前已有状态、素材弹窗、上传和提交回调。

## 7. 清理边界

继续清理首页中已经确定不属于当前内容映射的内容：

- 首页提示词精选；
- 未登录时单独切换的作品演示分支。

统一使用当前功能演示，但不删除：

- `/prompts`；
- `/showcase`；
- `ShowcaseGallery`；
- 提示词 API；
- 其他页面独立能力。

## 8. 实施顺序

### 阶段一：保留业务内容，重排首页结构

1. 保持根路径 `/`；
2. 保留当前模块、功能演示、最近画布和画布助手；
3. 移除首页提示词精选和作品演示分支；
4. 不引入六种视频类型和模板业务状态；
5. 保留所有现有回调和状态。

### 阶段二：迁移 DESIGN.md 视觉

1. 主区背景和遮罩；
2. 标题和留白；
3. 模块媒体感卡片；
4. 功能演示媒体网格／流；
5. 最近画布卡片；
6. 画布助手底部 Dock；
7. 主题变量和深浅主题适配。

### 阶段三：响应式和可访问性

1. 桌面端约 1052px 内容宽度和底部输入栏；
2. 平板端模块横向滚动、功能演示列数减少；
3. 移动端模块横滑、卡片两列／单列、助手安全区；
4. 键盘焦点、语义标签和 `aria` 状态；
5. `prefers-reduced-motion`；
6. 不出现页面级横向溢出。

### 阶段四：验证

1. `/` 冷刷新；
2. 未登录首页；
3. 登录后最近画布；
4. 模块跳转；
5. 功能演示预览；
6. 画布助手上传、素材、语音、Skill、提交；
7. 1440px、1099px、834px、390px 视口；
8. 浅色／深色主题；
9. 记录实现截图和待测项。

## 9. 验收标准

### 内容不变

- 根路径仍为 `/`；
- 内容类型仍为当前已有模块；
- 推荐模板位置显示功能演示；
- 登录后显示最近画布；
- 固定输入栏仍为画布助手；
- 现有登录、上传、素材、Skill、语音和创建画布流程不被替换。

### 样式符合 DESIGN.md 方向

- 主区具有深色星云／沉浸式视觉氛围；
- 标题区、类型区、媒体区、底部 Dock 层级清晰；
- 模块卡片采用 DESIGN.md 的圆角、间距、hover 和横向滚动方向；
- 功能演示具有 Featured templates 区域的媒体密度和卡片表现，但文案仍为“功能演示”；
- 画布助手具有固定底部 Composer Dock 的视觉和空间行为；
- 移动端不遮挡内容、不产生页面级横向溢出；
- 浅色／深色主题均可读；
- reduced motion 下无强制动画。

### 明确不做

- 不新增 `/new-task`；
- 不修改左侧导航；
- 不修改顶部账户区业务内容；
- 不新增模板 API；
- 不新增统一视频任务 API；
- 不新增六种视频内容类型；
- 不把当前 Canvas Assistant 改造成视频任务 Composer；
- 不把当前功能演示改造成模板业务。

## 10. 计划依据

- 最新目标和视觉规则：`docs/DESIGN.md`；
- 当前首页实现：`web/src/app/(user)/page.tsx`；
- 当前首页样式：`web/src/app/(user)/home.module.css`；
- 当前模块配置：`web/src/constant/navigation-tools.ts`；
- 当前画布助手：`web/src/app/(user)/canvas/components/canvas-assistant-composer.tsx`。

本计划只更新计划边界，不修改业务代码。
