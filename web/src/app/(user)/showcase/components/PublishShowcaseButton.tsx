"use client";

import { useState } from "react";
import { Button } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { useUserStore } from "@/stores/use-user-store";
import { PublishShowcaseDialog, type ShowcasePublishSource } from "./PublishShowcaseDialog";

export function PublishShowcaseButton({ source, disabled = false, canvas = false }: {
    source: ShowcasePublishSource;
    disabled?: boolean;
    canvas?: boolean;
}) {
    const [open, setOpen] = useState(false);
    const queryClient = useQueryClient();
    return <>
        <Button size="small" type={canvas ? "text" : "default"} disabled={disabled}
            onClick={() => {
                const account = useUserStore.getState();
                if (!account.token || !account.user?.id) { account.requestLogin(); return; }
                setOpen(true);
            }}>发布作品</Button>
        {open ? <PublishShowcaseDialog source={source} onClose={() => setOpen(false)} onPublished={() => {
            setOpen(false);
            void queryClient.invalidateQueries({ queryKey: ["showcase"] });
        }} /> : null}
    </>;
}
