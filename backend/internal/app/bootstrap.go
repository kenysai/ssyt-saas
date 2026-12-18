package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/infra/db"
	"github.com/dgt-saas/backend/internal/infra/redis"
	"github.com/dgt-saas/backend/internal/infra/storage"
	"github.com/dgt-saas/backend/internal/infra/typesafe"
	"github.com/dgt-saas/backend/internal/modules/admin"
	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/asset"
	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/dgt-saas/backend/internal/modules/auditlog"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/modules/invoice"
	"github.com/dgt-saas/backend/internal/modules/organization"
	"github.com/dgt-saas/backend/internal/modules/position_config"
	"github.com/dgt-saas/backend/internal/modules/project"
	"github.com/dgt-saas/backend/internal/modules/recruit"
	"github.com/dgt-saas/backend/internal/modules/report"
	"github.com/dgt-saas/backend/internal/modules/settlement"
	"github.com/dgt-saas/backend/internal/modules/tech_stack_config"
	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/dgt-saas/backend/internal/modules/workplace"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"go.uber.org/zap"
)

type Application struct {
	Router                 *Router
	db                     *db.DB
	redis                  *redis.Redis
	log                    *zap.Logger
	AuthHandler            *auth.Handler
	UserHandler            *auth.UserHandler
	PasskeyHandler         *auth.PasskeyHandler
	AuthMiddleware         *auth.AuthMiddleware
	RBACMiddleware         *auth.RBACMiddleware
	AdminHandler           *admin.Handler
	DeptHandler            *organization.Handler
	EmployeeHandler        *employee.Handler
	ProjectHandler         *project.Handler
	AllocationHandler      *allocation.Handler
	WecomHandler           *wecom.Handler
	PositionConfigHandler  *position_config.Handler
	TechStackConfigHandler *tech_stack_config.Handler
	AssetHandler           *asset.Handler
	InvoiceHandler         *invoice.Handler
	// Audit is nil when AUDIT_ENABLED=false.
	Audit *audit.Recorder
	// RecruitWorker does the queued work of resume intake (analyses, batch files). It is running unless
	// RECRUIT_WORKER_DISABLED; tests call its Drain.
	RecruitWorker *recruit.Worker
	// ReportHandler serves the report routes; the tests clear its cache of recruitment reports between two tests.
	ReportHandler *report.Handler
	// ExamSweeper closes the exams whose time ran out (same switch as the worker); tests call its Sweep.
	ExamSweeper *recruit.ExamSweeper
	// RecruitModels is the cached model list of the AI settings page; tests Reset it between tests.
	RecruitModels *recruit.ModelCatalog
	// TypeSafe is the System One client for judgement-type AI (see .claude/rules/ai.md). No feature calls it yet;
	// a feature checks TypeSafe.Configured() and falls back when it is false.
	TypeSafe *typesafe.Client

	auditStop context.CancelFunc // stops the partition maintainer
	auditDone chan struct{}      // closed when the maintainer has stopped
}

