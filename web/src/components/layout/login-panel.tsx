import { LoginForm } from "@/components/layout/login-form";
import Link from "next/link";

import styles from "./login-panel.module.css";

export function LoginPanel({ onSuccess, embedded = false }: { onSuccess?: Parameters<typeof LoginForm>[0]["onSuccess"]; embedded?: boolean }) {
    return (
        <div className={`${styles.panel} ${embedded ? styles.embedded : ""}`}>
            <section className={styles.showcase} aria-label="灵犀画布介绍">
                <div className={styles.showcaseCopy}>
                    <span className={styles.showcaseLogo} aria-label="灵犀画布" />
                    <h2 className={styles.showcaseTitle}>灵犀画布</h2>
                    <Link href="/" className={styles.homeLink}>返回首页</Link>
                </div>
                <div className={styles.preview} aria-hidden="true">
                    <div className={styles.previewGrid} />
                    <div className={styles.previewToolbar}>
                        <span className={styles.previewBrand}><span className={styles.previewBrandMark} />画布</span>
                        <span>∞</span>
                    </div>
                    <div className={`${styles.node} ${styles.nodeOne}`}><span className={styles.nodeLabel}>灵感</span><span className={styles.nodeLine} /><span className={`${styles.nodeLine} ${styles.nodeLineShort}`} /></div>
                    <div className={`${styles.node} ${styles.nodeTwo}`}><span className={styles.nodeLabel}>整理</span><span className={styles.nodeLine} /><span className={`${styles.nodeLine} ${styles.nodeLineShort}`} /></div>
                    <div className={`${styles.node} ${styles.nodeThree}`}><span className={styles.nodeLabel}>创作</span><span className={styles.nodeLine} /><span className={`${styles.nodeLine} ${styles.nodeLineShort}`} /></div>
                </div>
            </section>
            <section className={styles.formPane} aria-label="登录表单">
                <div className={styles.formSection}>
                    <LoginForm onSuccess={onSuccess} />
                    <Link href="/" className={`${styles.homeLink} ${styles.mobileHomeLink}`}>返回首页</Link>
                </div>
            </section>
        </div>
    );
}
