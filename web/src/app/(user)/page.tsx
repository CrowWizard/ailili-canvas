"use client";

import dynamic from "next/dynamic";
import { useUserStore } from "@/stores/use-user-store";
import styles from "./home.module.css";
import { VisitorHome } from "./visitor-home";

const WorkspaceHome = dynamic(() => import("./workspace-home"), {
    ssr: false,
    loading: () => <main className={styles.sessionLoading} role="status" aria-busy="true">正在准备创作空间…</main>,
});

export default function IndexPage() {
    const isReady = useUserStore((state) => state.isReady);
    const token = useUserStore((state) => state.token);
    const userId = useUserStore((state) => state.user?.id);
    const isLoading = useUserStore((state) => state.isLoading);
    const hydrateUser = useUserStore((state) => state.hydrateUser);

    if (token && userId) return <WorkspaceHome />;
    if (isReady && !token) return <VisitorHome />;
    if (!isReady || isLoading) return <main className={styles.sessionLoading} role="status" aria-busy="true">正在准备创作空间…</main>;
    // Only a 401 clears a stored session; any other failure must not present a signed-in user as a visitor.
    return <main className={styles.sessionLoading} role="alert"><div className={styles.sessionFailed}><p>暂时无法确认登录状态，请检查网络后重试</p><button type="button" onClick={() => void hydrateUser()}>重试</button></div></main>;
}
