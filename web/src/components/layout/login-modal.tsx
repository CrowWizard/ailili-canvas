"use client";

import { Modal } from "antd";
import { FocusScope } from "@radix-ui/react-focus-scope";

import { LoginPanel } from "@/components/layout/login-panel";
import { useUserStore } from "@/stores/use-user-store";

export function LoginModal() {
    const open = useUserStore((state) => state.loginOpen);
    const closeLogin = useUserStore((state) => state.closeLogin);

    return (
        <Modal open={open} onCancel={closeLogin} footer={null} centered width="min(1120px, calc(100vw - 32px))" destroyOnHidden aria-label="账号登录" modalRender={(panel) => <FocusScope asChild loop onMountAutoFocus={(event) => event.preventDefault()} onUnmountAutoFocus={(event) => event.preventDefault()}>{panel}</FocusScope>} styles={{ container: { padding: 0, overflow: "hidden", background: "var(--background)" }, body: { padding: 0, maxHeight: "calc(100dvh - 96px)", overflowY: "auto" } }}>
            {open ? <LoginPanel embedded /> : null}
        </Modal>
    );
}
