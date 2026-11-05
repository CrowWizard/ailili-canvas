"use client";

import { fetchUserCredits } from "@/services/api/billing";
import { syncUserSession, useUserStore } from "@/stores/use-user-store";

type CreditRefresh = {
    token: string;
    sessionId: string;
    sessionVersion: number;
    userId: string;
    tasks: Set<string>;
    pending: Set<string>;
    dirty: boolean;
    promise?: Promise<void>;
};
let refresh: CreditRefresh | undefined;

function isCurrent(batch: CreditRefresh) {
    syncUserSession();
    const state = useUserStore.getState();
    return state.token === batch.token && state.sessionId === batch.sessionId &&
        state.sessionVersion === batch.sessionVersion && state.user?.id === batch.userId;
}

async function drain(batch: CreditRefresh) {
    while (batch.dirty && isCurrent(batch)) {
        batch.dirty = false;
        const tasks = [...batch.pending];
        batch.pending.clear();
        try {
            const credits = await fetchUserCredits(batch.token);
            if (!isCurrent(batch)) return;
            const { credits: total, frozenCredits, availableCredits } = credits;
            if (![total, frozenCredits, availableCredits].every(Number.isSafeInteger) ||
                frozenCredits < 0 || availableCredits !== total - frozenCredits) throw new Error("算力点响应无效");
            useUserStore.setState((state) => ({ user: state.user ? {
                ...state.user, credits: total, frozenCredits, availableCredits,
            } : null }));
            // 仅保留有界的终态去重记录，不持久化任务列表。
            while (batch.tasks.size > 1000) batch.tasks.delete(batch.tasks.values().next().value!);
        } catch {
            // 查询失败保留已确认余额，后续同任务终态允许再次触发。
            for (const id of tasks) batch.tasks.delete(id);
        }
    }
}

export function refreshUserCredits(task?: { id: string; status: string }): Promise<void> {
    if (task && !["completed", "failed", "success", "error", "cancelled", "interrupted"].includes(task.status)) {
        return Promise.resolve();
    }
    syncUserSession();
    const state = useUserStore.getState();
    if (!state.token || !state.user?.id || state.user.role === "guest") return Promise.resolve();
    if (!refresh || !isCurrent(refresh)) {
        refresh = { token: state.token, sessionId: state.sessionId, sessionVersion: state.sessionVersion,
            userId: state.user.id, tasks: new Set(), pending: new Set(), dirty: false };
    }
    const batch = refresh;
    if (task) {
        if (!task.id || batch.tasks.has(task.id)) return batch.promise || Promise.resolve();
        batch.tasks.add(task.id);
        batch.pending.add(task.id);
    }
    batch.dirty = true;
    if (!batch.promise) {
        batch.promise = new Promise<void>((resolve) => {
            setTimeout(async () => {
                try {
                    do { await drain(batch); } while (batch.dirty && isCurrent(batch));
                } catch {
                    batch.tasks.clear();
                    batch.pending.clear();
                } finally {
                    batch.promise = undefined;
                    resolve();
                }
            }, 100);
        });
    }
    return batch.promise;
}
