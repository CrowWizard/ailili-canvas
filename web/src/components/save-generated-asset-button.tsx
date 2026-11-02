"use client";

import { useState } from "react";
import { Button, Tooltip } from "antd";
import { FolderPlus } from "lucide-react";
import { useAssetStore } from "@/stores/use-asset-store";
import { isGeneratedAssetSaved } from "@/lib/generated-asset";

export function SaveGeneratedAssetButton({ kind, media, onSave }: {
    kind: "image" | "video";
    media: { id: string; storageKey?: string; dataUrl?: string; url?: string };
    onSave: () => void | Promise<void>;
}) {
    const saved = useAssetStore((state) => isGeneratedAssetSaved(state.assets, kind, media));
    const [saving, setSaving] = useState(false);
    const title = saved ? "已保存到我的素材" : "保存到我的素材";
    return (
        <Tooltip title={title}>
            <span>
                <Button aria-label={title} size="small" disabled={saved || saving} loading={saving}
                    icon={<FolderPlus className="size-3.5" />} onClick={async () => {
                        if (saved || saving) return;
                        setSaving(true);
                        try { await onSave(); } finally { setSaving(false); }
                    }} />
            </span>
        </Tooltip>
    );
}