func Bootstrap(cfg *config.Config, log *zap.Logger) (*Application, error) {
	// Initialize database
	database, err := db.New(&cfg.Database)
	if err != nil {
		return nil, err
	}
	log.Info("Database connected")

	// Initialize Redis
	rd, err := redis.New(&cfg.Redis)
	if err != nil {
		log.Warn("Redis connection failed, using fallback memory cache", zap.Error(err))
		// Continue without Redis - will use memory cache for sessions
		rd = &redis.Redis{Client: nil}
	} else {
		log.Info("Redis connected")
	}

	// Initialize WeCom client (if configured)
	var wecomClient *client.Client
	if cfg.WeCom.CorpID != "" && cfg.WeCom.Secret != "" {
		wecomCfg := client.DefaultConfig()
		wecomCfg.CorpID = cfg.WeCom.CorpID
		wecomCfg.AgentID = cfg.WeCom.AgentID
		wecomCfg.Secret = cfg.WeCom.Secret
		if cfg.WeCom.APIBaseURL != "" {
			wecomCfg.APIBaseURL = cfg.WeCom.APIBaseURL
		}

		tokenMgr := client.NewTokenManager(wecomCfg, rd.Client, log)
		wecomClient = client.NewClient(wecomCfg, tokenMgr, log)
		log.Info("WeCom client initialized")
	}

	// The address-book write client. WeCom refuses contact details to the address-book sync secret from a new IP
	// (48009) but lets that secret write, while the application secret above only reads; so the two are separate
	// clients over the same corp. The writer is only built when WECOM_CONTACTS_SECRET is configured.
	var wecomContactClient *client.Client
	if cfg.WeCom.CorpID != "" && cfg.WeCom.ContactSecret != "" {
		contactCfg := client.DefaultConfig()
		contactCfg.CorpID = cfg.WeCom.CorpID
		contactCfg.AgentID = cfg.WeCom.AgentID
		contactCfg.Secret = cfg.WeCom.ContactSecret
		if cfg.WeCom.APIBaseURL != "" {
			contactCfg.APIBaseURL = cfg.WeCom.APIBaseURL
		}
		wecomContactClient = client.NewClient(contactCfg, client.NewTokenManager(contactCfg, rd.Client, log), log)
		log.Info("WeCom address-book write client initialized")
	}

	// Initialize auth module
	jwtMgr := auth.NewJWTManager(cfg.JWT.SecretKey)
	sessionMgr := auth.NewSessionManager(rd.Client, cfg.Auth.SessionIdleTimeout)

	// Initialize user management repository and service
	authRepo := auth.NewRepository(database.Pool)
	authService := auth.NewService(authRepo)

	var wecomAuthService *auth.WeComAuthService
	if wecomClient != nil {
		wecomAuthService = auth.NewWeComAuthService(wecomClient, jwtMgr, sessionMgr, authRepo)
	}

	authHandler := auth.NewHandler(wecomAuthService, jwtMgr, sessionMgr, cfg.WeComOAuthAllowedOrigins())
	authHandler.SetService(authService)
	userHandler := auth.NewUserHandler(authService).
		WithInvitations(auth.NewInvitationService(database.Pool), firstOrigin(cfg.WebAuthn.RPOrigins))
	authMiddleware := auth.NewAuthMiddleware(jwtMgr, sessionMgr)
	authMiddleware.SetIdentityRepository(authRepo)
	rbacMiddleware := auth.NewRBACMiddleware(authRepo)

	// Initialize passkey handler (optional — degrades gracefully if Redis is unavailable)
	var passkeyHandler *auth.PasskeyHandler
	var activationHandler *auth.ActivationHandler
	invitationService := auth.NewInvitationService(database.Pool)
	if rd.Client != nil {
		passkeyRepo := auth.NewPasskeyRepository(database.Pool)
		origins := strings.Split(cfg.WebAuthn.RPOrigins, ",")
		for i := range origins {
			origins[i] = strings.TrimSpace(origins[i])
		}
		pkSvc, err := auth.NewPasskeyService(cfg.WebAuthn.RPID, cfg.WebAuthn.DisplayName, origins, passkeyRepo, authRepo, rd.Client)
		if err != nil {
			log.Warn("Passkey service init failed, passkey routes will be unavailable", zap.Error(err))
		} else {
			passkeyHandler = auth.NewPasskeyHandler(pkSvc, jwtMgr, sessionMgr)
			activationHandler = auth.NewActivationHandler(invitationService, pkSvc, wecomAuthService, authRepo, jwtMgr, sessionMgr)
			log.Info("Passkey service initialized", zap.String("rp_id", cfg.WebAuthn.RPID))
		}
	} else {
		log.Warn("Redis unavailable — passkey routes disabled")
	}

	// Mock login (the mock-dev-token) is development-only; config already forces it
	// off in every other environment.
	if cfg.Auth.EnableMockLogin {
		authMiddleware.SetDevMode(true)
		authMiddleware.SetMockUsers(authRepo)
		authHandler.SetMockLogin(true)
		log.Info("Mock login enabled - mock tokens accepted (development only)")
	}

	// A new install has nobody who could issue an activation link. If there is no
	// administrator who can sign in, make one and print its link once. An install that
	// already has administrators is left alone, so a normal deployment creates nothing.
	provisionFirstAdmin(context.Background(), cfg, log, auth.NewProvisioner(database.Pool, invitationService))

	// Initialize organization module
	deptRepo := organization.NewRepository(database.Pool)
	deptService := organization.NewService(deptRepo)
	deptHandler := organization.NewHandler(deptService)

	// Initialize employee module
	empRepo := employee.NewRepository(database.Pool)
	empService := employee.NewService(empRepo, database.Pool)
	empHandler := employee.NewHandler(empService, rbacMiddleware)

	// Initialize project module
	projectRepo := project.NewRepository(database.Pool)
	projectService := project.NewService(projectRepo)
	projectHandler := project.NewHandler(projectService)

	// Initialize recruit module (candidates, vacancies, project teams)
	recruitRepo := recruit.NewRepository(database.Pool)
	recruitService := recruit.NewService(recruitRepo)
	// Resume intake: uploaded files are kept in the file store, the AI steps use the OpenAI-compatible provider of
	// the environment (AI_*), whose models and prompts the administrator tunes in the recruitment AI settings.
	fileStore, err := storage.New(cfg.Storage.BaseDir)
	if err != nil {
		return nil, fmt.Errorf("resume file store: %w", err)
	}
	aiClient := aiclient.New(cfg.AI.APIKey, cfg.AI.BaseURL, cfg.AI.Model, cfg.AI.Timeout, log)
	if !aiClient.Configured() {
		log.Warn("AI_API_KEY is not set: uploaded resumes are stored as they are and their analysis fails")
	}
	tsClient := typesafe.New(cfg.TypeSafe.APIKey, cfg.TypeSafe.BaseURL, cfg.TypeSafe.Model, cfg.TypeSafe.Timeout, log,
		typesafe.WithMaxRetries(cfg.TypeSafe.MaxRetries))
	if !tsClient.Configured() {
		log.Info("TYPESAFE_API_KEY is not set: TypeSafe judgements are off")
	}
	extractor := resumetext.Default()
	if pdftotext, antiword, pdftoppm := extractor.ToolsAvailable(); !pdftotext || !antiword || !pdftoppm {
		log.Warn("resume converters missing: PDFs fall back to the weaker built-in reader, .doc files are refused, scanned PDFs cannot be read",
			zap.Bool("pdftotext", pdftotext), zap.Bool("antiword", antiword), zap.Bool("pdftoppm", pdftoppm))
	}
	recruitSettings := recruit.NewSettingsStore(database.Pool, cfg.AI.Model, aiClient.Configured())
	recruitAI := recruit.NewAI(aiClient, recruitSettings, cfg.AI.Model, nil, log)
	recruitIntake := recruit.NewIntake(recruitService, recruitAI, fileStore, extractor, log)
	recruitWorker := recruit.NewWorker(recruitIntake, cfg.Recruit.AIWorkers)
	recruitService.SetWake(recruitWorker.Wake)
	// The written exam: the paper and its grading use the same AI provider and settings; TypeSafe only judges in the
	// shadow, when an administrator switches exam_grader_mode on.
	recruitExam := recruit.NewExam(recruitRepo, aiClient, recruitSettings, cfg.AI.Model, tsClient, log)
	examSweeper := recruitExam.Sweeper()
	recruitModels := recruit.NewModelCatalog(aiClient.ListModels, cfg.AI.Model, recruit.ModelCacheTTL)
	recruitHandler := recruit.NewHandler(recruitService).WithIntake(recruitIntake).WithModels(recruitModels).WithExam(recruitExam).WithEmployees(empService)

	// Initialize allocation module
	allocationRepo := allocation.NewRepository(database.Pool)
	allocationService := allocation.NewService(allocationRepo)
	allocationHandler := allocation.NewHandler(allocationService, rbacMiddleware)
	changeLogHandler := assignmentlog.NewHandler(assignmentlog.NewService(assignmentlog.NewRepository(database.Pool)))

	// Initialize report module (read-only reports; allocation numbers come from the allocation service)
	reportRepo := report.NewRepository(database.Pool)
	reportService := report.NewService(reportRepo, allocationService, log)

	exportDir := cfg.Report.ExportDir
	if exportDir == "" {
		exportDir = filepath.Join(os.TempDir(), "dgt-report-exports")
	}
	exportStore := report.NewExportStore(exportDir)
	reportService.SetExportStore(exportStore)
	if n, err := exportStore.Cleanup(report.ExportMaxAge); err != nil {
		log.Warn("report export cleanup failed", zap.Error(err))
	} else if n > 0 {
		log.Info("removed expired report exports", zap.Int("count", n))
	}
	reportHandler := report.NewHandler(reportService, log).WithExport(exportStore)
	// The recruitment reports: the insight generates its text with the same client and model settings as the intake.
	reportHandler.WithRecruit(report.RecruitDeps{Recruit: recruitService, Settings: recruit.NewSettingsStore(database.Pool, cfg.AI.Model, aiClient.Configured()), AI: aiClient, Log: log})

	// Initialize company module
	companyRepo := company.NewRepository(database.Pool)
	companyService := company.NewService(companyRepo)
	companyHandler := company.NewHandler(companyService)

	// Initialize workplace and base city modules
	workplaceHandler := workplace.NewHandler(workplace.NewService(workplace.NewRepository(database.Pool)))
	// The pinyin sort keys are computed in Go: fill in the ones of rows that predate them (migration 000057) or whose
	// key changed with the corrections. A failure only leaves those rows out of order, so the backend still starts.
	sortKeyCtx, cancelSortKeys := context.WithTimeout(context.Background(), 30*time.Second)
	if n, err := workplace.RefreshSortKeys(sortKeyCtx, database.Pool); err != nil {
		log.Error("failed to refresh the workplace sort keys", zap.Error(err))
	} else if n > 0 {
		log.Info("workplace sort keys refreshed", zap.Int("rows", n))
	}
	cancelSortKeys()
	// The province/city dictionary: reference data read by every Base地 picker (migration 000236).
	districtHandler := district.NewHandler(district.NewService(district.NewRepository(database.Pool)))

	// Initialize the settlement module: the rate cards, and the months priced from the allocation module's facts
	settlementHandler := settlement.NewHandler(settlement.NewService(settlement.NewRepository(database.Pool), allocationService))

	// Initialize position_config module
	positionConfigRepo := position_config.NewRepository(database.Pool)
	positionConfigService := position_config.NewService(positionConfigRepo)
	positionConfigHandler := position_config.NewHandler(positionConfigService)

	// Initialize tech_stack_config module
	techStackRepo := tech_stack_config.NewRepository(database.Pool)
	techStackService := tech_stack_config.NewService(techStackRepo)
	techStackHandler := tech_stack_config.NewHandler(techStackService)

	// Initialize WeCom module (if client is available)
	var wecomHandler *wecom.Handler
	var wecomCallbackHandler *wecom.CallbackHandler
	if wecomClient != nil {
		approvalService := wecom.NewApprovalService(wecomClient, database.Pool)
		calendarService := wecom.NewCalendarService(database.Pool)
		notificationService := wecom.NewNotificationService(wecomClient, database.Pool)
		orgSyncService := wecom.NewOrgSyncService(wecomClient, database.Pool)
		pushEcho := wecom.NewPushEcho()
		outboundService := wecom.NewOutboundService(wecomClient, wecomContactClient, database.Pool, pushEcho)
		wecomHandler = wecom.NewHandler(approvalService, calendarService, notificationService, orgSyncService, outboundService)
		log.Info("WeCom module initialized")

		// The public callback is only registered when it can be verified.
		if cfg.WeCom.Token == "" || cfg.WeCom.EncodingAESKey == "" {
			log.Warn("WECOM_TOKEN / WECOM_ENCODING_AES_KEY not set; WeCom callback route disabled")
		} else if callbackCrypto, err := wecom.NewCallbackCrypto(cfg.WeCom.Token, cfg.WeCom.EncodingAESKey, cfg.WeCom.CorpID); err != nil {
			log.Warn("invalid WeCom callback config; WeCom callback route disabled", zap.Error(err))
		} else {
			wecomCallbackHandler = wecom.NewCallbackHandler(callbackCrypto, approvalService, orgSyncService).
				WithReplayGuard(rd.Client).WithPushEcho(pushEcho)
			log.Info("WeCom callback enabled at /api/wecom/callback")
		}
	}

	// Initialize admin module
	adminHandler := admin.NewHandler(database.Pool)

	// Initialize asset module
	assetRepo := asset.NewRepository(database.Pool)
	assetService := asset.NewService(assetRepo)
	assetHandler := asset.NewHandler(assetService)

	// Initialize invoice tool module
	invoiceRepo := invoice.NewRepository(database.Pool)
	invoiceService := invoice.NewService(invoiceRepo)
	invoiceHandler := invoice.NewHandler(invoiceService)

	// Audit trail: recorder (batch writer), partition maintainer and the viewer API. The viewer is always
	// mounted so what was recorded stays readable even when recording is switched off.
	retention, clamped := audit.NormalizeRetention(cfg.Audit.RetentionDays)
	if clamped {
		log.Warn("AUDIT_RETENTION_DAYS is below the minimum and was raised", zap.Int("minimum_days", audit.MinRetentionDays))
	}
	var auditRec *audit.Recorder
	var auditStop context.CancelFunc
	var auditDone chan struct{}
	var auditStats auditlog.StatsProvider
	if !cfg.Audit.Disabled {
		auditRec = audit.NewRecorder(&audit.PoolSink{Pool: database.Pool}, audit.Config{QueueSize: cfg.Audit.QueueSize}, log)
		auditStats = auditRec
		maint := &audit.Maintainer{Pool: database.Pool, Recorder: auditRec, Log: log, RetentionDays: retention, ArchiveDir: cfg.Audit.ArchiveDir}
		var ctx context.Context
		ctx, auditStop = context.WithCancel(context.Background())
		auditDone = make(chan struct{})
		go func() {
			defer close(auditDone)
			maint.Run(ctx)
		}()
		log.Info("Audit trail enabled", zap.Bool("log_reads", !cfg.Audit.SkipReads), zap.Int("retention_days", retention))
	} else {
		log.Warn("Audit trail is switched off (AUDIT_ENABLED=false): nothing is being recorded")
	}
	auditHandler := auditlog.NewHandler(auditlog.NewService(auditlog.NewRepository(database.Pool), auditStats,
		auditlog.Settings{Enabled: !cfg.Audit.Disabled, LogReads: !cfg.Audit.SkipReads, RetentionDays: retention}))

	// Initialize router
	router := NewRouter(cfg, log, rd.Client, authHandler, userHandler, passkeyHandler, activationHandler, authMiddleware, rbacMiddleware, adminHandler, deptHandler, empHandler, projectHandler, allocationHandler, changeLogHandler, wecomHandler, wecomCallbackHandler, positionConfigHandler, techStackHandler, assetHandler, companyHandler, workplaceHandler, districtHandler, settlementHandler, reportHandler, invoiceHandler, recruitHandler,
		auditRec, audit.Options{SkipReads: cfg.Audit.SkipReads}, auditHandler)

	router.Engine.GET("/ready", readiness(database.Pool.Ping, func(ctx context.Context) error { return rd.Client.Ping(ctx).Err() }))

	if cfg.Recruit.WorkerDisabled {
		log.Warn("RECRUIT_WORKER_DISABLED: queued resume analyses and batch files are not being worked on")
	} else {
		recruitWorker.Start()
		examSweeper.Start()
	}

	return &Application{
		Router:                 router,
		db:                     database,
		redis:                  rd,
		log:                    log,
		ReportHandler:          reportHandler,
		AuthHandler:            authHandler,
		UserHandler:            userHandler,
		PasskeyHandler:         passkeyHandler,
		AuthMiddleware:         authMiddleware,
		RBACMiddleware:         rbacMiddleware,
		AdminHandler:           adminHandler,
		DeptHandler:            deptHandler,
		EmployeeHandler:        empHandler,
		ProjectHandler:         projectHandler,
		AllocationHandler:      allocationHandler,
		WecomHandler:           wecomHandler,
		PositionConfigHandler:  positionConfigHandler,
		TechStackConfigHandler: techStackHandler,
		AssetHandler:           assetHandler,
		InvoiceHandler:         invoiceHandler,
		Audit:                  auditRec,
		RecruitWorker:          recruitWorker,
		ExamSweeper:            examSweeper,
		RecruitModels:          recruitModels,
		TypeSafe:               tsClient,
		auditStop:              auditStop,
		auditDone:              auditDone,
	}, nil
}

