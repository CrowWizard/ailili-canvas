---
version: alpha
name: Migoo New Task Video Entry (reconstructed draft)
description: 从 https://migoo.ai/new-task 登录后点击 Video 进入的视频入口页渲染结果还原的设计草稿；桌面测量基于 1440×900，并用 1920、1100、1024、390 宽度复核布局。
colors:
  page-backdrop: "#1C1C1F"
  video-overlay: rgba(0, 0, 0, 0.3)
  surface-sider: "#1C1C1F"
  surface-composer: "#1C1C1F"
  surface-raised: "#262629"
  surface-credit: "#1E1E1E"
  surface-card: rgba(255, 255, 255, 0.06)
  surface-nav-active: "#2F384B"
  foreground: "#FFFFFF"
  foreground-secondary: rgba(255, 255, 255, 0.87)
  foreground-menu: rgba(255, 255, 255, 0.85)
  foreground-muted: rgba(255, 255, 255, 0.65)
  foreground-placeholder: rgba(255, 255, 255, 0.53)
  foreground-icon: "#B2B2B2"
  foreground-on-light: rgba(0, 0, 0, 0.87)
  border-chip: rgba(255, 255, 255, 0.12)
  border-card: rgba(255, 255, 255, 0.08)
  border-credit: rgba(84, 156, 255, 0.3)
  accent: "#338CFF"
  accent-nav: "#63A5FF"
  trial-gradient-start: "#549CFF"
  trial-gradient-end: "#9A68FF"
typography:
  display:
    fontFamily: MigooUIInter
    fontSize: 42px
    lineHeight: 50.4px
    fontWeight: 500
  section-title:
    fontFamily: MigooUIInter
    fontSize: 20px
    lineHeight: 28px
    fontWeight: 510
  section-hint:
    fontFamily: MigooUIInter
    fontSize: 16px
    lineHeight: 22px
    fontWeight: 400
  view-all:
    fontFamily: MigooUIInter
    fontSize: 16px
    fontWeight: 400
  brand:
    fontFamily: MigooUIInter
    fontSize: 18px
    lineHeight: 25.2px
    fontWeight: 500
  nav:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 19.6px
    fontWeight: 400
  nav-active:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 19.6px
    fontWeight: 500
  card-label:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 19.6px
    fontWeight: 510
  composer-input:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 19.6px
    fontWeight: 400
  chip:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 22px
    fontWeight: 400
  caption:
    fontFamily: MigooUIInter
    fontSize: 14px
    lineHeight: 14px
    fontWeight: 400
  disclaimer:
    fontFamily: MigooUIInter
    fontSize: 12px
    lineHeight: 12px
    fontWeight: 400
rounded:
  dialog: 24px
  composer: 20px
  dialog-panel: 16px
  card: 12px
  chip: 10px
  control: 8px
spacing:
  sider-width: 274px
  content-max-width: 1052px
  content-gutter: 24px
  content-top: 64px
  section-gap: 64px
  section-header-gap: 16px
  pick-card-width: 135px
  pick-card-height: 240px
  pick-card-gap: 8px
  template-column-gap: 16px
  template-row-gap: 24px
  composer-width: 800px
  composer-mask-height: 180px
  dialog-width: 800px
  dialog-padding: 24px
  upload-tile: 80px
components:
  sider:
    backgroundColor: "{colors.surface-sider}"
    textColor: "{colors.foreground}"
    typography: "{typography.nav}"
    width: 274px
  nav-item:
    textColor: "{colors.foreground}"
    typography: "{typography.nav}"
    rounded: "{rounded.chip}"
    height: 36px
  nav-item-active:
    backgroundColor: "{colors.surface-nav-active}"
    textColor: "{colors.accent-nav}"
    typography: "{typography.nav-active}"
    rounded: "{rounded.chip}"
    height: 36px
  composer:
    backgroundColor: "{colors.surface-composer}"
    textColor: "{colors.foreground}"
    typography: "{typography.composer-input}"
    rounded: "{rounded.composer}"
    width: 800px
  chip:
    backgroundColor: "{colors.surface-composer}"
    textColor: "{colors.foreground}"
    typography: "{typography.chip}"
    rounded: "{rounded.chip}"
    height: 36px
  button-send:
    backgroundColor: "{colors.accent}"
    size: 36px
  template-card:
    backgroundColor: "{colors.surface-card}"
    typography: "{typography.caption}"
    rounded: "{rounded.card}"
  button-use:
    backgroundColor: "{colors.foreground}"
    textColor: "{colors.foreground-on-light}"
    typography: "{typography.chip}"
    rounded: "{rounded.control}"
    height: 28px
    padding: 16px
---

# Migoo 视频入口页 — 还原设计草稿

## Overview

本文依据 `https://migoo.ai/new-task` 登录后点击 Video 卡片进入的页面渲染结果还原，是草稿，不代表 Migoo 内部设计系统。地址栏仍是 `/new-task`，页面从浅色的任务首页切换为全深色的视频创作入口：左侧应用导航，主区铺星空视频，内容依次是标题、创作类型、模板瀑布流，提示词输入框固定在主区底部。

