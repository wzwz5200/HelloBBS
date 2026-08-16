package server

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"gorm.io/gorm"

	"bbs/internal/admin"
	"bbs/internal/attachment"
	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/follow"
	"bbs/internal/forum"
	"bbs/internal/message"
	"bbs/internal/middleware"
	"bbs/internal/notification"
	"bbs/internal/points"
	"bbs/internal/poll"
	"bbs/internal/redisx"
	"bbs/internal/resource"
	"bbs/internal/response"
	"bbs/internal/search"
	"bbs/internal/storage"
	"bbs/internal/user"
)

type Dependencies struct {
	DB    *gorm.DB
	RDB   *redis.Client
	Tasks *asynq.Client
}

var metricsHandler = fasthttpadaptor.NewFastHTTPHandler(promhttp.Handler())

func New(cfg *config.Config, deps Dependencies, log *slog.Logger) *fiber.App {
	app := fiber.New(fiber.Config{AppName: "bbs-api"})

	app.Use(requestid.New())
	app.Use(middleware.Recover(log))
	app.Use(middleware.RequestLogger(log))
	app.Use(cors.New(cors.Config{AllowOrigins: splitOrigins(cfg.AllowedOrigins)}))
	app.Use(middleware.Metrics())

	authSvc := auth.NewService(deps.DB, deps.RDB, cfg, deps.Tasks)
	authHandler := auth.NewHandler(authSvc)
	pointsSvc := points.NewService(deps.DB, deps.RDB)
	userSvc := user.NewService(deps.DB, cfg, pointsSvc)
	userHandler := user.NewHandler(userSvc)
	st, err := storage.New(cfg)
	if err != nil {
		log.Error("初始化存储失败", "error", err)
		panic(err)
	}
	attachmentSvc := attachment.NewService(deps.DB, st, cfg)
	pointsHandler := points.NewHandler(pointsSvc)
	pollSvc := poll.NewService(deps.DB)
	resourceSvc := resource.NewService(deps.DB, pointsSvc)
	resourceHandler := resource.NewHandler(resourceSvc)
	attachmentHandler := attachment.NewHandler(attachmentSvc, resourceSvc)
	forumSvc := forum.NewService(forum.NewRepo(deps.DB), attachmentSvc, pointsSvc, pollSvc, resourceSvc)
	pollHandler := forum.NewPollHandler(pollSvc, forumSvc)
	forumHandler := forum.NewHandler(forumSvc)
	notifySvc := notification.NewService(notification.NewRepo(deps.DB), deps.RDB)
	notifyHandler := notification.NewHandler(notifySvc)
	messageSvc := message.NewService(message.NewRepo(deps.DB))
	messageHandler := message.NewHandler(messageSvc)
	followSvc := follow.NewService(follow.NewRepo(deps.DB))
	followHandler := follow.NewHandler(followSvc)
	searchSvc := search.NewService(search.NewRepo(deps.DB), deps.RDB)
	searchHandler := search.NewHandler(searchSvc)
	adminSvc := admin.NewService(admin.NewRepo(deps.DB), forumSvc.CleanupThread)
	adminHandler := admin.NewHandler(adminSvc)

	v1 := app.Group("/api/v1")
	v1.Get("/auth/captcha", func(c fiber.Ctx) error {
		return auth.CaptchaResponse(c, deps.RDB)
	})
	v1.Post("/auth/register", authHandler.Register)
	v1.Post("/auth/login", authHandler.Login)
	v1.Post("/auth/refresh", authHandler.Refresh)
	v1.Post("/auth/logout", authHandler.Logout)
	v1.Post("/auth/verify-email", authHandler.VerifyEmail)
	v1.Post("/auth/forgot-password", authHandler.ForgotPassword)
	v1.Post("/auth/reset-password", authHandler.ResetPassword)
	v1.Post("/auth/change-password", middleware.AuthRequired(cfg.JWTSecret), authHandler.ChangePassword)
	v1.Post("/auth/resend-verification", authHandler.ResendVerification)

	me := v1.Group("/users/me", middleware.AuthRequired(cfg.JWTSecret))
	me.Get("/", userHandler.Me)
	me.Put("/", userHandler.UpdateProfile)
	me.Post("/avatar", userHandler.UploadAvatar)

	v1.Get("/boards", forumHandler.ListBoards)
	v1.Get("/boards/:slug", forumHandler.BoardBySlug)
	v1.Get("/threads", middleware.OptionalAuth(cfg.JWTSecret), forumHandler.ListThreads)
	v1.Post("/threads", middleware.AuthRequired(cfg.JWTSecret), forumHandler.CreateThread)
	v1.Get("/threads/:id", middleware.OptionalAuth(cfg.JWTSecret), forumHandler.ThreadDetail)
	v1.Put("/threads/:id", middleware.AuthRequired(cfg.JWTSecret), forumHandler.UpdateThread)
	v1.Delete("/threads/:id", middleware.AuthRequired(cfg.JWTSecret), forumHandler.DeleteThread)
	v1.Get("/threads/:id/posts", forumHandler.ListPosts)
	v1.Post("/threads/:id/posts", middleware.AuthRequired(cfg.JWTSecret), forumHandler.CreatePost)
	v1.Delete("/posts/:id", middleware.AuthRequired(cfg.JWTSecret), forumHandler.DeletePost)
	v1.Patch("/posts/:id", middleware.AuthRequired(cfg.JWTSecret), forumHandler.UpdatePost)
	v1.Post("/threads/:id/like", middleware.AuthRequired(cfg.JWTSecret), forumHandler.ToggleThreadLike)
	v1.Post("/posts/:id/like", middleware.AuthRequired(cfg.JWTSecret), forumHandler.TogglePostLike)
	v1.Post("/threads/:id/favorite", middleware.AuthRequired(cfg.JWTSecret), forumHandler.ToggleFavorite)
	v1.Get("/users/me/favorites", middleware.AuthRequired(cfg.JWTSecret), forumHandler.MyFavorites)

	admin := v1.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin"))
	admin.Post("/boards", forumHandler.CreateBoard)
	admin.Patch("/boards/:id", forumHandler.UpdateBoard)
	admin.Delete("/boards/:id", forumHandler.DeleteBoard)
	mod := v1.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin", "mod"))
	mod.Post("/threads/:id/sticky", forumHandler.SetThreadSticky)
	mod.Post("/threads/:id/essence", forumHandler.SetThreadEssence)

	authMe := v1.Group("/users/me", middleware.AuthRequired(cfg.JWTSecret))
	authMe.Get("/notifications", notifyHandler.List)
	authMe.Get("/notifications/unread-count", notifyHandler.UnreadCount)
	authMe.Post("/notifications/read-all", notifyHandler.MarkAllRead)
	authMe.Post("/notifications/:id/read", notifyHandler.MarkRead)
	authMe.Delete("/notifications/:id", notifyHandler.Delete)
	authMe.Get("/messages", messageHandler.Conversations)
	authMe.Get("/messages/unread-count", messageHandler.UnreadCount)
	authMe.Post("/messages", messageHandler.Send)
	authMe.Get("/messages/with/:id", messageHandler.Conversation)
	authMe.Post("/messages/:id/read", messageHandler.MarkRead)
	authMe.Delete("/messages/with/:id", messageHandler.DeleteConversation)

	v1.Post("/users/:id/follow", middleware.AuthRequired(cfg.JWTSecret), followHandler.Toggle)
	v1.Get("/users/:id/followers", followHandler.Followers)
	v1.Get("/users/:id/following", followHandler.Following)
	v1.Get("/users/:id", userHandler.PublicProfile)
	v1.Get("/users/:id/threads", forumHandler.UserThreads)
	v1.Get("/users/:id/posts", forumHandler.UserPosts)
	v1.Get("/search", searchHandler.Search)
	v1.Post("/reports", middleware.AuthRequired(cfg.JWTSecret), adminHandler.CreateReport)

	v2 := app.Group("/api/v2")
	v2.Post("/attachments", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.Upload)
	v2.Get("/attachments", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.ListMine)
	v2.Delete("/attachments/:id", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.Delete)
	v2.Get("/attachments/:id/file", middleware.OptionalAuth(cfg.JWTSecret), attachmentHandler.File)
	v2.Post("/users/me/avatar", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.UploadAvatar)
	v2.Post("/threads/:id/unlock", middleware.AuthRequired(cfg.JWTSecret), resourceHandler.Unlock)
	v2.Post("/checkin", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Checkin)
	v2.Get("/checkin/status", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.CheckinStatus)
	v2.Get("/checkin/history", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.CheckinHistory)
	v2.Get("/users/me/points", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Me)
	v2.Get("/users/me/point-transactions", middleware.AuthRequired(cfg.JWTSecret), pointsHandler.Transactions)
	v2.Get("/leaderboard/points", pointsHandler.LeaderboardPoints)
	v2.Get("/leaderboard/checkin", pointsHandler.LeaderboardCheckin)
	v2.Post("/polls", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Create)
	v2.Get("/polls/:id", middleware.OptionalAuth(cfg.JWTSecret), pollHandler.Detail)
	v2.Post("/polls/:id/vote", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Vote)
	v2.Post("/polls/:id/close", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Close)
	v2.Post("/polls/:id/reopen", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Reopen)
	v2.Delete("/polls/:id", middleware.AuthRequired(cfg.JWTSecret), pollHandler.Delete)

	v2Admin := v2.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin"))
	v2Admin.Get("/attachments", attachmentHandler.AdminList)
	v2Admin.Get("/point-rules", pointsHandler.AdminRules)
	v2Admin.Put("/point-rules/:action", pointsHandler.AdminUpdateRule)
	v2Admin.Get("/levels", pointsHandler.AdminLevels)
	v2Admin.Put("/levels/:level", pointsHandler.AdminUpdateLevel)
	v2Admin.Post("/users/:id/points", pointsHandler.AdminAdjust)

	modAdmin := v1.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin", "mod"))
	modAdmin.Get("/reports", adminHandler.ListReports)
	modAdmin.Post("/reports/:id/process", adminHandler.ProcessReport)
	modAdmin.Post("/threads/:id/delete", adminHandler.DeleteThread)
	modAdmin.Post("/posts/:id/delete", adminHandler.DeletePost)
	modAdmin.Post("/threads/:id/move", adminHandler.MoveThread)
	modAdmin.Get("/logs", func(c fiber.Ctx) error {
		items, total, err := adminSvc.ListLogs(context.Background(), fiber.Query[int](c, "page", 1), fiber.Query[int](c, "page_size", 20))
		if err != nil {
			return response.WriteError(c, err)
		}
		return response.OK(c, map[string]any{"items": items, "total": total})
	})

	adminOnly := v1.Group("/admin", middleware.AuthRequired(cfg.JWTSecret), middleware.RequireRole("admin"))
	adminOnly.Post("/users/:id/ban", adminHandler.BanUser)
	adminOnly.Post("/users/:id/unban", adminHandler.UnbanUser)
	adminOnly.Get("/sensitive-words", adminHandler.ListSensitiveWords)
	adminOnly.Post("/sensitive-words", adminHandler.AddSensitiveWord)
	adminOnly.Delete("/sensitive-words/:id", adminHandler.DeleteSensitiveWord)
	adminOnly.Get("/users", adminHandler.ListUsers)
	adminOnly.Get("/threads", adminHandler.ListThreads)
	adminOnly.Get("/posts", adminHandler.ListPosts)
	adminOnly.Get("/boards", adminHandler.ListBoards)
	adminOnly.Get("/stats", adminHandler.Stats)

	app.Get("/uploads/*", static.New(cfg.UploadDir))
	registerDocs(app)

	app.Get("/healthz", func(c fiber.Ctx) error {
		return response.OK(c, map[string]string{"status": "ok"})
	})

	app.Get("/readyz", func(c fiber.Ctx) error {
		if deps.DB == nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库未配置", fiber.StatusServiceUnavailable))
		}
		if err := database.Ping(deps.DB); err != nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库不可用", fiber.StatusServiceUnavailable))
		}
		if deps.RDB == nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 未配置", fiber.StatusServiceUnavailable))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := redisx.Ping(ctx, deps.RDB); err != nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 不可用", fiber.StatusServiceUnavailable))
		}
		return response.OK(c, map[string]string{"status": "ready"})
	})

	app.Get("/metrics", func(c fiber.Ctx) error {
		metricsHandler(c.RequestCtx())
		return nil
	})

	app.Use(func(c fiber.Ctx) error {
		return response.WriteError(c, response.NewError("not_found", "接口不存在", fiber.StatusNotFound))
	})

	return app
}

func splitOrigins(s string) []string {
	if s == "" {
		return []string{"*"}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