func (a *Application) Close() error {
	var errs []error

	// The recruitment worker first: the call it is making is cancelled and its claim given back (so another
	// instance takes it at once), which needs the database.
	if a.RecruitWorker != nil {
		a.RecruitWorker.Stop()
	}
	if a.ExamSweeper != nil {
		a.ExamSweeper.Stop()
	}

	// Stop the partition maintainer, then write out every queued audit event. The HTTP server has already been
	// shut down by the caller, so every request that was in flight has queued its event. This must happen
	// before the database pool closes.
	if a.auditStop != nil {
		a.auditStop()
		<-a.auditDone
	}
	if a.Audit != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := a.Audit.Close(ctx); err != nil {
			a.log.Error("audit trail could not be flushed completely", zap.Error(err))
			errs = append(errs, err)
		}
		cancel()
	}

	if a.db != nil {
		if err := a.db.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if a.redis != nil {
		if err := a.redis.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// firstOrigin returns the first entry of a comma-separated origin list: the address
// people use in their browser, which is where activation links point.
func firstOrigin(origins string) string {
	first, _, _ := strings.Cut(origins, ",")
	return strings.TrimSpace(first)
}

// provisionFirstAdmin prints the activation link for the first administrator of an
// install that has none. A failure is logged and does not stop the server: an install
// that cannot do this can still be recovered with the admin-recover command.
func provisionFirstAdmin(ctx context.Context, cfg *config.Config, log *zap.Logger, p *auth.Provisioner) {
	userID, token, created, err := p.EnsureFirstAdmin(ctx, cfg.Auth.InitialAdminUsername)
	if err != nil {
		log.Error("could not prepare the first administrator", zap.Error(err))
		return
	}
	if !created {
		return
	}
	link := "/activate/" + token
	if base := firstOrigin(cfg.WebAuthn.RPOrigins); base != "" {
		link = strings.TrimRight(base, "/") + link
	}
	// Printed once, on purpose: it is the only way to reach an install with no users.
	log.Warn("NO ADMINISTRATOR EXISTS - open this link to create the first administrator's Passkey (valid 72 hours, single use)",
		zap.String("user", userID), zap.String("activation_link", link))
}
