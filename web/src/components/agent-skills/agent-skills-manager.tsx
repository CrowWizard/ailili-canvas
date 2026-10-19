"use client";

import { getErrorMessage } from "@/lib/error-message";
import { DeleteOutlined, FolderOpenOutlined, ReloadOutlined } from "@ant-design/icons";
import { Alert, App, Button, List, Modal, Space, Table, Tabs, Tag, Typography } from "antd";
import { type ChangeEvent, type DragEvent, useEffect, useRef, useState } from "react";

import { deleteUserAgentSkill, fetchSystemAgentSkills, fetchUserAgentSkills, saveUserAgentSkill, type AgentSkill, type AgentSkillFile } from "@/services/api/agent-skills";
import { useUserStore } from "@/stores/use-user-store";
import { subscribeBusinessChanges } from "@/services/business-events";
import { isBusinessConflict } from "@/services/api/request";

const textExtensions: Record<string, true> = { md: true, txt: true, json: true, yaml: true, yml: true, xml: true, csv: true, js: true, jsx: true, ts: true, tsx: true, css: true, html: true, htm: true, py: true, go: true, java: true, c: true, cc: true, cpp: true, h: true, sh: true, sql: true, toml: true, ini: true, env: true };
type WebkitEntry = { isDirectory: boolean; isFile: boolean; name: string; createReader?: () => { readEntries: (callback: (entries: WebkitEntry[]) => void) => void }; file?: (callback: (file: File) => void, error?: () => void) => void };
type ImportedSkill = Pick<AgentSkill, "name" | "description" | "content" | "files">;

const pathOf = (file: File) => file.webkitRelativePath || file.name;
const isTextFile = (file: File) => Object.hasOwn(textExtensions, file.name.split(".").pop()?.toLowerCase() || "");
const readDirectory = (entry: WebkitEntry, prefix = ""): Promise<File[]> =>
    new Promise((resolve) => {
        const currentPath = `${prefix}${entry.name}`;
        if (entry.isFile)
            return entry.file?.(
                (file) => resolve([new File([file], currentPath, { type: file.type, lastModified: file.lastModified })]),
                () => resolve([]),
            );
        const reader = entry.createReader?.();
        if (!reader) return resolve([]);
        const entries: WebkitEntry[] = [];
        const next = () =>
            reader.readEntries!((batch) => {
                if (!batch.length) return void Promise.all(entries.map((item) => readDirectory(item, `${currentPath}/`))).then((items) => resolve(items.flat()));
                entries.push(...batch);
                next();
            });
        next();
    });

function metadata(content: string, fallbackName: string) {
    const matched = content.match(/^---\s*\n([\s\S]*?)\n---\s*\n?/);
    const value = (key: string) => matched?.[1].match(new RegExp(`^${key}:\\s*["']?(.+?)["']?\\s*$`, "m"))?.[1]?.trim() ?? "";
    return { name: value("name") || fallbackName, description: value("description"), content: content.slice(matched?.[0].length ?? 0).trim() };
}

async function discoverSkills(incoming: File[]): Promise<ImportedSkill[]> {
    const files = await Promise.all(incoming.filter(isTextFile).map(async (file): Promise<AgentSkillFile> => ({ path: pathOf(file), kind: "file", content: await file.text(), sort: 0 })));
    const skillFiles = files.filter((file) => file.path.split("/").pop()?.toLowerCase() === "skill.md");
    const roots = skillFiles.map((file) => file.path.split("/").slice(0, -1).join("/"));
    return skillFiles.map((skillFile) => {
        const root = skillFile.path.split("/").slice(0, -1).join("/");
        const prefix = root ? `${root}/` : "";
        const relativeFiles = files
            .filter((file) => file.path.startsWith(prefix) && file.path !== skillFile.path && !roots.some((nestedRoot) => nestedRoot !== root && nestedRoot.startsWith(prefix) && file.path.startsWith(`${nestedRoot}/`)))
            .map((file) => ({ ...file, path: file.path.slice(prefix.length) }));
        const folders = new Set(relativeFiles.flatMap((file) => file.path.split("/").slice(0, -1).map((_, index, parts) => parts.slice(0, index + 1).join("/"))));
        return {
            ...metadata(skillFile.content ?? "", root.split("/").pop() || "Skill"),
            files: [...[...folders].map((path): AgentSkillFile => ({ path, kind: "folder", sort: 0 })), ...relativeFiles]
                .sort((left, right) => left.path.localeCompare(right.path))
                .map((file, sort) => ({ ...file, sort })),
        };
    });
}

