---
version: alpha
name: Migoo AI Video Generator (reconstructed draft)
description: 从 https://migoo.ai/feature/ai-video-generator 渲染结果还原的深色落地页设计草稿；颜色与字号仅适用于该页，结构规则已在同模板的 ai-presentation-maker 页复核。
colors:
  background: "#000000"
  surface-composer: "#1C1C1F"
  surface-panel: "#111111"
  surface-card: rgba(255, 255, 255, 0.06)
  surface-header-scrolled: rgba(0, 0, 0, 0.75)
  foreground: "#FFFFFF"
  foreground-secondary: rgba(255, 255, 255, 0.87)
  foreground-muted: rgba(255, 255, 255, 0.7)
  foreground-tab: rgba(255, 255, 255, 0.65)
  foreground-placeholder: rgba(255, 255, 255, 0.5)
  foreground-inactive: rgba(255, 255, 255, 0.4)
  foreground-on-light: "#262936"
  border-chip: rgba(255, 255, 255, 0.12)
  border-type-card: rgba(255, 255, 255, 0.1)
  border-template-card: rgba(255, 255, 255, 0.08)
  accent: "#338CFF"
  promo-gradient-start: "#7EB6FF"
  promo-gradient-end: "#D9B9F7"
typography:
  display:
    fontFamily: MigooUIInter
    fontSize: 72px
    lineHeight: 90px
    fontWeight: 500
  hero-description:
    fontFamily: MigooUIInter
    fontSize: 18px
    lineHeight: 36px
    fontWeight: 400
  headline:
    fontFamily: MigooUIInter
    fontSize: 46px
    lineHeight: 64px
    fontWeight: 600
  subtitle:
    fontFamily: MigooUIInter
    fontSize: 22px
    lineHeight: 30.8px
    fontWeight: 400
  feature-title:
    fontFamily: MigooUIInter
    fontSize: 22px
    lineHeight: 28px
    fontWeight: 600
  brand:
    fontFamily: MigooUIInter
    fontSize: 20px
    lineHeight: 32px
    fontWeight: 600
  prompt:
    fontFamily: MigooUIInter
    fontSize: 18px
    lineHeight: 20px
    fontWeight: 400
  card-label:
    fontFamily: MigooUIInter
    fontSize: 18px
    lineHeight: 22px
    fontWeight: 600
  body:
    fontFamily: MigooUIInter
    fontSize: 16px
    lineHeight: 22px
    fontWeight: 400
  tab:
    fontFamily: MigooUIInter
    fontSize: 16px
    lineHeight: 24px
    fontWeight: 400
  tab-selected:
    fontFamily: MigooUIInter
    fontSize: 16px
    lineHeight: 24px
    fontWeight: 600
  label:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 22px
    fontWeight: 400
  caption:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 14px
    fontWeight: 400
rounded:
  composer: 20px
  panel: 16px
  card: 12px
  chip: 10px
  button: 8px
  pill: 30px
spacing:
  gutter: 24px
  section-y: 96px
  section-gap: 36px
  hero-top: 240px
  type-rail-gap: 26px
  template-column-gap: 16px
  template-row-gap: 24px
  tab-gap: 32px
  feature-tab-gap: 72px
components:
  header:
    height: 76px
    backgroundColor: "{colors.surface-header-scrolled}"
    textColor: "{colors.foreground}"
    typography: "{typography.brand}"
  button-try-now:
    backgroundColor: "{colors.foreground}"
    textColor: "{colors.foreground-on-light}"
    typography: "{typography.label}"
    rounded: "{rounded.pill}"
    height: 32px
  composer:
    backgroundColor: "{colors.surface-composer}"
    textColor: "{colors.foreground}"
    typography: "{typography.prompt}"
    rounded: "{rounded.composer}"
    width: 800px
    padding: 16px
  chip:
    backgroundColor: "{colors.surface-composer}"
    textColor: "{colors.foreground}"
    typography: "{typography.label}"
    rounded: "{rounded.chip}"
    height: 36px
  button-send:
    backgroundColor: "{colors.accent}"
    size: 36px
  type-card:
    backgroundColor: "{colors.surface-card}"
    typography: "{typography.card-label}"
    rounded: "{rounded.card}"
    width: 180px
    height: 320px
  feature-panel:
    backgroundColor: "{colors.surface-panel}"
    rounded: "{rounded.panel}"
  template-card:
    backgroundColor: "{colors.surface-card}"
    typography: "{typography.caption}"
    rounded: "{rounded.card}"
  button-use:
    backgroundColor: "{colors.foreground}"
    textColor: "{colors.foreground-on-light}"
    typography: "{typography.label}"
    rounded: "{rounded.button}"
    height: 28px
    padding: 16px
  tab:
    textColor: "{colors.foreground-tab}"
    typography: "{typography.tab}"
  tab-selected:
    textColor: "{colors.foreground}"
    typography: "{typography.tab-selected}"
---

# Migoo AI Video Generator — 还原设计草稿

## Overview

