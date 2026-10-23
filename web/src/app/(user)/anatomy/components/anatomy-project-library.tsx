"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { Button, Input } from "antd";
import { ArrowUpRight, FileImage, Plus, Search } from "lucide-react";
import { PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import type { AnatomySummary } from "@/services/api/anatomy";

export function AnatomyProjectLibrary({ projects, loading, error, onRefresh }: { projects: AnatomySummary[]; loading: boolean; error: string; onRefresh: () => void }) {
	const [keyword, setKeyword] = useState("");
	const visible = useMemo(() => {
		const search = keyword.trim().toLocaleLowerCase("zh-CN");
		return search ? projects.filter((project) => project.title.toLocaleLowerCase("zh-CN").includes(search)) : projects;
	}, [keyword, projects]);
	return <>
		<PageHeader title="交互图解" description="管理制作项目，打开后继续和 Agent 对话修改。" actions={<Link href="/anatomy?new=1" className="inline-flex h-8 items-center gap-2 rounded-md bg-[var(--workspace-ink)] px-3 text-sm text-[var(--workspace-page)]"><Plus className="size-4" />新建项目</Link>} />
		<div className="flex flex-wrap items-center gap-3">
			<Input aria-label="搜索图解项目" placeholder="搜索项目名称" prefix={<Search className="size-3.5 text-[var(--workspace-muted)]" />} allowClear value={keyword} onChange={(event) => setKeyword(event.target.value)} className="w-full sm:max-w-sm" />
			<span className="text-xs tabular-nums text-[var(--workspace-muted)]" aria-live="polite">{visible.length} 个项目</span>
			<Button type="text" className="ml-auto" onClick={onRefresh} loading={loading}>刷新</Button>
		</div>
		{loading && !projects.length ? <WorkspaceLoadingState label="正在加载图解项目" /> : error && !projects.length ? <WorkspaceState variant="error" title="项目加载失败" description={error} action={<Button onClick={onRefresh}>重新加载</Button>} /> : !visible.length ? <WorkspaceState title={keyword ? "没有匹配的项目" : "还没有图解项目"} description={keyword ? "试试其他项目名称。" : "新建项目后，可以在聊天中持续制作和修改图解。"} variant={keyword ? "no-results" : "empty"} action={!keyword ? <Link href="/anatomy?new=1" className="rounded-md bg-[var(--workspace-ink)] px-3 py-2 text-sm text-[var(--workspace-page)]">新建项目</Link> : undefined} /> : <section aria-label="图解项目" aria-busy={loading} className="workspace-collection-grid">
			{visible.map((project) => <Link key={project.id} href={`/anatomy?id=${encodeURIComponent(project.id)}`} aria-label={`打开 ${project.title}`} className="group flex min-w-0 items-center gap-3 rounded-lg border border-[var(--workspace-border)] bg-[var(--workspace-surface)] p-4 text-[var(--workspace-ink)] no-underline transition-colors hover:bg-[var(--workspace-surface-muted)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--workspace-ring)]">
				<span className="grid size-10 shrink-0 place-items-center rounded-md bg-[var(--workspace-surface-muted)] text-[var(--workspace-muted)]"><FileImage className="size-5" /></span>
				<span className="min-w-0 flex-1"><strong className="block truncate text-sm font-medium">{project.title}</strong><span className="mt-1 block text-xs text-[var(--workspace-muted)]">{project.example ? "内置示例" : "交互图解"} · 更新于 {new Date(project.updatedAt).toLocaleDateString("zh-CN")}</span></span>
				<ArrowUpRight className="size-4 shrink-0 text-[var(--workspace-muted)] opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" />
			</Link>)}
		</section>}
	</>;
}