export function AgentSkillsManager({ active = true }: { active?: boolean }) {
    const { message, modal } = App.useApp();
    const token = useUserStore((state) => state.token);
    const sessionVersion = useUserStore((state) => state.sessionVersion);
    const [skills, setSkills] = useState<AgentSkill[]>([]);
    const [systemSkills, setSystemSkills] = useState<AgentSkill[]>([]);
    const [loading, setLoading] = useState(false);
    const [dragging, setDragging] = useState(false);
    const [importing, setImporting] = useState(false);
    const [pendingImports, setPendingImports] = useState<ImportedSkill[]>([]);
    const folderInputRef = useRef<HTMLInputElement>(null);
    const revisionRef = useRef<number | undefined>(undefined);
    const [remoteChanged, setRemoteChanged] = useState(false);
    const pendingImportsRef = useRef(pendingImports);
    pendingImportsRef.current = pendingImports;
    const importingRef = useRef(importing);
    importingRef.current = importing;
    const loadSequenceRef = useRef(0);

    const load = async (discardDraft = false) => {
        if (!active || !token) return;
        const sequence = ++loadSequenceRef.current;
        const version = useUserStore.getState().sessionVersion;
        setLoading(true);
        try {
            const [snapshot, availableSystemSkills] = await Promise.all([fetchUserAgentSkills(token), fetchSystemAgentSkills()]);
            if (useUserStore.getState().token !== token || useUserStore.getState().sessionVersion !== version || sequence !== loadSequenceRef.current) return;
            if (revisionRef.current !== undefined && snapshot.revision < revisionRef.current) return;
            if (!discardDraft && (pendingImportsRef.current.length || importingRef.current)) {
                if (snapshot.revision !== revisionRef.current) setRemoteChanged(true);
                return;
            }
            revisionRef.current = snapshot.revision;
            setSkills(snapshot.data);
            setSystemSkills(availableSystemSkills);
            setRemoteChanged(false);
            if (discardDraft) setPendingImports([]);
        } catch (error) {
            if (useUserStore.getState().sessionVersion === version) message.error(getErrorMessage(error, "加载 Skill 失败"));
        } finally {
            if (useUserStore.getState().sessionVersion === version && sequence === loadSequenceRef.current) setLoading(false);
        }
    };

    useEffect(() => {
        revisionRef.current = undefined;
        setSkills([]);
        setSystemSkills([]);
        setPendingImports([]);
        setRemoteChanged(false);
        setImporting(false);
        setLoading(false);
        return () => { loadSequenceRef.current += 1; };
    }, [token, sessionVersion]);

    useEffect(() => { void load(); }, [active, token, sessionVersion]);

    useEffect(() => subscribeBusinessChanges((change) => {
        if (change.resource === "skills" || change.resource === "all") void load();
    }), [active, token, sessionVersion]);

    const refresh = () => {
        if (pendingImports.length) {
            modal.confirm({ title: "放弃待导入 Skill 并刷新？", content: "未导入的文件选择将被丢弃。", okText: "放弃并刷新", cancelText: "保留草稿", onOk: () => load(true) });
        } else void load(true);
    };

    useEffect(() => {
        folderInputRef.current?.setAttribute("webkitdirectory", "");
        folderInputRef.current?.setAttribute("directory", "");
    }, []);

    const selectFolder = async (files: File[]) => {
        const imported = await discoverSkills(files);
        if (useUserStore.getState().sessionVersion !== sessionVersion) return;
        if (!imported.length) return message.warning("未发现包含 SKILL.md 的目录");
        setPendingImports(imported);
    };

    const handleFolderChange = (event: ChangeEvent<HTMLInputElement>) => {
        void selectFolder(Array.from(event.target.files ?? []));
        event.target.value = "";
    };

    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragging(false);
        const entries = Array.from(event.dataTransfer.items)
            .map((item) => (item as DataTransferItem & { webkitGetAsEntry?: () => WebkitEntry | null }).webkitGetAsEntry?.())
            .filter((entry): entry is WebkitEntry => Boolean(entry));
        if (entries.length) void Promise.all(entries.map((entry) => readDirectory(entry))).then((items) => void selectFolder(items.flat()));
        else void selectFolder(Array.from(event.dataTransfer.files));
    };

    const importSkills = async () => {
        if (!token || !pendingImports.length) return;
        if (useUserStore.getState().token !== token || useUserStore.getState().sessionVersion !== sessionVersion) return;
        setImporting(true);
        let remaining = [...pendingImports];
        try {
            const total = remaining.length;
            while (remaining.length) {
                const saved = await saveUserAgentSkill(token, { ...remaining[0], enabled: true, sort: skills.length + total - remaining.length }, revisionRef.current);
                if (useUserStore.getState().token !== token || useUserStore.getState().sessionVersion !== sessionVersion) return;
                revisionRef.current = saved.revision;
                setSkills((current) => [...current, saved.data]);
                remaining = remaining.slice(1);
                setPendingImports(remaining);
            }
            setRemoteChanged(false);
            message.success(`已导入 ${total} 个个人 Skill`);
        } catch (error) {
            if (useUserStore.getState().sessionVersion !== sessionVersion) return;
            if (isBusinessConflict(error)) setRemoteChanged(true);
            message.error(isBusinessConflict(error) ? "Skill 已在其他窗口更新，尚未导入的文件已保留，请刷新后重新选择" : getErrorMessage(error, "导入 Skill 失败"));
        } finally {
            if (useUserStore.getState().sessionVersion === sessionVersion) setImporting(false);
        }
    };

    const remove = (skill: AgentSkill) => {
        const revision = revisionRef.current;
        modal.confirm({
            title: `删除「${skill.name}」？`,
            content: "删除后不可恢复，附属文件也会一并删除。",
            okButtonProps: { danger: true },
            onOk: async () => {
                if (!token || useUserStore.getState().sessionVersion !== sessionVersion) return;
                try {
                    const saved = await deleteUserAgentSkill(token, skill.id, revision);
                    if (useUserStore.getState().sessionVersion !== sessionVersion) return;
                    revisionRef.current = saved.revision;
                    setSkills((current) => current.filter((item) => item.id !== skill.id));
                    message.success("Skill 已删除");
                } catch (error) {
                    if (useUserStore.getState().sessionVersion !== sessionVersion) return;
                    if (isBusinessConflict(error)) setRemoteChanged(true);
                    message.error(isBusinessConflict(error) ? "Skill 已更新，请刷新后重新删除" : getErrorMessage(error, "删除 Skill 失败"));
                    throw error;
                }
            },
        });
    };

    return (
        <>
            {remoteChanged ? <Alert type="warning" showIcon className="mb-4" title="Skill 已在其他窗口或设备更新，待导入文件已保留" action={<Button onClick={refresh}>刷新</Button>} /> : null}
            <div className="mb-4 flex justify-end">
                <Space wrap>
                    <Button icon={<ReloadOutlined />} loading={loading} disabled={importing} onClick={refresh}>
                        刷新
                    </Button>
                    <Button type="primary" icon={<FolderOpenOutlined />} onClick={() => folderInputRef.current?.click()}>
                        导入 Skill 文件夹
                    </Button>
                </Space>
            </div>
            <Tabs
                items={[
                    {
                        key: "personal",
                        label: `个人 (${skills.length})`,
                        children: (
                            <>
                                <div className="mb-5 rounded-xl border border-border bg-muted p-3 text-sm text-muted-foreground">
                                    <div className="font-medium text-foreground">个人 Skill</div>
                                    <div className="mt-1">
                                        仅归你本人使用。导入根目录后，会自动识别每个包含 <Typography.Text code>SKILL.md</Typography.Text> 的子目录。
                                    </div>
                                </div>
                                <div
                                    className={`mb-5 rounded-xl border-2 border-dashed p-6 text-center transition-colors ${dragging ? "border-primary bg-accent" : "border-border bg-muted"}`}
                                    onDragOver={(event) => {
                                        event.preventDefault();
                                        setDragging(true);
                                    }}
                                    onDragLeave={() => setDragging(false)}
                                    onDrop={handleDrop}
                                >
                                    <FolderOpenOutlined className="mb-2 text-2xl" />
                                    <Typography.Paragraph className="mb-2">拖入个人 Skill 文件夹，或从本机选择一个文件夹</Typography.Paragraph>
                                    <Button onClick={() => folderInputRef.current?.click()}>选择文件夹</Button>
                                    <Typography.Text className="mt-2 block" type="secondary">
                                        名称与描述来自 SKILL.md frontmatter；没有名称时使用目录名。其他文本文件会保存为附属文件。
                                    </Typography.Text>
                                </div>
                                <input ref={folderInputRef} type="file" multiple className="hidden" onChange={handleFolderChange} />
                                <Table
                                    rowKey="id"
                                    loading={loading}
                                    dataSource={skills}
                                    scroll={{ x: 680 }}
                                    columns={[
                                        {
                                            title: "名称",
                                            dataIndex: "name",
                                            render: (value: string, skill: AgentSkill) => (
                                                <Space direction="vertical" size={0}>
                                                    <Typography.Text strong>{value}</Typography.Text>
                                                    {skill.description && <Typography.Text type="secondary">{skill.description}</Typography.Text>}
                                                </Space>
                                            ),
                                        },
                                        { title: "状态", dataIndex: "enabled", render: (value: boolean) => (value ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>) },
                                        { title: "排序", dataIndex: "sort" },
                                        {
                                            title: "操作",
                                            render: (_: unknown, skill: AgentSkill) => (
                                                <Button type="link" danger icon={<DeleteOutlined />} onClick={() => remove(skill)}>
                                                    删除
                                                </Button>
                                            ),
                                        },
                                    ]}
                                />
                            </>
                        ),
                    },
                    {
                        key: "system",
                        label: `通用 (${systemSkills.length})`,
                        children: (
                            <List
                                loading={loading}
                                className="pr-2"
                                dataSource={systemSkills}
                                locale={{ emptyText: "暂无可用的通用 Skill" }}
                                renderItem={(skill) => (
                                    <List.Item>
                                        <List.Item.Meta
                                            title={
                                                <span>
                                                    {skill.name}
                                                    {skill.enabled ? <Tag color="green" className="ml-2">启用</Tag> : <Tag className="ml-2">停用</Tag>}
                                                </span>
                                            }
                                            description={skill.description || "暂无描述"}
                                        />
                                        <Typography.Text type="secondary">{skill.files?.filter((file) => file.kind === "file").length ?? 0} 个附属文件</Typography.Text>
                                    </List.Item>
                                )}
                            />
                        ),
                    },
                ]}
            />
            <Modal title="确认导入个人 Skill" open={pendingImports.length > 0} onCancel={() => setPendingImports([])} onOk={() => void importSkills()} confirmLoading={importing} okText="确认导入">
                <Typography.Paragraph type="secondary">将创建 {pendingImports.length} 个仅你本人可见的 Skill，并自动启用、按当前末尾顺序排列。</Typography.Paragraph>
                <Space direction="vertical" style={{ width: "100%" }}>
                    {pendingImports.map((skill, index) => (
                        <div key={`${skill.name}-${index}`} className="rounded border px-3 py-2">
                            <Typography.Text strong>{skill.name}</Typography.Text>
                            {skill.description && <Typography.Text type="secondary"> · {skill.description}</Typography.Text>}
                            <br />
                            <Typography.Text type="secondary">{skill.files?.filter((file) => file.kind === "file").length ?? 0} 个附属文件</Typography.Text>
                        </div>
                    ))}
                </Space>
            </Modal>
        </>
    );
}

