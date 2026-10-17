"use client";

import { Modal } from "antd";

import { LoginForm } from "@/components/layout/login-form";
import { useUserStore } from "@/stores/use-user-store";

export function LoginModal() {
    const open = useUserStore((state) => state.loginOpen);
    const closeLogin = useUserStore((state) => state.closeLogin);

    return (
        <Modal open={open} onCancel={closeLogin} footer={null} centered width={460} destroyOnHidden title="登录以继续" styles={{ body: { padding: "20px 12px 8px" } }}>
            {open ? <LoginForm /> : null}
        </Modal>
    );
}
