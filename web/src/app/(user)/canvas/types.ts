import type { SeedAudioConfig } from "@/lib/seed-audio";
import type { ImageOperationSnapshot } from "./image-operation";
import type { CanvasImagePromptDraft, CanvasImagePromptKind } from "./utils/canvas-kinema-prompt";

export type Position = {
    x: number;
    y: number;
};

export type ViewportTransform = {
    x: number;
    y: number;
    k: number;
};

export enum CanvasNodeType {
    Image = "image",
    Panorama = "panorama",
    Text = "text",
    Config = "config",
    Video = "video",
    VideoCompose = "videoCompose",
    Audio = "audio",
    Director = "director",
    Group = "group",
}

export type CanvasNodeStatus = "idle" | "success" | "loading" | "error";
export type CanvasGenerationMode = "text" | "image" | "video" | "audio";
export type CanvasImageGenerationType = "generation" | "edit";

export type CameraControlOptions = {
    enabled: boolean;
    camera: string;
    lens: string;
    focalLength: number;
    aperture: number;
};

export type CanvasNodeMetadata = {
    content?: string;
    thumbnailUrl?: string;
    groupId?: string;
    imageResultTaskId?: string;
    groupKind?: "video-sequence";
    sequenceShotIds?: string[];
    sequenceOutputId?: string;
    sequenceComposeId?: string;
    sequenceOutput?: boolean;
    sequenceGroupId?: string;
    sequenceStatus?: "generating" | "composing" | "success" | "error";
    sequencePrompt?: string;
    sequenceExpanded?: boolean;
    grokSplitMode?: "auto" | "minimum" | "custom";
    grokSplitCount?: number;
    composerContent?: string;
    prompt?: string;
    imagePromptKind?: CanvasImagePromptKind;
    imagePromptRulesEnabled?: boolean;
    imagePromptDraft?: CanvasImagePromptDraft;
    imagePromptDraftPrompt?: string;
    imagePromptCompiled?: string;
    imagePromptVersion?: string;
    imagePromptTemplateIds?: string[];
    imagePromptGeneration?: {
        prompt: string;
        kind: CanvasImagePromptKind;
        draft: CanvasImagePromptDraft;
        version: string;
        model: string;
        channelId: string;
        size: string;
        quality: string;
        references: string[];
    };
    sceneAssetId?: string;
    sceneBaseNodeId?: string;
    sceneTopviewNodeId?: string;
    scenePairStatus?: "waiting" | "submitted" | "error";
    excludeUpstreamText?: boolean;
    status?: CanvasNodeStatus;
    videoTaskPhase?: "unconfirmed";
    errorDetails?: string;
    fontSize?: number;
    generationMode?: CanvasGenerationMode;
    generationType?: CanvasImageGenerationType;
    model?: string;
    channelId?: string;
    size?: string;
    quality?: string;
    count?: number;
    seconds?: string;
    vquality?: string;
    mode?: string;
    negativePrompt?: string;
    generateAudio?: string;
    characterOrientation?: string;
    watermark?: string;
    audioVoice?: string;
    audioFormat?: string;
    audioSpeed?: string;
    audioInstructions?: string;
    grokTtsVoice?: string;
    grokTtsLanguage?: string;
    grokTtsFormat?: string;
    grokTtsSpeed?: string;
    glmTtsVoice?: string;
    glmTtsFormat?: string;
    glmTtsSpeed?: string;
    mimoTtsVoice?: string;
    mimoTtsFormat?: string;
    mimoVoiceDesignPrompt?: string;
    geminiTtsVoice?: string;
    mimoVoiceCloneAudioNodeId?: string;
    seedAudio?: Partial<SeedAudioConfig>;
    seedAudioReferenceNodeIds?: string[];
    seedAudioReferenceDrafts?: { audio: string[]; image: string[] };
    references?: string[];
    naturalWidth?: number;
    naturalHeight?: number;
    freeResize?: boolean;
    isBatchRoot?: boolean;
    batchRootId?: string;
    batchChildIds?: string[];
    batchUsesReferenceImages?: boolean;
    primaryImageId?: string;
    imageBatchExpanded?: boolean;
    imageGroup?: boolean;
    storageKey?: string;
    mimeType?: string;
    bytes?: number;
    durationMs?: number;
    originalDurationMs?: number;
    subtitleStorageKey?: string;
    subtitleUrl?: string;
    downloadStorageKey?: string;
    downloadUrl?: string;
    downloadMimeType?: string;
    generationDurationMs?: number;
    startedAt?: number;
    generationStoppedAt?: number;
    progress?: number;
    imageTaskId?: string;
    imageTaskPhase?: "preparing" | "submitting" | "accepted" | "confirming" | "unconfirmed";
    imageTaskConfirmationStartedAt?: number;
    imageOperation?: ImageOperationSnapshot;
    imageTaskResultId?: string;
    videoTaskId?: string;
    videoTaskVideoId?: string;
    audioTaskId?: string;
    audioTaskPhase?: "unconfirmed";
    cancelRequestedAt?: string;
    audioTaskResultId?: string;
    composeSourceIds?: string[];
    composeSourceOrder?: string[];
    videoNumber?: number;
    composeOutputNodeId?: string;
    composeStartedAt?: number;
    composeOutputStorageKey?: string;
    firstFrameNodeId?: string;
    lastFrameNodeId?: string;
    multiShot?: string;
    shotType?: string;
    klingImageNodeIds?: string[];
    klingMultiPrompt?: { textNodeId?: string; duration?: string }[];
    klingElementList?: { name?: string; description?: string; nodeIds?: string[] }[];
    cameraControl?: CameraControlOptions;
    panoramaSourcePrompt?: string;
    panoramaFinalPrompt?: string;
    panoramaProjection?: "equirectangular";
    directorProject?: unknown;
};

