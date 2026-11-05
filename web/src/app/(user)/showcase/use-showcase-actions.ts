"use client";

import { useEffect, useRef, useState } from "react";
import { App } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useCanvasStore } from "@/app/(user)/canvas/stores/use-canvas-store";
import type { CanvasProject } from "@/app/(user)/canvas/stores/use-canvas-store";
import { getErrorMessage } from "@/lib/error-message";
import { isCurrentUserSession } from "@/lib/user-scoped-storage";
import { cloneShowcase, deleteShowcase, showcaseCloneDestination } from "@/services/api/showcase";
import type { ShowcaseWork } from "@/services/api/showcase";
import { useUserStore } from "@/stores/use-user-store";
import { refreshUserCredits } from "@/services/refresh-user-credits";

export function useShowcaseActions() {
    const { message, modal } = App.useApp();
    const router = useRouter();
    const queryClient = useQueryClient();
    const mounted = useRef(false);
    const pending = useRef(false);
    const [busyId, setBusyId] = useState("");

    useEffect(() => {
        mounted.current = true;
        return () => { mounted.current = false; };
    }, []);

    const clone = async (work: ShowcaseWork) => {
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id) { account.requestLogin(); return; }
        const destinationId = work.type === "canvas" ? work.clonedProjectId : work.clonedLogId;
        if (destinationId) {
            router.push(showcaseCloneDestination(work.type, destinationId));
            return;
        }
        if (work.type === "canvas" && !useCanvasStore.getState().hydrated) {
            message.info("画布正在加载，请稍后再试"); return;
        }
        if (pending.current) return;
        const { token, sessionVersion } = account;
        const userId = account.user.id;
        pending.current = true;
        setBusyId(work.id);
        try {
            if (work.price > 0 && work.ownerUserId !== userId) {
                const confirmed = await new Promise<boolean>((resolve) => modal.confirm({
                    title: `克隆「${work.title}」`,
                    content: `将扣除 ${work.price} 算力点并转给作者，成功后可直接打开已克隆作品，不重复扣款。`,
                    okText: `支付 ${work.price} 算力点并克隆`, cancelText: "取消",
                    onOk: () => resolve(true), onCancel: () => resolve(false), afterClose: () => resolve(false),
                }));
                if (!confirmed || !mounted.current || !isCurrentUserSession(token, userId) || useUserStore.getState().sessionVersion !== sessionVersion) return;
            }
            const project = await cloneShowcase(work, token);
            if (!mounted.current || !isCurrentUserSession(token, userId) || useUserStore.getState().sessionVersion !== sessionVersion) return;
            if (work.type === "canvas") useCanvasStore.getState().addCloudProject(project as CanvasProject);
            void queryClient.invalidateQueries({ queryKey: ["showcase"] });
            void queryClient.invalidateQueries({ queryKey: ["showcase-detail", work.id] });
            if (work.price > 0 && work.ownerUserId !== userId) void refreshUserCredits();
            router.push(showcaseCloneDestination(work.type, project.id));
        } catch (error) {
            if (mounted.current && isCurrentUserSession(token, userId) && useUserStore.getState().sessionVersion === sessionVersion) message.error(getErrorMessage(error, "克隆失败，请稍后重试"));
        } finally {
            pending.current = false;
            if (mounted.current) setBusyId("");
        }
    };

    const unpublish = (work: ShowcaseWork, onDeleted?: () => void) => {
        const account = useUserStore.getState();
        if (!account.token || !account.user?.id) { account.requestLogin(); return; }
        const { token, sessionVersion } = account;
        const userId = account.user.id;
        modal.confirm({
            title: `下架「${work.title}」？`,
            content: "下架后，所有访客将无法查看这份公开快照及媒体。原画布和已克隆的副本不受影响。",
            okText: "确认下架",
            cancelText: "取消",
            okButtonProps: { danger: true },
            onOk: async () => {
                if (!mounted.current || !isCurrentUserSession(token, userId) || useUserStore.getState().sessionVersion !== sessionVersion) return;
                try {
                    await deleteShowcase(work.id, token);
                    if (!mounted.current || !isCurrentUserSession(token, userId) || useUserStore.getState().sessionVersion !== sessionVersion) return;
                    queryClient.removeQueries({ queryKey: ["showcase-detail", work.id] });
                    void queryClient.invalidateQueries({ queryKey: ["showcase"] });
                    message.success("作品已下架");
                    onDeleted?.();
                } catch (error) {
                    if (!mounted.current || !isCurrentUserSession(token, userId) || useUserStore.getState().sessionVersion !== sessionVersion) return;
                    message.error(getErrorMessage(error, "下架失败"));
                    throw error;
                }
            },
        });
    };

    return { clone, unpublish, busyId };
}
