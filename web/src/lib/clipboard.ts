"use client";

export async function readClipboardBlobs(mimePrefix: string): Promise<Blob[]> {
    if (!navigator.clipboard?.read) throw new Error("当前浏览器不支持读取剪贴板，请使用 HTTPS 页面或直接按 Ctrl/Cmd+V");
    let items: ClipboardItem[];
    try {
        items = await navigator.clipboard.read();
    } catch (error) {
        console.error("读取剪贴板失败", error);
        if (error instanceof DOMException && error.name === "NotAllowedError") throw new Error("浏览器未授予剪贴板读取权限，请在地址栏允许剪贴板访问后重试");
        throw new Error(error instanceof Error ? `读取剪贴板失败：${error.message}` : "读取剪贴板失败");
    }

    const blobs: Blob[] = [];
    for (const item of items) {
        const types = item.types.filter((type) => type.toLowerCase().startsWith(mimePrefix.toLowerCase()));
        for (const type of types) blobs.push(await item.getType(type));
    }
    return blobs;
}
