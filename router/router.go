package router

import (
	"net/http"

	"github.com/CrowWizard/canvas/handler"
	"github.com/CrowWizard/canvas/middleware"
	"github.com/CrowWizard/canvas/service"
	"github.com/gin-gonic/gin"
)

func New() *gin.Engine {
	router := gin.New()
	router.Use(middleware.RequestIDLogger(), middleware.RequestRecovery())
	router.Use(middleware.APIAuth)
	router.RedirectTrailingSlash = false
	_ = router.SetTrustedProxies(nil)
	api := router.Group("/api")
	api.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	api.GET("/health/live", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	api.GET("/health/ready", func(c *gin.Context) {
		if err := service.CheckReadiness(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})
	api.POST("/auth/login", gin.WrapF(handler.Login))
	api.POST("/auth/register", gin.WrapF(handler.Register))
	api.GET("/auth/options", gin.WrapF(handler.AuthOptions))
	api.POST("/auth/logout", gin.WrapF(handler.Logout))
	api.POST("/admin/login", gin.WrapF(handler.AdminLogin))

	api.GET("/models", gin.WrapF(handler.ListModels))
	api.GET("/auth/me", gin.WrapF(handler.CurrentUser))
	api.GET("/settings", gin.WrapF(handler.Settings))
	api.GET("/contact", gin.WrapF(handler.PublicContact))
	api.GET("/agent-skills", gin.WrapF(handler.AgentSkills))
	api.GET("/agent-skills/:id/file", func(c *gin.Context) {
		handler.AgentSkillFile(c.Writer, c.Request, c.Param("id"))
	})
	api.GET("/storage/config", gin.WrapF(handler.StorageConfig))
	api.POST("/media/extract-audio", gin.WrapF(handler.ExtractMediaAudio))
	api.GET("/v1/voice-input", gin.WrapF(handler.VoiceInput))

	api.GET("/showcase", gin.WrapF(handler.ListShowcase))
	api.GET("/showcase/:id", func(c *gin.Context) {
		handler.GetShowcase(c.Writer, c.Request, c.Param("id"))
	})
	api.POST("/showcase", gin.WrapF(handler.PublishShowcase))
	api.POST("/showcase/:id/clone", func(c *gin.Context) {
		handler.CloneShowcase(c.Writer, c.Request, c.Param("id"))
	})
	api.DELETE("/showcase/:id", func(c *gin.Context) {
		handler.DeleteShowcase(c.Writer, c.Request, c.Param("id"))
	})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		api.Handle(method, "/showcase/:id/files/:objectId/content", func(c *gin.Context) {
			handler.ShowcaseContent(c.Writer, c.Request, c.Param("id"), c.Param("objectId"))
		})
		api.Handle(method, "/showcase/:id/files/:objectId/thumbnail", func(c *gin.Context) {
			handler.ShowcaseThumbnail(c.Writer, c.Request, c.Param("id"), c.Param("objectId"))
		})
	}

	api.POST("/files/access", gin.WrapF(handler.FileAccessBatch))
	api.POST("/files/thumbnails/status", gin.WrapF(handler.FileThumbnailStatuses))
	api.GET("/files/:id", func(c *gin.Context) {
		handler.FileInfo(c.Writer, c.Request, c.Param("id"))
	})
	api.GET("/files/:id/content", func(c *gin.Context) {
		handler.FileContent(c.Writer, c.Request, c.Param("id"))
	})
	api.HEAD("/files/:id/content", func(c *gin.Context) {
		handler.FileContent(c.Writer, c.Request, c.Param("id"))
	})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		api.Handle(method, "/files/:id/thumbnail", func(c *gin.Context) {
			handler.FileThumbnail(c.Writer, c.Request, c.Param("id"))
		})
	}
	api.GET("/files/:id/access", func(c *gin.Context) {
		handler.FileAccess(c.Writer, c.Request, c.Param("id"))
	})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		router.Handle(method, "/media/files/:id/content", func(c *gin.Context) {
			handler.UpstreamFileContent(c.Writer, c.Request, c.Param("id"))
		})
	}
	api.POST("/ai/direct-request", gin.WrapF(handler.PrepareDirectAIRequest))
	ai := api.Group("/ai")
	ai.POST("/chat/completions", gin.WrapF(handler.AIChatCompletions))
	ai.POST("/responses", gin.WrapF(handler.AIResponses))
	ai.POST("/images/generations", gin.WrapF(handler.AIImagesGenerations))
	ai.POST("/images/edits", gin.WrapF(handler.AIImagesEdits))
	ai.POST("/videos/generations", gin.WrapF(handler.AIVideos))
	ai.GET("/videos/:id", func(c *gin.Context) {
		handler.AIVideo(c.Writer, c.Request, c.Param("id"))
	})
	ai.GET("/videos/:id/content", func(c *gin.Context) {
		handler.AIVideoContent(c.Writer, c.Request, c.Param("id"))
	})
	ai.POST("/audio/speech", gin.WrapF(handler.AIAudioSpeech))

	agent := api.Group("/canvas/agent")
	agent.GET("/sessions", gin.WrapF(handler.CanvasAgentSessions))
	agent.POST("/sessions", gin.WrapF(handler.CanvasAgentCreateSession))
	agent.PATCH("/sessions/:sessionId", func(c *gin.Context) {
		handler.CanvasAgentRenameSession(c.Writer, c.Request, c.Param("sessionId"))
	})
	agent.DELETE("/sessions/:sessionId", func(c *gin.Context) {
		handler.CanvasAgentDeleteSession(c.Writer, c.Request, c.Param("sessionId"))
	})
	agent.POST("/sessions/:sessionId/runs", func(c *gin.Context) {
		handler.CanvasAgentStartRun(c.Writer, c.Request, c.Param("sessionId"))
	})
	agent.GET("/runs/:runId", func(c *gin.Context) {
		handler.CanvasAgentGetRun(c.Writer, c.Request, c.Param("runId"))
	})
	agent.GET("/runs/:runId/events", func(c *gin.Context) {
		handler.CanvasAgentRunEvents(c.Writer, c.Request, c.Param("runId"))
	})
	agent.POST("/runs/:runId/cancel", func(c *gin.Context) {
		handler.CanvasAgentCancelRun(c.Writer, c.Request, c.Param("runId"))
	})
	agent.POST("/runs/:runId/approval", func(c *gin.Context) {
		handler.CanvasAgentApproveRun(c.Writer, c.Request, c.Param("runId"))
	})

	v1 := api.Group("/v1")
	v1.GET("/anatomy/projects", gin.WrapF(handler.UserAnatomyProjects))
	v1.POST("/anatomy/projects", gin.WrapF(handler.SaveUserAnatomyProject))
	v1.GET("/anatomy/projects/:id", func(c *gin.Context) {
		c.Request.SetPathValue("id", c.Param("id"))
		handler.UserAnatomyProject(c.Writer, c.Request)
	})
	v1.GET("/anatomy/checkpoints/:id", func(c *gin.Context) {
		c.Request.SetPathValue("id", c.Param("id"))
		handler.UserAnatomyCheckpoint(c.Writer, c.Request)
	})
	v1.POST("/anatomy/generate", gin.WrapF(handler.GenerateAnatomy))
	v1.POST("/anatomy/generate/stream", gin.WrapF(handler.GenerateAnatomyStream))
	v1.POST("/images/generations", gin.WrapF(handler.AIImagesGenerations))
	v1.GET("/agent-skills", gin.WrapF(handler.BusinessRevision("skills", handler.UserAgentSkills)))
	v1.GET("/agent-skills/:id/file", func(c *gin.Context) {
		handler.BusinessRevision("skills", func(w http.ResponseWriter, r *http.Request) { handler.UserAgentSkillFile(w, r, c.Param("id")) })(c.Writer, c.Request)
	})
	v1.POST("/agent-skills", gin.WrapF(handler.BusinessRevision("skills", handler.SaveUserAgentSkill)))
	v1.DELETE("/agent-skills/:id", func(c *gin.Context) {
		handler.BusinessRevision("skills", func(w http.ResponseWriter, r *http.Request) { handler.DeleteUserAgentSkill(w, r, c.Param("id")) })(c.Writer, c.Request)
	})
	v1.POST("/images/edits", gin.WrapF(handler.AIImagesEdits))
	v1.POST("/responses", gin.WrapF(handler.AIResponses))
	v1.POST("/chat/completions", gin.WrapF(handler.AIChatCompletions))
	v1.POST("/audio/speech", gin.WrapF(handler.AIAudioSpeech))
	v1.GET("/tts/voices", gin.WrapF(handler.AITTSVoices))
	v1.GET("/billing", gin.WrapF(handler.UserBillingCharges))
	v1.GET("/credits", gin.WrapF(handler.UserCredits))
	v1.GET("/credit-logs", gin.WrapF(handler.UserCreditLogs))
	v1.GET("/promotion", gin.WrapF(handler.UserPromotion))
	v1.POST("/promotion/check-in", gin.WrapF(handler.UserPromotionCheckIn))
	v1.GET("/promotion/invitations", gin.WrapF(handler.UserPromotionInvitations))
	v1.POST("/promotion/invitations/draw", gin.WrapF(handler.UserPromotionDrawInvitation))
	v1.POST("/promotion/phone/send", gin.WrapF(handler.UserPromotionSendPhone))
	v1.POST("/promotion/phone/verify", gin.WrapF(handler.UserPromotionVerifyPhone))
	v1.POST("/promotion/agent/apply", gin.WrapF(handler.UserPromotionApplyAgent))
	v1.GET("/promotion/customers", gin.WrapF(handler.UserPromotionCustomers))
	v1.GET("/promotion/commissions", gin.WrapF(handler.UserPromotionCommissions))
	v1.POST("/promotion/transfer", gin.WrapF(handler.UserPromotionTransfer))
	v1.POST("/promotion/redeem", gin.WrapF(handler.UserPromotionRedeem))
	v1.POST("/canvas/tasks/delete", gin.WrapF(handler.DeleteUserCanvasTasks))
	operations := v1.Group("/canvas/image-operations")
	operations.GET("/models", gin.WrapF(handler.UserImageOperationModels))
	operations.GET("", gin.WrapF(handler.UserImageOperations))
	operations.POST("", gin.WrapF(handler.CreateImageOperation))
	operations.GET("/:id", func(c *gin.Context) { handler.UserImageOperation(c.Writer, c.Request, c.Param("id")) })
	operations.POST("/:id/complete-local", func(c *gin.Context) { handler.CompleteLocalImageOperation(c.Writer, c.Request, c.Param("id")) })
	operations.POST("/:id/retry", func(c *gin.Context) { handler.RetryImageOperation(c.Writer, c.Request, c.Param("id")) })
	operations.DELETE("/:id", func(c *gin.Context) { handler.DeleteImageOperation(c.Writer, c.Request, c.Param("id")) })
	v1.POST("/canvas/image-tasks", gin.WrapF(handler.CreateCanvasImageTask))
	v1.GET("/canvas/image-tasks", gin.WrapF(handler.UserCanvasImageTasks))
	v1.POST("/canvas/image-tasks/status", gin.WrapF(handler.BatchCanvasImageTasks))
	v1.GET("/canvas/image-tasks/:id", func(c *gin.Context) {
		handler.GetCanvasImageTask(c.Writer, c.Request, c.Param("id"))
	})
	v1.DELETE("/canvas/image-tasks/:id", func(c *gin.Context) {
		handler.DeleteUserCanvasImageTask(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/audio-tasks", gin.WrapF(handler.CreateCanvasAudioTask))
	v1.GET("/canvas/audio-tasks/:id", func(c *gin.Context) {
		handler.GetCanvasAudioTask(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/ai-logs", gin.WrapF(handler.ClientAICallLog))
	v1.POST("/videos", gin.WrapF(handler.AIVideos))
	v1.POST("/videos/recover", gin.WrapF(handler.RecoverUserVideo))
	v1.POST("/videos/recover-canvas-task", gin.WrapF(handler.RecoverCanvasVideoTask))
	v1.POST("/videos/concat", gin.WrapF(handler.ConcatUserVideos))
	v1.GET("/video-tasks", gin.WrapF(handler.UserVideoTasks))
	v1.DELETE("/video-tasks/:id", func(c *gin.Context) {
		handler.DeleteUserVideoTask(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/media/references/presign", gin.WrapF(handler.PresignReferenceMedia))
	v1.POST("/media/references/complete", gin.WrapF(handler.CompleteReferenceMedia))

	v1.GET("/videos/:id", func(c *gin.Context) {
		handler.AIVideo(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/videos/:id/content", func(c *gin.Context) {
		handler.AIVideoContent(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/workflows", gin.WrapF(handler.BusinessRevision("workflows", handler.UserWorkflows)))
	v1.POST("/workflows", gin.WrapF(handler.BusinessRevision("workflows", handler.SaveUserWorkflow)))
	v1.POST("/workflows/agent-draft", gin.WrapF(handler.DraftUserWorkflow))
	v1.DELETE("/workflows/:id", func(c *gin.Context) {
		handler.BusinessRevision("workflows", func(w http.ResponseWriter, r *http.Request) { handler.DeleteUserWorkflow(w, r, c.Param("id")) })(c.Writer, c.Request)
	})

	v1.POST("/files/presign", gin.WrapF(handler.PresignFile))
	v1.POST("/files/complete", gin.WrapF(handler.CompleteFile))
	v1.POST("/files", gin.WrapF(handler.UploadFile))
	v1.POST("/files/direct", gin.WrapF(handler.RegisterDirectFile))
	v1.DELETE("/files/:id", func(c *gin.Context) {
		handler.DeleteFile(c.Writer, c.Request, c.Param("id"))
	})
	v1.DELETE("/files/:id/record", func(c *gin.Context) {
		handler.DeleteDirectFileRecord(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/storage/usage", gin.WrapF(handler.UserStorageUsage))
	v1.GET("/storage/categories", gin.WrapF(handler.UserStorageCategories))
	v1.GET("/storage/projects", gin.WrapF(handler.UserStorageProjects))
	v1.GET("/storage/files", gin.WrapF(handler.UserStorageFiles))
	v1.GET("/storage/delete-preview", gin.WrapF(handler.UserStorageDeletePreview))
	v1.POST("/storage/cleanup", gin.WrapF(handler.CleanupUserStorageOrphans))
	v1.GET("/user-config", gin.WrapF(handler.BusinessRevision("config", handler.UserConfig)))
	v1.GET("/user-config/model", gin.WrapF(handler.BusinessRevision("config", handler.UserConfig)))

	v1.POST("/user-config/model", gin.WrapF(handler.BusinessRevision("config", handler.SaveUserModelConfig)))

	v1.GET("/canvas/projects", gin.WrapF(handler.UserCanvasProjects))
	v1.POST("/canvas/graphs", gin.WrapF(handler.CreateUserCanvasGraph))
	v1.GET("/canvas/projects/:id/graph", func(c *gin.Context) {
		handler.UserCanvasGraph(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/graph", func(c *gin.Context) {
		handler.SaveUserCanvasGraph(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/graph/view", func(c *gin.Context) {
		handler.SaveUserCanvasGraphView(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/graph/audio", func(c *gin.Context) {
		handler.StartUserCanvasGraphAudio(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/graph/image", func(c *gin.Context) {
		handler.StartUserCanvasGraphImage(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/graph/video", func(c *gin.Context) {
		handler.StartUserCanvasGraphVideo(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/canvas/projects/:id/graph/attempts/:attemptId", func(c *gin.Context) {
		handler.UserCanvasGraphAttempt(c.Writer, c.Request, c.Param("id"), c.Param("attemptId"))
	})
	v1.POST("/canvas/projects/:id/graph/attempts/:attemptId/stop", func(c *gin.Context) {
		handler.StopUserCanvasGraphAttempt(c.Writer, c.Request, c.Param("id"), c.Param("attemptId"))
	})
	v1.GET("/canvas/projects/:id/graph/revisions", func(c *gin.Context) {
		handler.UserCanvasGraphRevisions(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/canvas/projects/:id/graph/revisions/:revision", func(c *gin.Context) {
		handler.UserCanvasGraphRevision(c.Writer, c.Request, c.Param("id"), c.Param("revision"))
	})
	v1.POST("/canvas/projects/:id/graph/restore", func(c *gin.Context) {
		handler.RestoreUserCanvasGraph(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/canvas/projects/:id/revision", func(c *gin.Context) {
		handler.UserCanvasProjectRevision(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/canvas/projects/:id", func(c *gin.Context) {
		handler.UserCanvasProject(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects", gin.WrapF(handler.SaveUserCanvasProject))
	v1.POST("/canvas/projects/:id/metadata", func(c *gin.Context) {
		handler.SaveUserCanvasMetadata(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/:id/workspace", func(c *gin.Context) {
		handler.SaveUserCanvasWorkspace(c.Writer, c.Request, c.Param("id"))
	})
	v1.POST("/canvas/projects/delete", gin.WrapF(handler.DeleteUserCanvasProjects))
	v1.GET("/canvas/projects/:id/flow/versions", func(c *gin.Context) {
		handler.UserCanvasFlowVersions(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/canvas/projects/:id/flow/versions/:revision", func(c *gin.Context) {
		handler.UserCanvasFlowVersion(c.Writer, c.Request, c.Param("id"), c.Param("revision"))
	})
	v1.POST("/canvas/projects/:id/flow/restore", func(c *gin.Context) {
		handler.RestoreUserCanvasFlow(c.Writer, c.Request, c.Param("id"))
	})
	v1.GET("/user-data/image-history", gin.WrapF(handler.HistoryRecords("image-history", handler.UserImageHistory)))
	v1.POST("/user-data/image-history", gin.WrapF(handler.HistoryRecords("image-history", handler.SaveUserImageHistory)))
	v1.GET("/generation-logs/videos", gin.WrapF(handler.HistoryRecords("video-history", handler.UserVideoGenerationLogs)))
	v1.POST("/generation-logs/videos", gin.WrapF(handler.HistoryRecords("video-history", handler.SaveUserVideoGenerationLogs)))
	v1.POST("/generation-logs/videos/delete", gin.WrapF(handler.HistoryRecords("video-history", handler.DeleteUserVideoGenerationLogs)))
	v1.DELETE("/generation-logs/videos/:id", func(c *gin.Context) {
		handler.HistoryRecords("video-history", func(w http.ResponseWriter, r *http.Request) {
			handler.DeleteUserVideoGenerationLog(w, r, c.Param("id"))
		})(c.Writer, c.Request)
	})
	v1.GET("/generation-logs/images", gin.WrapF(handler.HistoryRecords("image-history", handler.UserImageGenerationLogs)))
	v1.POST("/generation-logs/images", gin.WrapF(handler.HistoryRecords("image-history", handler.SaveUserImageGenerationLogs)))
	v1.POST("/generation-logs/images/delete", gin.WrapF(handler.HistoryRecords("image-history", handler.DeleteUserImageGenerationLogs)))
	v1.DELETE("/generation-logs/images/:id", func(c *gin.Context) {
		handler.HistoryRecords("image-history", func(w http.ResponseWriter, r *http.Request) {
			handler.DeleteUserImageGenerationLog(w, r, c.Param("id"))
		})(c.Writer, c.Request)
	})
	v1.GET("/user-data/assets", gin.WrapF(handler.BusinessRevision("assets", handler.UserAssetData)))
	v1.POST("/user-data/assets", gin.WrapF(handler.BusinessRevision("assets", handler.SaveUserAssetData)))
	api.GET("/proxy-image", gin.WrapF(handler.ProxyImage))
	api.GET("/prompts", gin.WrapF(handler.Prompts))
	api.GET("/assets", gin.WrapF(handler.Assets))

	admin := api.Group("/admin", middleware.AdminAuth)
	admin.GET("/promotion/settings", gin.WrapF(handler.AdminPromotionSettings))
	admin.POST("/promotion/settings", gin.WrapF(handler.AdminSavePromotionSettings))
	admin.GET("/promotion/agents", gin.WrapF(handler.AdminPromotionAgents))
	admin.POST("/promotion/agents/review", gin.WrapF(handler.AdminReviewPromotionAgent))
	admin.POST("/promotion/cards", gin.WrapF(handler.AdminPromotionCards))
	admin.GET("/promotion/cards", gin.WrapF(handler.AdminPromotionCardsList))
	admin.GET("/users", gin.WrapF(handler.AdminUsers))
	admin.POST("/users", gin.WrapF(handler.AdminSaveUser))
	admin.POST("/users/:id/credits", func(c *gin.Context) {
		handler.AdminAdjustUserCredits(c.Writer, c.Request, c.Param("id"))
	})
	admin.DELETE("/users/:id", func(c *gin.Context) {
		handler.AdminDeleteUser(c.Writer, c.Request, c.Param("id"))
	})
	admin.GET("/models", gin.WrapF(handler.AdminModels))
	admin.POST("/models", gin.WrapF(handler.AdminSaveModel))
	admin.DELETE("/models/:id", func(c *gin.Context) {
		handler.AdminDeleteModel(c.Writer, c.Request, c.Param("id"))
	})
	admin.GET("/credit-logs", gin.WrapF(handler.AdminCreditLogs))
	admin.GET("/billing", gin.WrapF(handler.AdminBillingCharges))
	admin.POST("/billing/phone/send", gin.WrapF(handler.AdminSendPhoneVerification))
	admin.POST("/billing/phone/verify", gin.WrapF(handler.AdminVerifyPhone))
	admin.GET("/users/:id/frozen-cleanup", func(c *gin.Context) { handler.AdminUserFrozenPreview(c.Writer, c.Request, c.Param("id")) })
	admin.POST("/users/:id/frozen-cleanup", func(c *gin.Context) { handler.AdminUserFrozenCleanup(c.Writer, c.Request, c.Param("id")) })
	admin.POST("/billing/:id/unfreeze", func(c *gin.Context) {
		handler.AdminManualUnfreezeBillingCharge(c.Writer, c.Request, c.Param("id"))
	})
	admin.POST("/billing/:id/resolve", func(c *gin.Context) {
		handler.AdminResolveBillingCharge(c.Writer, c.Request, c.Param("id"))
	})

	admin.GET("/ai-logs", gin.WrapF(handler.AdminAICallLogs))
	admin.DELETE("/ai-logs", gin.WrapF(handler.AdminDeleteAICallLogs))
	admin.GET("/settings", gin.WrapF(handler.AdminSettings))
	admin.POST("/settings/private", gin.WrapF(handler.AdminSavePrivateSettings))
	admin.POST("/settings/public/models", gin.WrapF(handler.AdminSavePublicModels))
	admin.POST("/settings/public/pricing", gin.WrapF(handler.AdminSavePublicPrices))
	admin.POST("/settings/public/prompts", gin.WrapF(handler.AdminSavePublicPrompts))
	admin.POST("/settings/public/access", gin.WrapF(handler.AdminSavePublicAccess))
	admin.POST("/settings/channel-models", gin.WrapF(handler.AdminChannelModels))
	admin.POST("/settings/channel-test", gin.WrapF(handler.AdminTestChannelModel))
	admin.POST("/upstream-usage/sync", gin.WrapF(handler.AdminUpstreamUsageSync))
	admin.GET("/upstream-usage/status", gin.WrapF(handler.AdminUpstreamUsageStatus))

	admin.GET("/prompt-categories", gin.WrapF(handler.AdminPromptCategories))
	admin.POST("/prompt-categories/sync", gin.WrapF(handler.AdminSyncPromptCategories))
	admin.POST("/prompt-categories/sync-all", gin.WrapF(handler.AdminSyncAllPromptCategories))
	admin.GET("/prompts", gin.WrapF(handler.AdminPrompts))
	admin.POST("/prompts", gin.WrapF(handler.AdminSavePrompt))
	admin.POST("/prompts/batch-delete", gin.WrapF(handler.AdminDeletePrompts))
	admin.DELETE("/prompts/:id", func(c *gin.Context) {
		handler.AdminDeletePrompt(c.Writer, c.Request, c.Param("id"))
	})
	admin.GET("/assets", gin.WrapF(handler.AdminAssets))
	admin.POST("/assets", gin.WrapF(handler.AdminSaveAsset))
	admin.DELETE("/assets/:id", func(c *gin.Context) {
		handler.AdminDeleteAsset(c.Writer, c.Request, c.Param("id"))
	})
	admin.GET("/agent-skills", gin.WrapF(handler.AdminAgentSkills))
	admin.GET("/agent-skills/:id/files", func(c *gin.Context) {
		handler.AdminAgentSkillFiles(c.Writer, c.Request, c.Param("id"))
	})
	admin.POST("/agent-skills", gin.WrapF(handler.SaveAdminAgentSkill))
	admin.DELETE("/agent-skills/:id", func(c *gin.Context) {
		handler.DeleteAdminAgentSkill(c.Writer, c.Request, c.Param("id"))
	})

	router.NoRoute(middleware.NotFoundJSON)

	return router
}
