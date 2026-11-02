import type { Asset } from "@/stores/use-asset-store";

type GeneratedMedia = { id: string; storageKey?: string; dataUrl?: string; url?: string };

export function isGeneratedAssetSaved(assets: Asset[], kind: "image" | "video", media: GeneratedMedia) {
    const url = media.dataUrl || media.url;
    return assets.some((asset) => asset.kind !== "text" && asset.kind === kind && (
        (Boolean(media.id) && asset.metadata?.generationResultId === media.id)
        || (Boolean(media.storageKey) && asset.data.storageKey === media.storageKey)
        || (Boolean(url) && (asset.kind === "image" ? asset.data.dataUrl : asset.data.url) === url)
    ));
}
