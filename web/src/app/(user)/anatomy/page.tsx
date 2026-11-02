"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { App, Button, Empty, Input, Segmented, Select, Tag, theme } from "antd";
	import { ArrowLeft, ArrowUp, Bot, Download, Plus, Save, Square } from "lucide-react";
	import { PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { getErrorMessage } from "@/lib/error-message";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { useUserStore } from "@/stores/use-user-store";
import { getAnatomyProject, listAnatomyProjects, saveAnatomyProject, type AnatomyExample, type AnatomySummary } from "@/services/api/anatomy";
import { AnatomyPreview } from "./components/anatomy-preview";
import { AnatomyChatReply } from "./components/anatomy-chat-reply";
import { useAnatomyChat } from "./use-anatomy-chat";

import { AnatomyProjectLibrary } from "./components/anatomy-project-library";

const examples = [
    { value: "dial-indicator", label: "百分表" },
    { value: "desk-computer", label: "桌面电脑" },
];
const initialDraft = { id: "", title: "百分表", prompt: "", svg: "", html: "", report: "", example: "dial-indicator" as AnatomyExample | undefined };

	export default function AnatomyPage() {
		return <Suspense fallback={<WorkspaceLoadingState label="正在打开交互图解" />}><AnatomyWorkspace /></Suspense>;
	}

	function AnatomyWorkspace() {
    const { message, modal } = App.useApp();
	const router = useRouter();
	const searchParams = useSearchParams();
	const projectId = searchParams.get("id") || "";
	const createMode = searchParams.get("new") === "1";
    const config = useEffectiveConfig();
    const { token: themeToken } = theme.useToken();
    const sessionId = useUserStore((s) => s.sessionId);
    const token = useUserStore((s) => s.token);
    const [draft, setDraft] = useState(initialDraft);
	const [projects, setProjects] = useState<AnatomySummary[]>([]);
	const [projectsLoading, setProjectsLoading] = useState(false);
	const [projectLoading, setProjectLoading] = useState(false);
	const loadedProjectKey = useRef("");
    const [operationName, setBusy] = useState("");
    const chat = useAnatomyChat();
    const busy = chat.running ? "generate" : operationName;
    const chatScroll = useRef<HTMLDivElement>(null);
    const followChat = useRef(true);
    const [listError, setListError] = useState("");
    const [dirty, setDirty] = useState(false);
    const [model, setModel] = useState("");
    const [svgUrl, setSvgUrl] = useState("");
    const [htmlUrl, setHtmlUrl] = useState("");
    const operation = useRef(false);
    const currentSession = useRef(sessionId);
    currentSession.current = sessionId;
    const active = useRef(true);
    useEffect(() => {
        active.current = true;
        return () => {
            active.current = false;
        };
    }, []);
    const isCurrent = useCallback((session: string) => active.current && currentSession.current === session, []);
	const refresh = useCallback(async () => {
		if (!token) {
			setProjectsLoading(false);
			return;
		}
		const session = sessionId;
		setProjectsLoading(true);
	try {
			const result = await listAnatomyProjects();
			if (isCurrent(session)) {
				setProjects(result);
				setListError("");
			}
		} catch (error) {
			if (isCurrent(session)) setListError(getErrorMessage(error, "项目列表加载失败"));
		} finally {
			if (isCurrent(session)) setProjectsLoading(false);
		}
	}, [token, sessionId, isCurrent]);
	useEffect(() => {
		let cancelled = false;
		operation.current = false;
		setBusy("");
		setListError("");
		if (!token) {
			setProjects([]);
			setDraft({ ...initialDraft, title: "", example: undefined });
			setProjectLoading(false);
			return;
		}
		if (projectId) {
			const key = `${sessionId}:${projectId}`;
			if (loadedProjectKey.current === key) return () => { cancelled = true; };
			loadedProjectKey.current = "";
			setDraft(initialDraft);
			setDirty(false);
			setProjectLoading(true);
			chat.reset();
			void getAnatomyProject(projectId).then((project) => {
				if (cancelled || currentSession.current !== sessionId) return;
				setDraft({ id: project.id, title: project.title, prompt: project.prompt, svg: project.svg, html: project.html || "", report: project.report || "", example: project.example });
				loadedProjectKey.current = key;
			}).catch((error) => {
				if (!cancelled && currentSession.current === sessionId) setListError(getErrorMessage(error, "项目打开失败"));
			}).finally(() => {
				if (!cancelled) setProjectLoading(false);
			});
		} else if (createMode) {
			loadedProjectKey.current = "";
			setProjects([]);
			setDraft({ ...initialDraft, title: "新图解", example: undefined });
			setDirty(false);
			setProjectLoading(false);
			chat.reset();
		} else {
			loadedProjectKey.current = "";
			setDraft(initialDraft);
			setDirty(false);
			setProjectLoading(false);
			chat.reset();
			void refresh();
		}
		return () => { cancelled = true; };
	}, [projectId, createMode, sessionId, refresh]);
    useEffect(() => {
        const element = chatScroll.current;
        if (element && followChat.current) element.scrollTop = element.scrollHeight;
    }, [chat.messages]);
    useEffect(() => {
        if (!draft.svg) {
            setSvgUrl("");
            return;
        }
        // SVG is displayed as an image document, never inserted into the page DOM.
        const url = URL.createObjectURL(new Blob([draft.svg.replace(/currentColor/g, themeToken.colorText)], { type: "image/svg+xml" }));
        setSvgUrl(url);
        return () => URL.revokeObjectURL(url);
    }, [draft.svg, themeToken.colorText]);
    useEffect(() => {
        if (!draft.html) {
            setHtmlUrl("");
            return;
        }
        const url = URL.createObjectURL(new Blob([draft.html], { type: "text/html;charset=utf-8" }));
        setHtmlUrl(url);
        return () => URL.revokeObjectURL(url);
    }, [draft.html]);
    useEffect(() => {
        if (!dirty) return;
        const warn = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener("beforeunload", warn);
        return () => window.removeEventListener("beforeunload", warn);
    }, [dirty]);
    const change = (values: Partial<typeof draft>) => {
        setDraft((old) => ({ ...old, ...values }));
        setDirty(true);
    };
    const confirmReplace = (action: () => void) => {
        if (!dirty) {
            action();
            return;
        }
        modal.confirm({ title: "放弃未保存的修改？", content: "当前内容尚未保存到服务器。", okText: "放弃修改", cancelText: "继续编辑", onOk: action });
    };
    const run = async (name: string, action: (session: string) => Promise<void>) => {
        if (operation.current) return;
        const session = sessionId;
        operation.current = true;
        setBusy(name);
        try {
            await action(session);
        } catch (error) {
            if (isCurrent(session)) message.error(getErrorMessage(error, "操作失败，当前内容已保留"));
        } finally {
            if (isCurrent(session)) {
                operation.current = false;
                setBusy("");
            }
        }
    };
	const save = () => run("save", async (session) => {
		const result = await saveAnatomyProject(draft);
		if (!isCurrent(session)) return;
		setDraft({ id: result.id, title: result.title, prompt: result.prompt, svg: result.svg, html: result.html || "", report: result.report || "", example: result.example });
		setDirty(false);
		loadedProjectKey.current = `${session}:${result.id}`;
		message.success("项目已保存到服务器");
		if (!projectId) router.replace(`/anatomy?id=${encodeURIComponent(result.id)}`);
		await refresh();
	});
    const generate = () => {
        if (busy) return;
        if (!config.imageModel && !draft.html) {
            message.warning("未配置默认图片模型，请先在模型配置中设置后再制作图解");
            return;
        }
        followChat.current = true;
        void chat.send(model || config.textModel, { html: draft.html, svg: draft.svg, example: draft.example }, (result, prompt) => {
            change({ title: result.title, prompt, svg: result.svg, html: result.html || "", report: (result.report || []).join("\n"), example: undefined });
        });
    };
    const download = () => {
        if (draft.html && htmlUrl) {
            const link = document.createElement("a");
            link.href = htmlUrl;
            link.download = `${draft.title || "图解"}.html`;
            link.click();
            return;
        }
        if (draft.example) {
            const link = document.createElement("a");
            link.href = `/anatomy/${draft.example}.html`;
            link.download = `${draft.example}.html`;
            link.click();
        } else if (svgUrl) {
            const link = document.createElement("a");
            link.href = svgUrl;
            link.download = `${draft.title || "图解"}.svg`;
            link.click();
        }
    };
	const resetChat = () => { chat.reset(); followChat.current = true; };
	if (!projectId && !createMode) return <AnatomyProjectLibrary projects={projects} loading={projectsLoading} error={listError} onRefresh={refresh} />;
	if (projectLoading) return <WorkspaceLoadingState label="正在打开图解项目" />;
	if (projectId && listError && !draft.id) return <WorkspaceState variant="error" title="项目打开失败" description={listError} action={<Button href="/anatomy">返回项目列表</Button>} />;
	const returnToLibrary = () => confirmReplace(() => router.push("/anatomy"));
	return <>
            <PageHeader
                title="交互图解"
                meta={<Tag>{dirty ? "未保存" : draft.id ? "已保存" : draft.example ? "内置示例" : "新项目"}</Tag>}
                actions={
                    <div className="flex flex-wrap gap-2">
						<Button disabled={!!busy} icon={<ArrowLeft className="size-4" />} onClick={returnToLibrary}>项目列表</Button>
                        <Button disabled={!!busy || (!draft.html && !draft.svg && !draft.example)} icon={<Download className="size-4" />} onClick={download}>
                            {draft.example || draft.html ? "下载 HTML" : "下载 SVG"}
                        </Button>
                        <Button type="primary" loading={busy === "save"} disabled={!!busy || !draft.title.trim() || (!draft.html && !draft.svg && !draft.example)} icon={<Save className="size-4" />} onClick={() => void save()}>
                            保存项目
                        </Button>
                    </div>
                }
            />
            <section className="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_420px]">
                <article className="min-w-0 overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)]">
                    <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--workspace-border)] px-4 py-3">
                        <span className="text-sm font-medium">{draft.title || "图解预览"}</span>
                        <Segmented
                            disabled={!!busy}
                            options={examples}
                            value={draft.example || ""}
                            onChange={(value) =>
                                confirmReplace(() => {
                                    setDraft({ ...initialDraft, example: value as AnatomyExample, title: examples.find((e) => e.value === value)!.label });
                                    setDirty(false);
                                    resetChat();
                                })
                            }
                        />
                    </div>
                    {draft.example ? (
                        <AnatomyPreview key={`${draft.id}-${draft.example}`} example={draft.example} />
                    ) : draft.html ? (
                        <div>
                            <iframe title={draft.title} sandbox="allow-scripts" referrerPolicy="no-referrer" srcDoc={draft.html} className="h-[720px] w-full border-0" />
                            <p className="whitespace-pre-line border-t border-[var(--workspace-border)] p-4 text-xs leading-5 text-[var(--workspace-muted)]">{draft.report || "待验收作品：未执行浏览器及视觉检查"}{"\n"}预览在隔离沙箱内运行；下载后打开的 HTML 不再受此沙箱保护。</p>
                        </div>
                    ) : svgUrl ? (
                        <div className="flex min-h-[440px] items-center justify-center p-6 text-[var(--workspace-ink)]">
                            <img className="max-h-[650px] w-full object-contain" src={svgUrl} alt={draft.title} />
                        </div>
                    ) : (
                        <div className="flex min-h-[440px] items-center justify-center p-6">
                            <Empty description="输入概念后生成你的第一份交互图解" />
                        </div>
                    )}
                    <p className="border-t border-[var(--workspace-border)] p-4 text-xs leading-5 text-[var(--workspace-muted)]">
                        {draft.example ? "内置示例保留键盘、鼠标和动画交互；MIT License 随 HTML 保留。" : draft.html ? "实体配图已嵌入 HTML，交互预览在隔离沙箱中运行；保存后可从项目列表重新打开。" : "SVG 以图片方式预览，不执行脚本；保存后可从项目列表重新打开。"}
                    </p>
                </article>
                <aside className="min-w-0 space-y-4">
                    <section className="flex h-[min(780px,calc(100dvh-180px))] min-h-[520px] flex-col overflow-hidden rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)]" aria-label="图解聊天">
                        <div className="flex items-center justify-between gap-3 border-b border-[var(--workspace-border)] px-4 py-3">
                            <h2 className="flex items-center gap-2 text-sm font-medium"><Bot className="size-4" />图解 Agent</h2>
                            <Button size="small" type="text" disabled={!!busy || !chat.messages.length} icon={<Plus className="size-3.5" />} onClick={resetChat}>新对话</Button>
                        </div>
                        <div className="border-b border-[var(--workspace-border)] px-4 py-3">
                            <Input aria-label="项目标题" placeholder="项目标题" maxLength={100} variant="borderless" disabled={!!busy} value={draft.title} onChange={(e) => change({ title: e.target.value })} />
                        </div>
                        <div ref={chatScroll} role="log" aria-label="图解对话记录" className="min-h-0 flex-1 space-y-5 overflow-y-auto overscroll-contain px-4 py-4" onScroll={(event) => {
                            const element = event.currentTarget;
                            followChat.current = element.scrollHeight - element.scrollTop - element.clientHeight < 64;
                        }}>
                            {chat.messages.length ? chat.messages.map((item) => <AnatomyChatReply key={item.id} message={item} />) : <div className="flex h-full flex-col items-center justify-center gap-3 px-5 text-center">
                                <Bot className="size-8 text-[var(--workspace-muted)]" />
                                <h3 className="text-base font-medium">一起制作交互图解</h3>
                                <p className="text-sm leading-6 text-[var(--workspace-muted)]">描述你的想法，或针对当前预览提出修改。制作完成后可以继续对话。</p>
                            </div>}
                        </div>
                        <div className="space-y-2 border-t border-[var(--workspace-border)] p-3">
                            <div className="rounded-xl border border-[var(--workspace-border)] bg-[var(--workspace-surface-hover)] p-2">
                                <Input.TextArea aria-label="发送图解消息" placeholder={chat.resumable ? "补充说明后发送，从中断处继续制作…" : draft.html || draft.svg ? "继续描述你想修改的地方…" : "想制作什么图解？"} value={chat.input} disabled={!!busy} onChange={(event) => chat.setInput(event.target.value)} variant="borderless" autoSize={{ minRows: 3, maxRows: 7 }} maxLength={3000} onKeyDown={(event) => {
                                    if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                                        event.preventDefault();
                                        generate();
                                    }
                                }} />
                                <div className="mt-2 flex items-center justify-between gap-2">
                                    <Select aria-label="生成模型" variant="borderless" className="min-w-0 max-w-[260px] flex-1" disabled={!!busy} value={model || config.textModel || undefined} placeholder="默认文本模型" options={config.textModels.map((name) => ({ value: name, label: name }))} onChange={setModel} />
                                    {chat.running ? <Button aria-label="停止制作" icon={<Square className="size-3.5" />} onClick={chat.stop}>停止</Button> : <Button type="primary" aria-label="发送消息" disabled={!!busy || !chat.input.trim() || (!config.imageModel && !draft.html)} icon={<ArrowUp className="size-4" />} onClick={generate} />}
                                </div>
                            </div>
                            <p className="text-[11px] leading-5 text-[var(--workspace-muted)]">Enter 发送 · Shift+Enter 换行 · {draft.html ? "复用当前作品配图" : `配图：${config.imageModel || "未配置默认图片模型"}`}</p>
                            <p className="text-[11px] leading-5 text-[var(--workspace-muted)]">对话仅在本页保留，作品需保存项目。模型调用按实际用量计费。</p>
                        </div>
                    </section>
				</aside>
			</section>
	</>;
}
