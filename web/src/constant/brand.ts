const legacy = process.env.NEXT_PUBLIC_BRAND === "legacy";

export const BRAND = legacy ? {
    name: "枕墨",
    mark: "/logo-64.png",
    markClassName: "dark:invert",
    invertOnDark: true,
    favicon: "/logo-32.png",
    faviconIco: "/brand/legacy/favicon.ico",
    appleIcon: "/logo-128.png",
    visitorMark: "/visitor-home/logo-filled.png",
    assistantMark: "/assistant-logo.png",
    wordmark: null,
} : {
    name: "ZnMo",
    mark: "/brand/znmo/logo-128.webp",
    markClassName: "invert dark:invert-0",
    invertOnDark: false,
    favicon: "/brand/znmo/icon-32.png",
    appleIcon: "/brand/znmo/apple-180.png",
    faviconIco: "/brand/znmo/favicon.ico",
    visitorMark: "/brand/znmo/logo-128.webp",
    assistantMark: "/brand/znmo/logo-128.webp",
    wordmark: "/brand/znmo/name.webp",
};