本文是依据 `https://migoo.ai/feature/ai-video-generator` 实际渲染结果还原的草稿，不代表 Migoo 内部设计系统。该页是 AI 视频生成功能的营销落地页：纯黑底，首屏以星空视频为背景，居中大标题和提示词输入框，下方依次是创作类型卡、画布功能演示、模板瀑布流、价格促销、套餐和页脚。整页为单一深色配色，白色文字，只用一个蓝色强调色。

## Colors

- 页面底色是纯黑 `background`。内容层级靠三种表面区分：输入框和参数胶囊用 `surface-composer`，大图展示面板用 `surface-panel`，卡片用半透明白 `surface-card`。
- 文字只用白色，靠透明度区分层级：标题 `foreground`，区块副标题 `foreground-secondary`，说明文字和页脚链接 `foreground-muted`，未选中的模板分类 `foreground-tab`，输入框占位 `foreground-placeholder`，未激活的功能页签 `foreground-inactive`。
- 边框都是低透明度白色，并按组件区分：参数胶囊 `border-chip`（1px），类型卡 `border-type-card`（2px），模板卡 `border-template-card`（1px）。
- `accent` 只用于发送按钮、折扣胶囊和价格单位，导航和正文不用它。
- 头部促销文字是从 `promo-gradient-start` 到 `promo-gradient-end` 的横向渐变色文字。
- 白底按钮（Try Now、模板上的 Use）配深色文字 `foreground-on-light`。

## Typography

- 全页使用 MigooUIInter 一种字体，回退字体依次为 -apple-system、SF Pro Text、Roboto、sans-serif。
- 首屏标题用 `display`。区块标题用 `headline`，并做首字母大写（`text-transform: capitalize`）；首屏描述 `hero-description` 也同样首字母大写。
- 区块标题下方紧跟一行 `subtitle` 副标题，标题和副标题都居中。
- 画布功能演示区左侧的页签：标题用 `feature-title`，说明用 `body`。选中项是白色标题加 `foreground-muted` 说明；未选中项的标题和说明都用 `foreground-inactive`。
- 价格数字使用单独的 MigooPriceRoboto 字体，只出现在促销区。

## Layout

- 页面最小宽度 1024px。窄于这个宽度时页面横向滚动，不切换移动端布局，同模板的另一页也是这样。
- 区块左右留 `gutter`，上下留 `section-y`。区块内标题组与内容之间间隔 `section-gap`。
- 首屏顶部内边距为 `hero-top`，标题区实际在头部下方约 160px 处开始。从上到下依次为：标题 → 描述 → 输入框 → 类型卡横排。
- 类型卡是一行横向排列的竖版卡（3:4 以上的竖长比例），间距 `type-rail-gap`，超出部分在行内横向滚动。
- 画布功能演示区是左右两栏：左侧是纵向页签列表，页签之间间隔 `feature-tab-gap`；右侧是 16:10 左右的大图面板。
- 模板区：分类页签行居中，页签间距 `tab-gap`。下方是 5 列瀑布流，列间距 `template-column-gap`，行间距 `template-row-gap`；初始只显示部分，底部有 "Show More" 展开。
- 价格促销区与画布功能演示区同为左右两栏：左边文案，右边 `feature-panel` 大图。

## Elevation & Depth

- 首屏背景是铺满的循环视频，底部叠一层由透明渐变到纯黑的遮罩（约 40% 处开始变暗，到底部全黑），让首屏和下方黑色区块无缝衔接。
- 头部吸顶。滚动后背景变为 `surface-header-scrolled`，并叠加 15px 背景模糊。
- 输入框只有极弱的四周阴影（黑色 10% 透明、10px 模糊），主要靠与黑底的明度差浮出。
- 类型卡底部叠一层由透明到 80% 黑的遮罩，用来承托白色标签文字。
- 模板卡平时不显示操作；悬停时底部出现由下往上的轻黑渐变，以及白底 "Use" 按钮。卡片本身不位移、不放大。

## Shapes

- 圆角按组件区分：输入框 `rounded.composer`，大图面板 `rounded.panel`，卡片 `rounded.card`，参数胶囊 `rounded.chip`，小按钮 `rounded.button`，头部 Try Now 按钮 `rounded.pill`。
- 发送按钮是正圆；折扣标签是两端全圆角的胶囊。

## Components

- **头部**：左边是 Logo 加品牌名；右边是渐变色促销文字链接和白底胶囊 Try Now 按钮。头部没有导航菜单。
- **提示词输入框**：上方是一行占位输入。下方工具条从左到右依次是：添加按钮（+）、比例／时长／清晰度三个参数胶囊（下拉）、促销文字、`button-send`。发送按钮在输入为空时半透明，表示不可用。
- **类型卡**：竖版封面图铺满卡片，左下角叠白色标签，点击后选中该创作类型。
- **模板卡**：竖版封面图，左上角是类型图标，视频类封面带播放标记，标题在封面下方。悬停时显示 "Use" 按钮。
- **页脚**：一行居中的链接，链接之间用 6px 圆点分隔，右侧是语言选择器；下方是版权行和一段 SEO 说明。
