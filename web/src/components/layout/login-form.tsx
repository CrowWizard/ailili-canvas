"use client";

import { LockOutlined, UserOutlined, GiftOutlined } from "@ant-design/icons";
import { App, Button, Form, Input } from "antd";
import { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";

import { getErrorMessage } from "@/lib/error-message";
import { BRAND } from "@/constant/brand";
import { fetchAuthOptions, type AuthUser } from "@/services/api/auth";
import { useUserStore } from "@/stores/use-user-store";

type LoginFormValues = {
    username: string;
    password: string;
    confirmPassword?: string;
    inviteCode?: string;
};

export function LoginForm({ onSuccess }: { onSuccess?: (user: AuthUser) => void }) {
    const { message } = App.useApp();
    const searchParams = useSearchParams();
    const isLoading = useUserStore((state) => state.isLoading);
    const [allowRegister, setAllowRegister] = useState(false);
    const [registering, setRegistering] = useState(false);
    const isRegistering = registering && allowRegister;
    useEffect(() => {
        let cancelled = false;
        void fetchAuthOptions().then((options) => {
            if (!cancelled) setAllowRegister(options.allowRegister);
        }).catch(() => {});
        return () => { cancelled = true; };
    }, []);

    const submit = async (values: LoginFormValues) => {
        try {
            const state = useUserStore.getState();
            const inviteCode = values.inviteCode?.trim() || undefined;
            const user = await (isRegistering ? state.register : state.login)({ username: values.username, password: values.password, ...(inviteCode ? { inviteCode } : {}) });
            message.success(isRegistering ? "注册成功" : "登录成功");
            onSuccess?.(user);
        } catch (error) {
            message.error(getErrorMessage(error, isRegistering ? "注册失败" : "登录失败"));
        }
    };


    return (
        <>
            <div className="mb-6 text-center">
                <span className="mx-auto mb-3 grid size-11 place-items-center rounded-xl bg-[var(--workspace-surface-muted)]"><img src={BRAND.mark} alt={BRAND.name} width={28} height={28} className={`block size-7 object-contain ${BRAND.markClassName}`} /></span>
                <h1 className="text-xl font-semibold tracking-tight text-foreground">{isRegistering ? `注册${BRAND.name}账号` : `欢迎使用${BRAND.name}`}</h1>
                <p className="mt-1.5 text-sm text-muted-foreground">{isRegistering ? "创建账号，注册后自动登录" : "登录或快速注册，开启创作"}</p>
            </div>
            <Form<LoginFormValues> key={isRegistering ? "register" : "login"} size="large" requiredMark={false} onFinish={submit}>
                <Form.Item name="username" className="!mb-3.5" rules={[{ required: true, message: "请输入用户名" }]}>
                    <Input prefix={<UserOutlined />} placeholder="用户名" aria-label="用户名" autoComplete="username" />
                </Form.Item>
                <Form.Item name="password" className="!mb-3.5" rules={[{ required: true, message: "请输入密码" }]}>
                    <Input.Password prefix={<LockOutlined />} placeholder="密码" aria-label="密码" autoComplete={isRegistering ? "new-password" : "current-password"} />
                </Form.Item>
                {isRegistering ? (
                    <>
                        <Form.Item
                            name="confirmPassword"
                            className="!mb-3.5"
                            dependencies={["password"]}
                            rules={[{ required: true, message: "请再次输入密码" }, ({ getFieldValue }) => ({ validator: (_, value) => !value || getFieldValue("password") === value ? Promise.resolve() : Promise.reject(new Error("两次输入的密码不一致")) })]}
                        >
                            <Input.Password prefix={<LockOutlined />} placeholder="确认密码" aria-label="确认密码" autoComplete="new-password" />
                        </Form.Item>
                        <Form.Item name="inviteCode" className="!mb-3.5" initialValue={searchParams.get("invite") || undefined}>
                            <Input prefix={<GiftOutlined />} placeholder="邀请码（可选）" aria-label="邀请码（可选）" autoComplete="off" />
                        </Form.Item>
                    </>
                ) : null}
                <Button block type="primary" htmlType="submit" loading={isLoading} className="!mt-1.5">{isRegistering ? "注册并登录" : "登录"}</Button>
            </Form>
            {allowRegister ? (
                <Button type="link" block disabled={isLoading} onClick={() => setRegistering(!isRegistering)} className="mt-3">
                    {isRegistering ? "已有账号？返回登录" : "没有账号？立即注册"}
                </Button>
            ) : null}
        </>
    );
}
