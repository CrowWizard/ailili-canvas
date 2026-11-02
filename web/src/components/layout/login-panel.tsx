import { LoginForm } from "@/components/layout/login-form";
import Link from "next/link";

import styles from "./login-panel.module.css";

export function LoginPanel({ onSuccess, embedded = false }: { onSuccess?: Parameters<typeof LoginForm>[0]["onSuccess"]; embedded?: boolean }) {
    return (
        <div className={`${styles.panel} ${embedded ? styles.embedded : ""}`}>
            <div className={styles.card}>
                <section className={styles.formPane} aria-label="登录表单">
                    <div className={styles.formSection}>
                        <LoginForm onSuccess={onSuccess} />
                        {embedded ? null : <Link href="/" className={styles.homeLink}>返回首页</Link>}
                    </div>
                </section>
            </div>
        </div>
    );
}
