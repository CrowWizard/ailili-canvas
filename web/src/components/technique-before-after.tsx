"use client";

import { useState } from "react";
import { Button, Modal } from "antd";
import { ArrowLeftRight } from "lucide-react";

import { ControlledImage, ControlledVideo } from "@/components/controlled-media";

export type TechniqueCompareSource = { src: string; storageKey?: string; title: string };

export function TechniqueBeforeAfter({ before, after, afterType = "image" }: { before: TechniqueCompareSource; after: TechniqueCompareSource; afterType?: "image" | "video" }) {
    const [open, setOpen] = useState(false);
    if (!before.src && !before.storageKey) return null;
    return <>
        <Button size="small" icon={<ArrowLeftRight className="size-3.5" />} onClick={() => setOpen(true)}>前后对比</Button>
        <Modal title="创作前后对比" open={open} onCancel={() => setOpen(false)} footer={null} width="min(1000px, calc(100vw - 24px))">
            <div className="grid gap-4 md:grid-cols-2">
                <section className="overflow-hidden rounded-xl border border-border">
                    <h3 className="m-0 border-b border-border px-3 py-2 text-sm font-medium">原始照片</h3>
                    <div className="grid min-h-56 place-items-center bg-muted p-2"><ControlledImage src={before.src} storageKey={before.storageKey} alt={before.title} className="max-h-[60vh] max-w-full object-contain" /></div>
                </section>
                <section className="overflow-hidden rounded-xl border border-border">
                    <h3 className="m-0 border-b border-border px-3 py-2 text-sm font-medium">生成结果</h3>
                    <div className="grid min-h-56 place-items-center bg-muted p-2">{afterType === "video" ? <ControlledVideo src={after.src} storageKey={after.storageKey} controls preload="metadata" className="max-h-[60vh] max-w-full object-contain" /> : <ControlledImage src={after.src} storageKey={after.storageKey} alt={after.title} className="max-h-[60vh] max-w-full object-contain" />}</div>
                </section>
            </div>
        </Modal>
    </>;
}
