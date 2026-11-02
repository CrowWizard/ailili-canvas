# 界面字体

本目录自托管 Fontsource 5.3.0 包中的 Latin WOFF2，保留原始 SIL Open Font License。

| 文件 | 来源 npm 包 | 字重 |
| --- | --- | --- |
| inter-latin-variable.woff2 | @fontsource-variable/inter@5.3.0 | 100–900 |
| anton-latin.woff2 | @fontsource/anton@5.3.0 | 400 |
| jetbrains-mono-latin-variable.woff2 | @fontsource-variable/jetbrains-mono@5.3.0 | 100–800 |

均为正体；不包含完整中文字符集。Noto Sans SC 仅作为已安装字体的回退，之后继续使用系统中文字体。
加载入口为 `web/src/app/globals.css`，按实际字符使用同源加载，无外部字体服务运行依赖。
