"use client";

import { Modal } from "antd";
import { FocusScope } from "@radix-ui/react-focus-scope";

import { LoginPanel } from "@/components/layout/login-panel";
import { useUserStore } from "@/stores/use-user-store";

export function LoginModal() {
    const open = useUserStore((state) => state.loginOpen);
    const closeLogin = useUserStore((state) => state.closeLogin);

    return (
        <Modal open={open} onCancel={closeLogin} footer={null} centered width="min(800px, calc(100vw - 32px))" destroyOnHidden aria-label="账号登录" modalRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>} styles={{ mask: { background: "rgba(0, 0, 0, .72)" }, container: { padding: 0, overflow: "hidden", border: "1px solid var(--workspace-border)", borderRadius: 20, background: "var(--workspace-surface)" }, body: { padding: 0, maxHeight: "calc(100dvh - 48px)", overflowY: "auto" }, close: { top: 10, insetInlineEnd: 10, width: 28, height: 28, borderRadius: "50%", background: "rgba(0, 0, 0, .45)", color: "#fff" } }}>
            {open ? <LoginPanel embedded /> : null}
        </Modal>
    );
}