export type CanvasDirectorPanorama = {
    edgeId: string;
    sourceNodeId: string;
    imageUrl: string;
    fileName: string;
    projectionMode: "equirectangular" | "backdrop";
};

export type CanvasDirectorCapture = {
    dataUrl: string;
    fileName: string;
};

export type CanvasDirectorVideo = {
    blob: Blob;
    fileName: string;
    width: number;
    height: number;
    durationSeconds: number;
};

export type CanvasNodeData = {
    id: string;
    currentAttemptId?: string;
    type: CanvasNodeType;
    title: string;
    position: Position;
    width: number;
    height: number;
    metadata?: CanvasNodeMetadata;
};

export type CanvasConnection = {
    id: string;
    fromNodeId: string;
    toNodeId: string;
};

export type CanvasAssistantReference = {
    id: string;
    type: CanvasNodeType;
    title: string;
    label?: string;
    dataUrl?: string;
    url?: string;
    storageKey?: string;
    mimeType?: string;
    text?: string;
};

export type InsertAssetPayload =
    | { kind: "text"; content: string; title: string; assetId?: string; source?: "asset" | "library" }
    | { kind: "image"; dataUrl: string; title: string; storageKey?: string; assetId?: string; width?: number; height?: number; bytes?: number; mimeType?: string; source?: "asset" | "library" }
    | { kind: "video"; url: string; title: string; storageKey?: string; assetId?: string; width?: number; height?: number; bytes?: number; mimeType?: string; source?: "asset" | "library" }
    | { kind: "audio"; url: string; title: string; storageKey?: string; assetId?: string; bytes?: number; mimeType?: string; durationMs?: number; originalDurationMs?: number; subtitleStorageKey?: string; subtitleUrl?: string; downloadStorageKey?: string; downloadUrl?: string; downloadMimeType?: string; source?: "asset" | "library" };

export type PendingAgentAsset = {
    nodeId: string;
    payload: InsertAssetPayload;
    reference: CanvasAssistantReference;
};

export type CanvasPendingAgentRequest = {
    prompt: string;
    assets: PendingAgentAsset[];
    skillIds?: string[];
};

export type CanvasAssistantImage = {
    id: string;
    dataUrl: string;
    storageKey?: string;
    width?: number;
    height?: number;
    bytes?: number;
    mimeType?: string;
    prompt: string;
    source?: "asset" | "library";
};

export type CanvasAgentPhase = "intake" | "concept" | "script" | "breakdown" | "references" | "storyboard" | "video" | "audio" | "review" | "complete";

export type CanvasAgentConfig = {
    textModel?: string;
    textChannelId?: string;
    imageQuality: string;
    imageSize: string;
    videoQuality: string;
    videoSize: string;
    autoSubmitMedia: boolean;
    reasoningEnabled?: boolean;
};

export type CanvasAgentState = {
    phase: CanvasAgentPhase;
    brief?: string;
    targetDurationSeconds?: number;
    approvedPlan?: string;
    approvedNodeIds: string[];
    referenceNodeIds: string[];
    pendingTaskIds: string[];
    completedTaskIds: string[];
};

export type CanvasAgentBlockStatus = "running" | "waiting" | "success" | "error" | "cancelled" | "interrupted";

export type CanvasAgentBlock = {
    id: string;
    runId: string;
    order: number;
    kind: "commentary" | "tool" | "plan" | "final" | "error" | "stop";
    status: CanvasAgentBlockStatus;
    text?: string;
    title?: string;
    tool?: string;
    nodeIds?: string[];
    taskIds?: string[];
    details?: unknown;
    media?: { total: number; completed: number; failed: number; pending: number };
};

export type CanvasAgentPlanItem = {
    id: string;
    title: string;
    status: "pending" | "running" | "waiting" | "completed" | "failed" | "cancelled";
    nodeIds?: string[];
    taskIds?: string[];
};

export type CanvasAssistantMessageStatus = "thinking" | CanvasAgentBlockStatus;

export type CanvasAgentRecovery = {
    canResume: boolean;
    lastCompletedStep: number;
    currentStep: number;
    blockedReason?: string;
};

export type CanvasAssistantMessage = {
    id: string;
    role: "user" | "assistant";
    text: string;
    runId?: string;
    eventId?: number;
    recovery?: CanvasAgentRecovery;
    blocks?: CanvasAgentBlock[];
    plan?: CanvasAgentPlanItem[];
    skillIds?: string[];
    status?: CanvasAssistantMessageStatus;
    activity?: string;
    references?: CanvasAssistantReference[];
    images?: CanvasAssistantImage[];
};

export type CanvasAssistantSession = {
    id: string;
    title: string;
    activeSkillIds?: string[];
    activeRunId?: string;
    lastRunId?: string;
    messages: CanvasAssistantMessage[];
    agentState: CanvasAgentState;
    createdAt: string;
    updatedAt: string;
};

export type ConnectionHandle = {
    nodeId: string;
    handleType: "source" | "target";
};

export type SelectionBox = {
    startWorldX: number;
    startWorldY: number;
    currentWorldX: number;
    currentWorldY: number;
    additive: boolean;
    initialSelectedNodeIds: string[];
};

export type ContextMenuState =
    | {
          type: "canvas";
          x: number;
          y: number;
          position: Position;
      }
    | {
          type: "node";
          x: number;
          y: number;
          nodeId: string;
      }
    | {
          type: "connection";
          x: number;
          y: number;
          connectionId: string;
      };
