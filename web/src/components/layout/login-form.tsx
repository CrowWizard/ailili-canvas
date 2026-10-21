"use client";

import { LockOutlined, UserOutlined, GiftOutlined } from "@ant-design/icons";
import { App, Button, Form, Input } from "antd";
import { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";

import { getErrorMessage } from "@/lib/error-message";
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
            <div className="mb-7 text-center">
                <img src="/logo.png" alt="灵犀画布" width={40} height={40} className="mx-auto mb-4 block size-10 object-contain mix-blend-multiply dark:mix-blend-screen dark:invert" />
                <h1 className="text-2xl font-semibold tracking-tight text-foreground">{isRegistering ? "注册账号" : "账号登录"}</h1>
                <p className="mt-3 text-sm leading-6 text-muted-foreground">{isRegistering ? "创建本地账号，注册后自动登录。" : "登录后使用画布、素材和云端服务。"}</p>
            </div>
            <Form<LoginFormValues> key={isRegistering ? "register" : "login"} layout="vertical" size="large" requiredMark={false} onFinish={submit}>
                <Form.Item name="username" label={<span className="font-medium text-foreground">用户名</span>} rules={[{ required: true, message: "请输入用户名" }]}>
                    <Input prefix={<UserOutlined />} autoComplete="username" />
                </Form.Item>
                <Form.Item name="password" label={<span className="font-medium text-foreground">密码</span>} rules={[{ required: true, message: "请输入密码" }]}>
                    <Input.Password prefix={<LockOutlined />} autoComplete={isRegistering ? "new-password" : "current-password"} />
                </Form.Item>
                {isRegistering ? (
                    <>
                        <Form.Item
                            name="confirmPassword"
                            label={<span className="font-medium text-foreground">确认密码</span>}
                            dependencies={["password"]}
                            rules={[{ required: true, message: "请再次输入密码" }, ({ getFieldValue }) => ({ validator: (_, value) => !value || getFieldValue("password") === value ? Promise.resolve() : Promise.reject(new Error("两次输入的密码不一致")) })]}
                        >
                            <Input.Password prefix={<LockOutlined />} autoComplete="new-password" />
                        </Form.Item>
                        <Form.Item name="inviteCode" label={<span className="font-medium text-foreground">邀请码（可选）</span>} initialValue={searchParams.get("invite") || undefined}>
                            <Input prefix={<GiftOutlined />} placeholder="输入邀请人的邀请码" autoComplete="off" />
                        </Form.Item>
                    </>
                ) : null}
                <Button block type="primary" htmlType="submit" loading={isLoading}>{isRegistering ? "注册并登录" : "登录"}</Button>
            </Form>
            {allowRegister ? (
                <Button type="link" block disabled={isLoading} onClick={() => setRegistering(!isRegistering)} className="mt-3">
                    {isRegistering ? "已有账号？返回登录" : "没有账号？立即注册"}
                </Button>
            ) : null}
        </>
    );
}