## Colors

- 进入此页后侧栏和主区都换成深色，同一路由下的任务首页是浅色，因此深色值只适用于此页。
- 主区底层是 `page-backdrop`，其上是循环视频，再叠一层 `video-overlay`。
- 浮层比底层亮一级：下拉菜单、弹窗卡片和弹窗内的上传方块用 `surface-raised`；输入框、参数胶囊和弹窗预览区用 `surface-composer`。
- 文字只用白色和透明度分层：标题 `foreground`，区块标题 `foreground-secondary`，区块说明和免责声明 `foreground-muted`，下拉选项 `foreground-menu`，输入框占位 `foreground-placeholder`。
- 导航当前项是 `surface-nav-active` 底配 `accent-nav` 文字；`accent` 只用于发送按钮。
- 右上角积分条底色 `surface-credit`、描边 `border-credit`，“3-day trial”是从 `trial-gradient-start` 到 `trial-gradient-end` 的渐变文字。

## Typography

- 全页只用 MigooUIInter，回退依次为 -apple-system、SF Pro Text、Roboto、sans-serif。
- 标题用 `display` 并居中；同一字号在 1024 到 1920 的桌面宽度下不变。
- 区块标题 `section-title` 与说明 `section-hint` 在同一行左对齐，不上下堆叠。
- 类型卡标签用 `card-label`，模板卡标题用 `caption`。

## Layout

- 外壳是固定宽度侧栏加主区，只有主区内部滚动，文档本身不滚动。
- 内容列宽不超过 `content-max-width` 并居中；主区放不下时收窄，左右保留 `content-gutter`。
- 内容自上而下：`content-top` 留白 → 标题 → `section-gap` → “Pick a type” → 类型卡一行 → “Featured templates”和右对齐的 “View all” → 模板瀑布流。
- 类型卡固定 `pick-card-width` × `pick-card-height`，间距 `pick-card-gap`，宽度不足时在行内横向滚动，不换行也不缩放。
- 模板区是卡片绝对定位的瀑布流，滚动时继续加载。桌面 1440 和 1920 宽度下为 5 列，1100 和 1024 宽度下为 3 列；列间距 `template-column-gap`，行间距 `template-row-gap`。卡片有竖版和横版两种比例，封面高度随比例变化。
- 输入框固定在主区底部居中，宽度为 `composer-width` 与内容列宽中的较小值，模板从它下方滚过。底部叠 `composer-mask-height` 高的渐变遮罩，由透明过渡到纯黑；输入框下方是一行居中的免责声明。
- 窄屏不重排：视口低于页面最小宽度 990px 时横向滚动，侧栏折叠为只有图标的窄条，内容仍按桌面宽度排版。

## Elevation & Depth

- 背景视频固定在主区后方，内容滚动时它不动；视频静音循环，用 `object-fit: cover` 铺满。
- 类型卡内叠一层由透明到 60% 黑的遮罩承托标签，并有 2px 偏移、8px 模糊、20% 黑的阴影。
- 模板卡平时没有阴影。悬停时卡片不位移也不缩放，只是底部渐变和 “Use” 按钮由透明变为可见。
- 下拉菜单和弹窗卡片靠明度差和 12% 黑阴影浮起，模糊分别为 16px 和 32px。

## Shapes

- 圆角由外向内递减：弹窗 `rounded.dialog`，输入框 `rounded.composer`，弹窗内分区和媒体 `rounded.dialog-panel`，卡片和下拉菜单 `rounded.card`，胶囊、导航项和下拉选项 `rounded.chip`，积分条、Use 按钮和左上角关闭按钮 `rounded.control`。
- 发送、添加、语音按钮都是 36px 正圆点击区。

## Components

- **侧栏**：顶部品牌名和折叠按钮，主导航 6 项，“Recent”最近任务列表，底部是客户端下载入口和用户条。
- **页面顶部**：主区左上角是返回任务首页的关闭按钮，右上角是积分条，两者都浮在内容之上。
- **输入框**：上方单行编辑区；下方工具条依次是添加、模型选择（Model）、模型标识（Migoo）、比例、时长、清晰度三个参数胶囊，右侧是语音和 `button-send`。输入为空时发送按钮半透明。
- **参数下拉**：比例菜单向上展开，共 1:1、3:4、4:3、9:16、16:9、21:9 六项。
- **类型卡**：封面铺满，标签压在左下角。点击后不跳转，而是打开创作弹窗。
- **创作弹窗**：居中卡片，宽 `dialog-width`，内边距 `dialog-padding`，分上下两块：上方是 `surface-composer` 底的预览区，竖版示例视频居中，右上角叠参考图缩略图；下方是编辑区，含 `upload-tile` 大小的上传方块、预填提示词，以及模型、比例、时长、清晰度和发送按钮，参数已按所选类型预填。关闭按钮在卡片外的右上方。
- **模板卡**：封面上左上角是播放标记，右上角是叠放的参考图缩略图，多张时带数量角标；标题在封面下方。悬停时右下角出现 `button-use`。
