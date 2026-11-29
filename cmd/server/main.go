//go:build server

package main

import (
	"context"
	gymDomain "github.com/cuadra/cuadra-core/src/modules/gyms/domain/gym"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	infraDB "github.com/cuadra/cuadra-core/infraestructure/db"

	gymApp "github.com/cuadra/cuadra-core/src/modules/gyms/app"
	gymRepoPg "github.com/cuadra/cuadra-core/src/modules/gyms/infraestructure/db/repositories"

	memApp "github.com/cuadra/cuadra-core/src/modules/members/app"
	memRepoPg "github.com/cuadra/cuadra-core/src/modules/members/infraestructure/db/repositories"
	memCtrl "github.com/cuadra/cuadra-core/src/modules/members/interfaces/controllers"

	chkApp "github.com/cuadra/cuadra-core/src/modules/checkins/app"
	chkRepoPg "github.com/cuadra/cuadra-core/src/modules/checkins/infraestructure/db/repositories"
	chkCtrl "github.com/cuadra/cuadra-core/src/modules/checkins/interfaces/controllers"

	billingApp "github.com/cuadra/cuadra-core/src/modules/billing/app"
	folioSvc "github.com/cuadra/cuadra-core/src/modules/billing/domain/folio"
	billingRepoPg "github.com/cuadra/cuadra-core/src/modules/billing/infraestructure/db/repositories"
	billingCtrl "github.com/cuadra/cuadra-core/src/modules/billing/interfaces/controllers"

	prodApp "github.com/cuadra/cuadra-core/src/modules/products/app"
	prodRepoPg "github.com/cuadra/cuadra-core/src/modules/products/infraestructure/db/repositories"
	prodCtrl "github.com/cuadra/cuadra-core/src/modules/products/interfaces/controllers"

	expApp "github.com/cuadra/cuadra-core/src/modules/expenses/app"
	expRepoPg "github.com/cuadra/cuadra-core/src/modules/expenses/infraestructure/db/repositories"
	expCtrl "github.com/cuadra/cuadra-core/src/modules/expenses/interfaces/controllers"

	usersApp "github.com/cuadra/cuadra-core/src/modules/users/app"
	usersRepoPg "github.com/cuadra/cuadra-core/src/modules/users/infraestructure/db/repositories"
	usersCtrl "github.com/cuadra/cuadra-core/src/modules/users/interfaces/controllers"

	promoApp "github.com/cuadra/cuadra-core/src/modules/promotions/app"
	promoRepoPg "github.com/cuadra/cuadra-core/src/modules/promotions/infraestructure/db/repositories"
	promoCtrl "github.com/cuadra/cuadra-core/src/modules/promotions/interfaces/controllers"

	notiApp "github.com/cuadra/cuadra-core/src/modules/notifications/app"
	notiDomain "github.com/cuadra/cuadra-core/src/modules/notifications/domain"
	notiRepoPg "github.com/cuadra/cuadra-core/src/modules/notifications/infraestructure/db/repositories"
	notiEmail "github.com/cuadra/cuadra-core/src/modules/notifications/infraestructure/email"
	notiWhatsApp "github.com/cuadra/cuadra-core/src/modules/notifications/infraestructure/whatsapp"
	notiCtrl "github.com/cuadra/cuadra-core/src/modules/notifications/interfaces/controllers"

	subApp "github.com/cuadra/cuadra-core/src/modules/subscriptions/app"
	subDomain "github.com/cuadra/cuadra-core/src/modules/subscriptions/domain"
	subDB "github.com/cuadra/cuadra-core/src/modules/subscriptions/infraestructure/db"
	subPay "github.com/cuadra/cuadra-core/src/modules/subscriptions/infraestructure/payments"
	subCtrl "github.com/cuadra/cuadra-core/src/modules/subscriptions/interfaces/controllers"

	"errors"
	analyticsApp "github.com/cuadra/cuadra-core/src/application/analytics"
	analyticsInfra "github.com/cuadra/cuadra-core/src/application/analytics/infraestructure"
	analyticsCtrl "github.com/cuadra/cuadra-core/src/application/analytics/interfaces"
	releasesApp "github.com/cuadra/cuadra-core/src/application/releases"
	releasesInfra "github.com/cuadra/cuadra-core/src/application/releases/infraestructure"
	releasesCtrl "github.com/cuadra/cuadra-core/src/application/releases/interfaces"
	reportsApp "github.com/cuadra/cuadra-core/src/application/reports"
	reportsInfra "github.com/cuadra/cuadra-core/src/application/reports/infraestructure"
	reportsCtrl "github.com/cuadra/cuadra-core/src/application/reports/interfaces"
	"github.com/cuadra/cuadra-core/src/shared/audit"
	"github.com/cuadra/cuadra-core/src/shared/audit/audithttp"
	"github.com/cuadra/cuadra-core/src/shared/auth"
	bcrypto "github.com/cuadra/cuadra-core/src/shared/biometric/crypto"
	sharedDomain "github.com/cuadra/cuadra-core/src/shared/domain"
	"github.com/cuadra/cuadra-core/src/shared/email"
	"github.com/cuadra/cuadra-core/src/shared/installerbootstrap"
	"github.com/cuadra/cuadra-core/src/shared/logocache"
	"github.com/cuadra/cuadra-core/src/shared/middleware"
	"github.com/cuadra/cuadra-core/src/shared/r2"
	"github.com/cuadra/cuadra-core/src/shared/recovery"
	"github.com/cuadra/cuadra-core/src/shared/runtime"
	"github.com/cuadra/cuadra-core/src/shared/sidecartoken"
	syncShared "github.com/cuadra/cuadra-core/src/shared/sync"
	"github.com/cuadra/cuadra-core/src/shared/tz"
	"os/signal"
	"syscall"
)

// version es la versión del build, estampada al compilar vía
// -ldflags "-X main.version=<tag>" (ver .github/workflows/release.yml y
// scripts/deploy/02-deploy-binary.sh). "dev" es el default para builds
// locales sin estampar. Se expone en GET /health.
var version = "dev"

func main() {
	_ = godotenv.Load()

	logRuntimeMode()
	tz.WarnIfUnavailable()
	guardDevAgainstProd()

	dsn := mustEnv("DATABASE_URL")
	db := infraDB.InitPostgres(dsn)
	defer infraDB.ClosePostgres()

	// Schema changes use cmd/migrate and a separate migration role.
	uow, err := sharedDomain.NewTenantPostgresUnitOfWork(db)
	if err != nil {
		log.Fatalf("tenant isolation: %v", err)
	}

	// ── Repositories ───────────────────────────────────────────────────────
	gymRepo := gymRepoPg.NewGymPostgresRepository()
	transferRepo := gymRepoPg.NewTransferPostgresRepository()
	otpRepo := gymRepoPg.NewTransferOTPPostgresRepository()
	userRepo := usersRepoPg.NewUserPostgresRepository()
	resetRepo := usersRepoPg.NewPasswordResetPostgresRepository()
	emailVerifyRepo := usersRepoPg.NewEmailVerificationPostgresRepository()
	blRepo := usersRepoPg.NewRefreshTokenBlacklistPostgresRepository()
	mtRepo := memRepoPg.NewMembershipTypePostgresRepository()
	memberRepo := memRepoPg.NewMemberPostgresRepository()
	membershipRepo := memRepoPg.NewMembershipPostgresRepository()
	adjustmentRepo := memRepoPg.NewMembershipAdjustmentPostgresRepository()
	paymentRepo := billingRepoPg.NewPaymentPostgresRepository()
	saleRepo := billingRepoPg.NewSalePostgresRepository()
	saleItemRepo := billingRepoPg.NewSaleItemPostgresRepository()
	refundRepo := billingRepoPg.NewRefundPostgresRepository()
	saleCorrectionRepo := billingRepoPg.NewSaleCorrectionPostgresRepository()
	paymentCorrectionRepo := billingRepoPg.NewPaymentCorrectionPostgresRepository()
	cashCloseReader := billingRepoPg.NewCashClosePostgresReader()
	cashCloseEventRepo := billingRepoPg.NewCashCloseEventPostgresRepository()
	cashDrawerRepo := billingRepoPg.NewCashDrawerPostgresRepository()
	productRepo := prodRepoPg.NewProductPostgresRepository()
	stockMovementRepo := prodRepoPg.NewStockMovementPostgresRepository()
	inventoryPurchaseRepo := prodRepoPg.NewInventoryPurchasePostgresRepository()
	inventoryReceiptRepo := prodRepoPg.NewInventoryPurchaseReceiptPostgresRepository()
	expenseRepo := expRepoPg.NewExpensePostgresRepository()
	cashMovementRepo := expRepoPg.NewCashMovementPostgresRepository()
	recurringTemplateRepo := expRepoPg.NewRecurringTemplatePostgresRepository()
	expenseOccurrenceRepo := expRepoPg.NewOccurrencePostgresRepository()
	cashDayLock := expRepoPg.NewCashDayLockPostgres()
	fingerprintRepo := memRepoPg.NewFingerprintPostgresRepository()
	checkinRepo := chkRepoPg.NewCheckinPostgresRepository()
	contactAttemptRepo := memRepoPg.NewContactAttemptPostgresRepository()
	reportsReader := reportsInfra.NewPostgresReader()
	notificationRepo := notiRepoPg.NewNotificationPostgresRepository()
	templateRepo := notiRepoPg.NewTemplateOverridePostgresRepository()
	whatsappEventRepo := notiRepoPg.NewWhatsAppEventPostgresRepository()
	alertConfigRepo := notiRepoPg.NewAlertConfigPostgresRepository()
	expiryReader := notiRepoPg.NewExpiryPostgresReader()

	// ── Shared services ────────────────────────────────────────────────────
	tokens := auth.NewJWTService(mustEnv("JWT_SECRET"))
	recorder := audit.NewPostgresRecorder()
	// emailSender (transactional, used by auth/recovery/transfer/email
	// verification) and notiEmailProvider (notifications BC) share the
	// same configured backend so prod doesn't quietly drop auth mail to
	// stdout while notifications go through Resend.
	emailSender, notiEmailProvider := buildEmailProviders()
	// Recovery registry (ADR-014 pending). MVP routes all recoveries through
	// email; fase 2 swaps this for recovery.TieredRegistry to enable
	// WhatsApp recovery on Plus gyms without touching the use case.
	recoveryChannels := recovery.NewEmailOnlyRegistry(recovery.NewEmailChannel(emailSender))
	trialDays := envInt("TRIAL_DURATION_DAYS", 30)
	baseURL := envOrDefault("PUBLIC_BASE_URL", "https://api.entinta.app")
	// dashboardURL is the public origin of the React dashboard — distinct
	// from baseURL (the API host). The password-reset email links the owner
	// to the dashboard's /auth/reset-password page, not to the API.
	dashboardURL := envOrDefault("DASHBOARD_BASE_URL", "http://localhost:5174")

	// ── Notifications providers (Sesión 7 / ADR-007) ─────────────────────
	whatsappProvider := buildWhatsAppProvider(baseURL)

	// ── Use cases ──────────────────────────────────────────────────────────
	sidecarStore := sidecartoken.NewPostgresStore(db)
	installerStore := installerbootstrap.NewPostgresStore(db)
	sidecarBootstrap := usersApp.NewBootstrapSidecarToken(sidecarStore, uow)
	issueInstaller := usersApp.NewIssueInstallerBootstrap(installerStore)
	redeemInstaller := usersApp.NewRedeemInstallerBootstrap(installerStore, userRepo, gymRepo, uow, tokens, sidecarBootstrap)

	// R2 (Cloudflare object storage). Si las env vars están vacías
	// el cliente queda nil y el endpoint /uploads/presign devuelve
	// 501 — el sidecar lo detecta y reintenta en el próximo tick.
	r2Cfg := r2.Config{
		AccountID: envOrDefault("R2_ACCOUNT_ID", ""),
		AccessKey: envOrDefault("R2_ACCESS_KEY", ""),
		SecretKey: envOrDefault("R2_SECRET_KEY", ""),
		Bucket:    envOrDefault("R2_BUCKET", ""),
		// ADR-009: bucket PÚBLICO separado para las WhatsApp media (banners de
		// bienvenida que Twilio descarga anónimamente). Distinto del Bucket
		// privado de fotos. PublicMediaBaseURL es el dominio público de R2.
		// Las *_ACCESS/SECRET son de un token exclusivo del bucket público
		// (menor privilegio); si quedan vacías, cae a R2_ACCESS_KEY/SECRET_KEY.
		PublicMediaBucket:    envOrDefault("R2_PUBLIC_MEDIA_BUCKET", ""),
		PublicMediaBaseURL:   envOrDefault("R2_PUBLIC_MEDIA_BASE_URL", ""),
		PublicMediaAccessKey: envOrDefault("R2_PUBLIC_MEDIA_ACCESS_KEY", ""),
		PublicMediaSecretKey: envOrDefault("R2_PUBLIC_MEDIA_SECRET_KEY", ""),
	}
	var r2Client *r2.Client
	if r2Cfg.IsConfigured() {
		c, err := r2.NewClient(r2Cfg)
		if err != nil {
			log.Fatalf("init R2: %v", err)
		}
		r2Client = c
	} else {
		log.Printf("R2 not configured (R2_ACCOUNT_ID / R2_ACCESS_KEY / R2_SECRET_KEY / R2_BUCKET) — member photo uploads will queue locally until env vars are set")
	}

	signup := usersApp.NewSignupOwner(userRepo, gymRepo, uow, tokens, recorder, trialDays).
		WithLegalAcceptances(usersRepoPg.NewLegalAcceptancePostgresRepository())
	login := usersApp.NewLogin(userRepo, gymRepo, uow, tokens, recorder)
	logout := usersApp.NewLogout(blRepo, uow, tokens, recorder)
	refreshSession := usersApp.NewRefreshSession(userRepo, blRepo, uow, tokens)
	requestReset := usersApp.NewRequestPasswordReset(userRepo, resetRepo, uow, recoveryChannels, recorder, dashboardURL)
	confirmReset := usersApp.NewConfirmPasswordReset(userRepo, resetRepo, blRepo, uow, recorder)
	requestEmailVerify := usersApp.NewRequestEmailVerification(userRepo, emailVerifyRepo, uow, emailSender, recorder, dashboardURL)
	confirmEmailVerify := usersApp.NewConfirmEmailVerification(userRepo, emailVerifyRepo, uow, recorder)
	// Wire signup → verification email side-effect. Setter, no constructor
	// arg, porque signup se construye en línea 179 ANTES que requestEmailVerify
	// (que necesita emailVerifyRepo + emailSender de unas líneas más arriba).
	// Sin esto, el dueño hace signup pero el primer correo de verificación
	// nunca sale — tenía que pinchar "Reenviar" en el dashboard para
	// recibirlo. Documentado en el comment de RequestEmailVerification.
	signup.WithEmailVerifier(requestEmailVerify)
	updateBasic := gymApp.NewUpdateBasicInfo(gymRepo, uow, recorder)
	updatePay := gymApp.NewUpdatePaymentMethods(gymRepo, uow, recorder)
	completeSetup := gymApp.NewCompleteSetup(gymRepo, uow, recorder)
	updateProfile := gymApp.NewUpdateProfile(gymRepo, uow, recorder)
	// Logo del gym (ticket + dashboard): se publica en el mismo bucket
	// público de R2 que los banners de bienvenida. Sin bucket, la subida
	// responde 503 «no disponible» y el ticket sale sin logo.
	setGymLogo := gymApp.NewSetGymLogo(gymRepo, uow, recorder, nil)
	if r2Client != nil && r2Cfg.IsPublicMediaConfigured() {
		setGymLogo.Publisher = r2LogoPublisher{c: r2Client}
	}
	updateChargeSettings := gymApp.NewUpdateChargeSettings(gymRepo, uow, recorder)
	createOp := usersApp.NewCreateOperator(userRepo, uow, recorder).WithGymRepo(gymRepo)
	updateOp := usersApp.NewUpdateOperator(userRepo, uow, recorder)
	toggleOp := usersApp.NewToggleOperatorActive(userRepo, blRepo, uow, recorder).WithGymRepo(gymRepo)
	resetOp := usersApp.NewResetOperatorPassword(userRepo, blRepo, uow, recorder)
	rotateOpPIN := usersApp.NewRotateOperatorPIN(userRepo, uow, recorder)
	requestTransfer := usersApp.NewRequestTransferOwnership(userRepo, otpRepo, uow, recorder, emailSender)
	confirmTransfer := usersApp.NewConfirmTransferOwnership(userRepo, otpRepo, transferRepo, blRepo, uow, recorder, emailSender)
	createMT := memApp.NewCreateMembershipType(mtRepo, uow, recorder)
	updateMT := memApp.NewUpdateMembershipType(mtRepo, uow, recorder)
	deactivateMT := memApp.NewDeactivateMembershipType(mtRepo, uow, recorder)
	listMT := memApp.NewListMembershipTypes(mtRepo, uow)
	// Folios: el mismo generator que usa billing abajo, anticipado para
	// que CreateMember pueda cobrar el primer pago en la misma tx.
	folios := folioSvc.NewGenerator(paymentRepo)
	createMember := memApp.NewCreateMemberWithBilling(memberRepo, membershipRepo, mtRepo, paymentRepo, folios, uow, recorder).
		WithGyms(gymRepo) // fee config + timezone for the operator-permission checks
	// Promotions wire — declarado más abajo después de memberSvc, pero el
	// CreateMember se puede enchufar después con WithPromotions una vez
	// que applyPromo y memberSvc estén listos (ver línea ~232).
	updateMember := memApp.NewUpdateMember(memberRepo, uow, recorder)
	listMembers := memApp.NewListMembers(memberRepo, uow).WithGyms(gymRepo)
	memberDetail := memApp.NewGetMemberDetail(memberRepo, fingerprintRepo, uow)
	toggleMember := memApp.NewToggleMemberStatus(memberRepo, uow, recorder)
	lockExpiry := memApp.NewLockMembershipExpiry(membershipRepo, adjustmentRepo, uow, recorder)
	assignNumber := memApp.NewAssignMemberNumber(memberRepo, uow, recorder)
	// ADR-010: la longitud del número de socio (y su bump al ~50%) vive en el
	// config del gym; este seam la lee/crece dentro de la tx del alta/asignación.
	memberNumberCfg := gymApp.NewMemberNumberConfig(gymRepo)
	createMember.WithMemberNumberDigits(memberNumberCfg)
	assignNumber.WithDigitsStore(memberNumberCfg)
	importCSV := memApp.NewImportMembersFromCSV(memberRepo, membershipRepo, mtRepo, uow, recorder)
	memberSvc := memApp.NewMemberService(memberRepo, membershipRepo, mtRepo).
		WithFingerprints(fingerprintRepo).
		WithAdjustments(adjustmentRepo)

	// ── Promotions (Standard) ─────────────────────────────────────────────
	promotionRepo := promoRepoPg.NewPromotionPostgresRepository()
	appliedPromoRepo := promoRepoPg.NewAppliedPromotionPostgresRepository()
	createPromo := promoApp.NewCreatePromotion(promotionRepo, uow, recorder)
	updatePromo := promoApp.NewUpdatePromotion(promotionRepo, uow, recorder)
	deactivatePromo := promoApp.NewDeactivatePromotion(promotionRepo, uow, recorder)
	reactivatePromo := promoApp.NewReactivatePromotion(promotionRepo, uow, recorder)
	listPromos := promoApp.NewListPromotions(promotionRepo, uow).WithGyms(gymRepo)
	getPromoByCode := promoApp.NewGetPromotionByCode(promotionRepo, appliedPromoRepo, uow).WithGyms(gymRepo)
	applyPromo := promoApp.NewApplyPromotion(promotionRepo, appliedPromoRepo)
	listAppliedByMonth := promoApp.NewListAppliedByMonth(appliedPromoRepo, uow).WithGyms(gymRepo)
	// Engancha el flujo de primer pago a promociones: el alta de socio
	// con ChargeFirstPayment puede aplicar una promo en la misma tx.
	createMember.WithPromotions(applyPromo, memberSvc)

	// ── Biometric (UC-028, UC-029, UC-032) ────────────────────────────────
	// Cloud uses an in-memory GMK provider seeded from the GYM_DEMO_GMK_SEED
	// env var when present — production cloud doesn't decrypt templates
	// (kiosko keeps them encrypted), so the provider is mostly here for
	// integration tests / dashboard read-only flows.
	gmkProvider := bcrypto.NewInMemoryGMKProvider()
	registerFingerprint := memApp.NewRegisterFingerprint(memberRepo, fingerprintRepo, gmkProvider, uow, recorder)
	deleteFingerprint := memApp.NewDeleteFingerprint(memberRepo, fingerprintRepo, uow, recorder)
	checkinManual := chkApp.NewCheckinManual(memberSvc, checkinRepo, uow, recorder).WithGyms(gymRepo)
	checkinNumber := chkApp.NewCheckinByNumber(memberSvc, memberRepo, checkinRepo, uow, recorder, nil).WithGyms(gymRepo)
	checkinOverride := chkApp.NewOverrideCheckin(memberSvc, checkinRepo, uow, recorder).WithGyms(gymRepo)

	// ── Notifications (Sesión 7) ──────────────────────────────────────────
	enqueueReceipt := notiApp.NewEnqueueReceipt(notificationRepo, gymRepo, memberRepo, templateRepo, uow)
	enqueueWelcomePin := notiApp.NewEnqueueWelcomePin(notificationRepo, gymRepo, memberRepo)
	// Wire la seam de welcome-PIN en los use cases de members que asignan
	// PIN. La notifications BC implementa el contrato; members lo usa sin
	// importar el paquete de notificaciones.
	createMember.WithWelcomeNotifier(enqueueWelcomePin)
	createMember.WithReceiptNotifier(notiApp.NewFirstPaymentReceiptNotifier(enqueueReceipt))
	assignNumber.WithWelcomeNotifier(enqueueWelcomePin)
	// Mismo patrón para el alta/rotación de operadores: el PIN viaja por
	// WhatsApp al número del operador. Skip silencioso cuando el gym no
	// tiene WhatsApp conectado — el owner ve el PIN en el response.
	enqueueOperatorWelcomePIN := notiApp.NewEnqueueOperatorWelcomePIN(notificationRepo, gymRepo, userRepo)
	createOp.WithWelcomePINNotifier(enqueueOperatorWelcomePIN)
	rotateOpPIN.WithWelcomePINNotifier(enqueueOperatorWelcomePIN)
	// ADR-010: banner "tu sistema ya está vivo" al dueño en el primer link del
	// primer dispositivo. redeemInstaller se construyó arriba; lo enchufamos
	// acá una vez que notificationRepo está listo.
	enqueueOwnerWelcome := notiApp.NewEnqueueOwnerWelcome(notificationRepo, gymRepo, userRepo)
	redeemInstaller.WithOwnerWelcome(enqueueOwnerWelcome)
	enqueueExpiry := notiApp.NewEnqueueExpiryReminder(notificationRepo, expiryReader, uow)
	enqueueOwnerAlert := notiApp.NewEnqueueOwnerAlert(notificationRepo, gymRepo, userRepo, alertConfigRepo, uow)
	optOutRepo := notiRepoPg.NewOptOutPostgresRepository()
	dispatchNoti := notiApp.NewDispatchNotification(notificationRepo, templateRepo, gymRepo, whatsappProvider, notiEmailProvider, uow)
	// Opt-out de marketing: el dispatcher omite broadcasts a quien dijo STOP.
	dispatchNoti.OptOut = optOutRepo
	heldNotifications := notiApp.NewHeldNotifications(notificationRepo, notificationRepo, templateRepo, optOutRepo, uow, recorder)
	heldNotifications.Gyms = gymRepo
	// Opt-in pending acceptance of the retention policy; never hard-delete.
	if os.Getenv("TINTA_HELD_RETENTION_DAYS") == "90" {
		heldNotifications.RetentionDays = 90
	}
	dispatchNoti.Held = heldNotifications
	// ADR-009: media welcome banners (PIN horneado en imagen). El renderer es
	// puro; el uploader necesita R2 + el bucket público configurado.
	dispatchNoti.Banner = welcomeBannerRenderer{}
	if r2Client != nil && r2Cfg.IsPublicMediaConfigured() {
		dispatchNoti.Media = r2PublicUploader{c: r2Client}
	} else {
		log.Printf("[notifications] R2 public media no configurado (R2_PUBLIC_MEDIA_BUCKET / R2_PUBLIC_MEDIA_BASE_URL) — los templates de bienvenida con banner fallarán hasta configurarlo")
	}
	connectWhatsApp := notiApp.NewConnectWhatsApp(gymRepo, whatsappProvider, uow, recorder)
	disconnectWhatsApp := notiApp.NewDisconnectWhatsApp(gymRepo, uow, recorder)
	whatsappStatus := notiApp.NewGetWhatsAppStatus(gymRepo, notificationRepo, uow)
	listTemplates := notiApp.NewListTemplates(templateRepo, uow)
	updateTemplate := notiApp.NewUpdateTemplate(templateRepo, uow, recorder)
	listOwnerAlerts := notiApp.NewListOwnerAlerts(alertConfigRepo, templateRepo, uow)
	updateOwnerAlert := notiApp.NewUpdateOwnerAlert(alertConfigRepo, templateRepo, uow, recorder)
	// Gate de personalización de copy: el TEXTO sólo se edita cuando el gym
	// envía desde su PROPIO número (UsesOwnWhatsAppNumber = Plus + UC-037
	// conectado). Si sale por el número maestro de Tinta —Standard, trial, o
	// Plus que aún no conecta— lo que llega es la plantilla aprobada por Meta
	// (Twilio Content SID), así que editar el body no cambia el mensaje: el use
	// case lo fuerza al default y sólo respeta el switch on/off. Fail-open en
	// error de lookup (mismo criterio que RequirePlusPlan).
	canEditTemplateBody := func(ctx context.Context, gymID uuid.UUID) bool {
		tx, err := uow.Query(ctx)
		defer sharedDomain.CloseQuery(tx)
		if err != nil {
			return true
		}
		g, err := gymRepo.GetByID(tx, gymID)
		if err != nil || g == nil {
			return true
		}
		return g.UsesOwnWhatsAppNumber()
	}
	updateTemplate.CanEditBody = canEditTemplateBody
	updateOwnerAlert.CanEditBody = canEditTemplateBody
	broadcast := notiApp.NewBroadcast(notificationRepo, memberRepo, gymRepo, audit.NewPostgresReader(), uow, recorder)
	listNotifications := notiApp.NewListNotifications(notificationRepo, uow)
	retryNotification := notiApp.NewRetryNotification(notificationRepo, uow, recorder)
	processWebhook := notiApp.NewProcessWebhook(notificationRepo, whatsappEventRepo, uow)
	// Inbound STOP/BAJA → registra el opt-out (mismo repo que consulta el dispatcher).
	processWebhook.OptOut = optOutRepo
	billingSubscriber := notiApp.NewBillingEventSubscriber(enqueueReceipt)

	// ── Billing (Sesión 3) ────────────────────────────────────────────────
	// `folios` se construyó arriba (lo reusa createMember). Mismo generator.
	registerPayment := billingApp.NewRegisterMembershipPayment(paymentRepo, folios, memberSvc, memberRepo, uow, recorder, billingSubscriber).
		WithPromotions(applyPromo).
		WithWelcomeNotifier(enqueueWelcomePin).
		WithGyms(gymRepo)
	// UC-048 — cambio de plan a mitad de ciclo (upgrade/lateral, prorrateado).
	changePlan := billingApp.NewChangeMembershipPlan(paymentRepo, folios, memberSvc, memberRepo, uow, recorder, billingSubscriber).
		WithGyms(gymRepo)
	settlePayment := billingApp.NewSettlePendingBalance(paymentRepo, folios, uow, recorder).WithGyms(gymRepo)
	receiptPayment := billingApp.NewGenerateReceipt(paymentRepo, gymRepo, memberRepo, uow).
		WithMemberships(membershipRepo).
		WithUsers(userRepo).
		// Logo del gym para el ticket/PDF. Sidecar: copia en disco para que
		// el ticket lleve logo sin internet. Cloud: sólo memoria.
		WithLogos(logocache.New(""))
	// El dispatcher genera el PDF del comprobante (reusa GenerateReceipt),
	// lo sube a R2 y mete la URL en el template de recibo ({receipt_url}).
	dispatchNoti.Receipt = receiptPDFRenderer{gen: receiptPayment}
	sendReceipt := billingApp.NewSendReceipt(paymentRepo, uow).WithPublisher(billingSubscriber).WithResender(billingSubscriber)
	listMemberPayments := billingApp.NewListMemberPayments(paymentRepo, memberRepo, uow).WithSales(saleItemRepo)
	listGymPayments := billingApp.NewListGymPayments(paymentRepo, memberRepo, uow).WithGyms(gymRepo).WithSales(saleItemRepo)
	refundPayment := billingApp.NewRefundPayment(paymentRepo, folios, memberSvc, uow, recorder).
		WithGyms(gymRepo).
		WithRefunds(refundRepo)
	registerOtherIncome := billingApp.NewRegisterOtherIncome(paymentRepo, folios, uow, recorder).WithGyms(gymRepo)

	// ── Products + Billing pt.2 (Sesión 4) ────────────────────────────────
	productSvc := prodApp.NewProductService(productRepo, stockMovementRepo)
	refundPayment.WithSaleDetails(saleRepo, saleItemRepo, productSvc)
	createProduct := prodApp.NewCreateProduct(productRepo, stockMovementRepo, uow, recorder)
	updateProduct := prodApp.NewUpdateProduct(productRepo, uow, recorder)
	deactivateProduct := prodApp.NewDeactivateProduct(productRepo, uow, recorder)
	reactivateProduct := prodApp.NewReactivateProduct(productRepo, uow, recorder)
	listProducts := prodApp.NewListProducts(productRepo, uow)
	inventoryPurchaseCash := expApp.NewInventoryPurchaseCashService(cashMovementRepo).WithAudit(recorder)
	adjustStock := prodApp.NewAdjustStock(productRepo, stockMovementRepo, uow, recorder).
		WithPurchases(inventoryPurchaseRepo, inventoryPurchaseCash).
		WithGyms(gymRepo)
	listInventoryPurchases := prodApp.NewListInventoryPurchases(inventoryPurchaseRepo, productRepo, inventoryPurchaseCash, uow).WithReceipts(inventoryReceiptRepo).WithGyms(gymRepo)
	payInventoryPurchase := prodApp.NewPayInventoryPurchase(inventoryPurchaseRepo, productRepo, inventoryPurchaseCash, uow, recorder).WithGyms(gymRepo).WithReceipts(inventoryReceiptRepo)
	reopenInventoryPurchase := prodApp.NewReopenInventoryPurchase(inventoryPurchaseRepo, productRepo, inventoryPurchaseCash, uow, recorder).WithReceipts(inventoryReceiptRepo)
	correctInventoryPurchase := prodApp.NewCorrectInventoryPurchase(inventoryPurchaseRepo, productRepo, stockMovementRepo, uow, recorder).WithCash(inventoryPurchaseCash)
	// Expenses (gastos generales del gym) — CRUD + listado con filtros.
	expensePolicy := expApp.OperationalPolicy{DayLock: cashDayLock, Gyms: gymRepo}
	createExpense := expApp.NewCreateExpense(expenseRepo, uow, recorder).WithOperational(cashMovementRepo, expensePolicy)
	updateExpense := expApp.NewUpdateExpense(expenseRepo, uow, recorder).WithOccurrences(expenseOccurrenceRepo).WithOperational(cashMovementRepo, expensePolicy)
	deleteExpense := expApp.NewDeleteExpense(expenseRepo, uow, recorder).WithOperational(cashMovementRepo, expensePolicy).WithOccurrences(expenseOccurrenceRepo)
	listExpenses := expApp.NewListExpenses(expenseRepo, uow)
	getExpense := expApp.NewGetExpense(expenseRepo, uow)
	createCashMovement := expApp.NewCreateCashMovement(cashMovementRepo, uow, recorder, expensePolicy).WithExpenses(expenseRepo)
	updateCashMovement := expApp.NewUpdateCashMovement(cashMovementRepo, uow, recorder, expensePolicy)
	deleteCashMovement := expApp.NewDeleteCashMovement(cashMovementRepo, uow, recorder, expensePolicy)
	listCashMovements := expApp.NewListCashMovementsByDate(cashMovementRepo, uow)
	classifyCashMovement := expApp.NewClassifyCashMovement(cashMovementRepo, expenseRepo, uow, recorder, expensePolicy)
	unclassifyCashMovement := expApp.NewUnclassifyCashMovement(cashMovementRepo, uow, recorder).WithExpenses(expenseRepo).WithOccurrences(expenseOccurrenceRepo)
	createExpenseTemplate := expApp.NewCreateRecurringExpenseTemplate(recurringTemplateRepo, uow, recorder)
	updateExpenseTemplate := expApp.NewUpdateRecurringExpenseTemplate(recurringTemplateRepo, expenseOccurrenceRepo, uow, recorder, expensePolicy)
	setExpenseTemplateActive := expApp.NewDeactivateRecurringExpenseTemplate(recurringTemplateRepo, uow, recorder).WithOperationalPolicy(expensePolicy)
	listExpenseTemplates := expApp.NewListRecurringExpenseTemplates(recurringTemplateRepo, uow)
	materializeExpenseOccurrences := expApp.NewMaterializeExpenseOccurrences(recurringTemplateRepo, expenseOccurrenceRepo, uow, recorder)
	listExpenseOccurrences := expApp.NewListExpenseOccurrences(expenseOccurrenceRepo, uow).WithDetails(recurringTemplateRepo, expenseRepo)
	payExpenseOccurrence := expApp.NewMarkExpenseOccurrencePaid(expenseOccurrenceRepo, expenseRepo, cashMovementRepo, uow, recorder, expensePolicy)
	skipExpenseOccurrence := expApp.NewSkipExpenseOccurrence(expenseOccurrenceRepo, uow, recorder)
	reopenExpenseOccurrence := expApp.NewReopenExpenseOccurrence(expenseOccurrenceRepo, expenseRepo, cashMovementRepo, uow, recorder)
	registerSale := billingApp.NewRegisterSale(paymentRepo, saleRepo, saleItemRepo, folios, productSvc, memberRepo, uow, recorder, billingSubscriber).
		WithPromotions(applyPromo).
		WithGyms(gymRepo)
	refundSale := billingApp.NewRefundSale(saleRepo, refundPayment, uow)
	cashClose := reportsApp.NewCashClose(cashCloseReader, cashCloseEventRepo, uow, recorder).
		WithExpenses(expenseRepo).
		WithCashMovements(cashMovementRepo).
		WithCashDrawers(cashDrawerRepo).
		WithUsers(userRepo).
		WithSubscriber(notiApp.NewCashCloseAlertSubscriber(enqueueOwnerAlert)).
		WithGyms(gymRepo)
	updateExpense.WithCashSessionMarker(cashClose)
	deleteExpense.WithCashSessionMarker(cashClose)
	updateCashMovement.WithCashSessionMarker(cashClose)
	deleteCashMovement.WithCashSessionMarker(cashClose)
	voidCashMovement := expApp.NewVoidOwnCashMovement(cashMovementRepo, expenseRepo, cashClose, uow, recorder)
	reopenExpenseOccurrence.WithCashSessionMarker(cashClose)
	correctSale := billingApp.NewCorrectSale(saleRepo, saleItemRepo, paymentRepo, saleCorrectionRepo,
		refundRepo, productSvc, folios, cashClose, uow, recorder).WithGyms(gymRepo)
	correctPayment := billingApp.NewCorrectPayment(paymentRepo, paymentCorrectionRepo, cashClose, uow, recorder).WithGyms(gymRepo)
	cashDrawers := billingApp.NewCashDrawers(cashDrawerRepo, uow, recorder)
	registerPayment.WithCashDrawers(cashDrawers)
	changePlan.WithCashDrawers(cashDrawers)
	settlePayment.WithCashDrawers(cashDrawers)
	registerSale.WithCashDrawers(cashDrawers)
	registerOtherIncome.WithCashDrawers(cashDrawers)
	refundPayment.WithCashDrawers(cashDrawers)
	correctSale.WithCashDrawers(cashDrawers)
	correctPayment.WithCashDrawers(cashDrawers)
	createExpense.WithCashDrawerValidator(cashDrawers)
	updateExpense.WithCashDrawerValidator(cashDrawers)
	createCashMovement.WithCashDrawerValidator(cashDrawers)
	updateCashMovement.WithCashDrawerValidator(cashDrawers)
	payExpenseOccurrence.WithCashDrawerValidator(cashDrawers)
	inventoryPurchaseCash.WithCashDrawerValidator(cashDrawers)
	inventoryPurchaseCash.WithCashSessionMarker(cashClose)

	// ── Reports application layer (Sesión 6) ─────────────────────────────
	dashboard := reportsApp.NewDashboard(reportsReader, uow, 60*time.Second).WithGyms(gymRepo)
	attentionRequired := reportsApp.NewAttentionRequired(reportsReader, uow).WithGyms(gymRepo)
	rangeReport := reportsApp.NewRangeReport(reportsReader, uow).WithGyms(gymRepo)
	exportReport := reportsApp.NewExportReport(reportsReader, gymRepo, uow, attentionRequired, rangeReport).WithCashClose(cashClose)
	genderReport := reportsApp.NewGenderReport(reportsReader, uow).WithGyms(gymRepo)
	markContacted := memApp.NewMarkContacted(memberRepo, contactAttemptRepo, uow, recorder)
	markLost := memApp.NewMarkLost(memberRepo, uow, recorder).WithGyms(gymRepo)
	// PIN use cases for cloud-side POST/DELETE /auth/me/pin. The dashboard
	// uses these when the owner sets their reception PIN before installing
	// the desktop; the value then projects down to every paired sidecar.
	assignSelfPIN := usersApp.NewAssignSelfPIN(userRepo, uow, recorder)
	clearSelfPIN := usersApp.NewClearSelfPIN(userRepo, uow, recorder)

	// ── Controllers ────────────────────────────────────────────────────────
	authCtrl := usersCtrl.NewAuthController(usersCtrl.AuthController{
		Signup:             signup,
		Login:              login,
		Logout:             logout,
		Refresh:            refreshSession,
		RequestReset:       requestReset,
		ConfirmReset:       confirmReset,
		RequestEmailVerify: requestEmailVerify,
		ConfirmEmailVerify: confirmEmailVerify,
		UpdateBasicInfo:    updateBasic,
		UpdatePayMethods:   updatePay,
		CompleteSetup:      completeSetup,
		UpdateProfile:      updateProfile,
		SetLogo:            setGymLogo,
		UpdateChargeSet:    updateChargeSettings,
		CreateOperator:     createOp,
		UpdateOperator:     updateOp,
		ToggleActive:       toggleOp,
		ResetOpPassword:    resetOp,
		RotateOperatorPIN:  rotateOpPIN,
		RequestTransfer:    requestTransfer,
		ConfirmTransfer:    confirmTransfer,
		AssignSelfPIN:      assignSelfPIN,
		ClearSelfPIN:       clearSelfPIN,
		Tokens:             tokens,
		// El dashboard cloud es del dueño: operadores no se loguean aquí
		// (plan Reports-improve, transversal §1). El sidecar NO activa este
		// flag — recepción vive del login de operadores.
		OwnerOnlyLogin:     true,
		Gyms:               gymRepo,
		Users:              userRepo,
		MembershipTypes:    mtRepo,
		UoW:                uow,
		UploadsDir:         envOrDefault("UPLOADS_DIR", "./tmp/uploads"),
		SidecarBootstrap:   sidecarBootstrap,
		InstallerBootstrap: issueInstaller,
		RedeemInstaller:    redeemInstaller,
		SidecarTokens:      sidecarStore,
		R2:                 r2Client,
	})
	// PlanGate corre después de AuthMiddleware en módulos / rutas Plus. Lee
	// el SKU del gym desde el repo local; trial/plus_* pasan, Standard cae
	// con 402. Sin el gate, todas las features Plus quedan abiertas.
	featureGate := func(feature gymDomain.Feature) gin.HandlerFunc {
		return middleware.RequireFeature(gymRepo, uow, feature)
	}

	mtCtrl := memCtrl.NewMembershipTypeController(createMT, updateMT, deactivateMT, listMT, tokens)
	promotionsCtrl := promoCtrl.NewPromotionController(createPromo, updatePromo, deactivatePromo, reactivatePromo, listPromos, getPromoByCode, listAppliedByMonth, tokens)
	memberCtrl := memCtrl.NewMemberController(createMember, updateMember, listMembers, memberDetail, toggleMember, lockExpiry, assignNumber, tokens).
		WithImportCSV(importCSV)
	fingerprintCtrl := memCtrl.NewFingerprintController(registerFingerprint, deleteFingerprint, tokens)
	paymentCtrl := billingCtrl.NewPaymentController(registerPayment, settlePayment, receiptPayment, sendReceipt, listMemberPayments, listGymPayments, refundPayment, registerSale, refundSale, cashClose, tokens).WithOtherIncome(registerOtherIncome).WithSaleCorrections(correctSale).WithPaymentCorrections(correctPayment).WithPlanChange(changePlan)
	cashDrawerCtrl := billingCtrl.NewCashDrawerController(cashDrawers, tokens)
	productCtrl := prodCtrl.NewProductController(createProduct, updateProduct, deactivateProduct, reactivateProduct, listProducts, adjustStock, tokens).
		WithInventoryPurchases(listInventoryPurchases, payInventoryPurchase, reopenInventoryPurchase).
		WithInventoryPurchaseCorrections(correctInventoryPurchase).
		WithPurchaseRegistration(prodApp.NewRegisterInventoryPurchase(inventoryPurchaseRepo, inventoryReceiptRepo, productRepo, gymRepo, adjustStock.PurchaseCash, uow, recorder, "cloud")).
		WithLegacyPurchaseCosts(prodApp.NewListMissingPurchaseCosts(inventoryPurchaseRepo, gymRepo, uow), prodApp.NewCompleteLegacyPurchaseCost(inventoryPurchaseRepo, inventoryPurchaseRepo, uow, recorder)).
		WithRemotePurchases(prodApp.NewCreateRemoteInventoryPurchase(inventoryPurchaseRepo, productRepo, gymRepo, uow, recorder).WithReceipts(inventoryReceiptRepo), nil)
	expenseController := expCtrl.NewExpenseController(createExpense, updateExpense, deleteExpense, listExpenses, tokens).
		WithPlusOperations(getExpense, createCashMovement, updateCashMovement, deleteCashMovement, listCashMovements, classifyCashMovement, createExpenseTemplate, updateExpenseTemplate, setExpenseTemplateActive, listExpenseTemplates, materializeExpenseOccurrences, listExpenseOccurrences, payExpenseOccurrence, skipExpenseOccurrence).
		WithCorrectionOperations(unclassifyCashMovement, reopenExpenseOccurrence).
		WithVoidOperation(voidCashMovement)
	expenseController.PlanGate = featureGate(gymDomain.FeatureRecurringExpenses)
	// Cloud has no biometric reader — fingerprint flows live on the sidecar.
	checkinCtrl := chkCtrl.NewCheckinController(checkinManual, checkinNumber, checkinOverride, checkinRepo, uow, nil, tokens).WithGyms(gymRepo)
	reportsController := reportsCtrl.NewReportsController(dashboard, attentionRequired, rangeReport, exportReport, markContacted, markLost, tokens).
		WithGenderReport(genderReport).
		WithPaidExpenses(reportsApp.NewPaidExpenses(reportsReader, uow, gymRepo))
	reportsController.PlanGate = featureGate(gymDomain.FeatureReportExports)
	// Analytics Plus (plan Reports-improve fase 3) — SOLO cloud: la pestaña
	// Análisis vive en el dashboard, el sidecar no registra estas rutas y
	// no existe reader SQLite.
	analyticsOverview := analyticsApp.NewOverview(analyticsInfra.NewPostgresReader(), uow).WithGyms(gymRepo)
	analyticsController := analyticsCtrl.NewAnalyticsController(analyticsOverview, tokens)
	analyticsController.PlanGate = featureGate(gymDomain.FeatureAnalytics)
	notificationsCtrl := notiCtrl.NewController(connectWhatsApp, disconnectWhatsApp, whatsappStatus, listTemplates, updateTemplate, broadcast, listNotifications, retryNotification, listOwnerAlerts, updateOwnerAlert, whatsappProvider, tokens)
	notificationsCtrl.MemberHistory = notiApp.NewListMemberNotifications(notificationRepo, uow)
	notificationsCtrl.PlanGate = featureGate(gymDomain.FeatureOwnWhatsApp)
	// El ceremony de UC-037 acepta sk_live_* además de JWT owner: el desktop
	// conecta WhatsApp a través del WhatsAppSidecarProxy del sidecar, cuyos
	// JWTs de operador están firmados con el secret local y no validan aquí.
	notificationsCtrl.SidecarTokens = sidecarStore
	notificationsCtrl.Held = heldNotifications
	notificationsCtrl.HeldGate = featureGate(gymDomain.FeatureHeldMessages)

	// ── Subscriptions (Fase 1: cobranza al dueño) ─────────────────────────
	subEventRepo := subDB.NewEventPostgresRepository()
	oxxoRenewalReader := subDB.NewOXXORenewalPostgresReader()
	recordSubEvent := subApp.NewRecordEvent(subEventRepo, gymRepo, uow, recorder)
	launchRepo := subDB.NewLaunchPostgresRepository()
	launchOfferSetting := os.Getenv("TINTA_LAUNCH_OFFER_ENABLED")
	launchOfferEnabled := launchOfferSetting == "" || launchOfferSetting == "true"
	if launchOfferEnabled {
		recordSubEvent.Launch = launchRepo
	}
	getSubscription := subApp.NewGetSubscription(subEventRepo, gymRepo, uow)
	if launchOfferEnabled {
		getSubscription.Launch = launchRepo
	}
	subVerifier := subCtrl.NewWebhookVerifier(
		envOrDefault("STRIPE_WEBHOOK_SECRET", ""),
		envOrDefault("MERCADOPAGO_WEBHOOK_SECRET", ""),
		os.Getenv("ENVIRONMENT") == "production",
	)
	subGateways := buildSubscriptionGateways()
	// Stripe nos redirige al success/cancel URL al cerrar Checkout, así que
	// estas URLs son del DASHBOARD (no del API). El path es /settings/subscription
	// — donde vive SubscriptionPage, que lee ?status=success|cancelled para
	// pintar el toast post-checkout. Antes hardcodeaba baseURL (API host) +
	// /settings/billing (ruta inexistente en el router), dando 404 al volver
	// del Checkout.
	billingSuccessURL := envOrDefault("BILLING_SUCCESS_URL", dashboardURL+"/settings/subscription?status=success")
	billingCancelURL := envOrDefault("BILLING_CANCEL_URL", dashboardURL+"/settings/subscription?status=cancelled")
	startCheckout := subApp.NewStartCheckout(subGateways, gymRepo, subEventRepo, userRepo, uow, billingSuccessURL, billingCancelURL)
	if launchOfferEnabled {
		startCheckout.Launch = launchRepo
	}
	// Billing portal: sólo Stripe lo expone. Si MP es el único gateway
	// configurado (MP_ACCESS_TOKEN set + STRIPE_SECRET_KEY ausente), el
	// portal sigue siendo nil y el endpoint devuelve 503. Aceptable en
	// MVP — MP no tiene equivalente al Customer Portal hosted.
	var billingPortalGateway subDomain.BillingPortalGateway
	if g, ok := subGateways[subDomain.ProviderStripe].(subDomain.BillingPortalGateway); ok {
		billingPortalGateway = g
	}
	billingPortalReturnURL := envOrDefault("BILLING_PORTAL_RETURN_URL", dashboardURL+"/settings/subscription")
	startBillingPortal := subApp.NewStartBillingPortal(billingPortalGateway, gymRepo, uow, billingPortalReturnURL)
	subscriptionsCtrl := subCtrl.NewSubscriptionController(recordSubEvent, getSubscription, startCheckout, startBillingPortal, subVerifier, tokens)
	if mpEvents := subPay.NewMercadoPagoEvents(os.Getenv("MP_ACCESS_TOKEN")); mpEvents != nil {
		subscriptionsCtrl.MPEvents = mpEvents
	}
	twilioWebhookURL := envOrDefault("TWILIO_WEBHOOK_URL", baseURL+"/api/v1/webhooks/twilio")
	notiWebhookCtrl := notiCtrl.NewWebhookController(processWebhook, envOrDefault("TWILIO_AUTH_TOKEN", ""), twilioWebhookURL)

	// ── Gin router ────────────────────────────────────────────────────────
	if os.Getenv("ENVIRONMENT") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(middleware.CORS(middleware.CORSConfig{
		AllowedOrigins: parseOrigins(envOrDefault("CORS_ALLOWED_ORIGINS", "http://localhost:5174")),
	}))
	// Prueba terminada (UC-002): el dashboard queda en solo lectura igual que
	// la recepción. A nivel engine y antes de registrar rutas para cubrir
	// toda la API; trae su propia lista de rutas que siempre pasan (auth,
	// sync, pagar el plan, webhooks).
	r.Use(middleware.EnforceTrialReadOnly(tokens, gymRepo, uow))
	// Permisos por operador (UC-007). El dashboard sólo lo usa el dueño, pero
	// la API cloud aplica las mismas reglas que la recepción.
	r.Use(middleware.EnforceOperatorPermissions(tokens, userRepo, uow))
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "tinta-server", "version": version})
	})
	authCtrl.RegisterRoutes(r)
	authCtrl.RegisterUploadsRoute(r)
	mtCtrl.RegisterRoutes(r)
	promotionsCtrl.RegisterRoutes(r)
	memberCtrl.RegisterRoutes(r)
	fingerprintCtrl.RegisterRoutes(r)
	paymentCtrl.RegisterRoutes(r)
	cashDrawerCtrl.RegisterRoutes(r)
	productCtrl.Count = prodApp.NewStockCount(productRepo, productRepo, stockMovementRepo, uow, recorder)
	productCtrl.RegisterRoutes(r)
	expenseController.RegisterRoutes(r)
	checkinCtrl.RegisterRoutes(r)
	reportsController.RegisterRoutes(r)
	analyticsController.RegisterRoutes(r)
	notificationsCtrl.RegisterRoutes(r)
	notiWebhookCtrl.RegisterRoutes(r)
	subscriptionsCtrl.RegisterRoutes(r)

	// Bitácora cloud (item 9) — owner-only, lee de Postgres. El sidecar
	// monta su propio controller con SQLiteReader para ver el log local.
	auditCtrl := audithttp.NewController(audit.NewPostgresReader(), userRepo, uow, tokens)
	auditCtrl.PlanGate = featureGate(gymDomain.FeatureAuditLog)
	auditCtrl.RegisterRoutes(r)

	// Sync protocol (Sesión 8 / ADR-001) — push/pull/full + Prometheus
	// metrics at /_internal/metrics. The handler depends only on the UoW
	// already wired above; Store and ConflictLogger are stateless.
	syncMetrics := syncShared.NewMetrics()
	syncStore := syncShared.NewPostgresStore()
	syncConflicts := syncShared.NewConflictLogger()
	syncHandler := syncShared.NewHandler(uow, syncStore, syncConflicts, tokens, sidecarStore, syncMetrics)
	// SMK → escrow de GMKs biométricas (ADR-006 §2.2, POST /sync/gmk). Sin
	// la env el endpoint responde 503 y los sidecars conservan su llave
	// local (feature apagada, fail-closed). La SMK es un secreto de infra
	// con respaldo obligatorio: perderla = perder todas las GMKs escrowed.
	if smk, err := bcrypto.ParseSMK(os.Getenv("TINTA_SMK_BASE64")); err != nil {
		log.Fatalf("TINTA_SMK_BASE64 inválida: %v", err)
	} else if smk == nil {
		log.Printf("[biometric] TINTA_SMK_BASE64 vacía — escrow de GMK deshabilitado (los sidecars operan con llave local)")
	} else {
		syncHandler.WithSMK(smk)
	}
	syncHandler.RegisterRoutes(r)
	// Los webhooks de Stripe/MP mutan la suscripción del gym cloud-side; el
	// touch re-manda la fila del gym en el pull incremental de los sidecars
	// (sin esto el desktop se queda mostrando el trial hasta un full sync).
	recordSubEvent.SyncTouch = syncStore
	// Mismo trato para el connect/disconnect de WhatsApp (UC-037): es
	// cloud-authoritative (el sidecar ya no muta estos campos y su push los
	// omite), así que sin el touch los sidecars nunca ven el cambio. Los
	// valores vivos los inyecta gymCanonicalAugmentExpr en cada pull.
	connectWhatsApp.SyncTouch = syncStore
	disconnectWhatsApp.SyncTouch = syncStore
	// Logo del gym: también cloud-authoritative (el push del sidecar no lo
	// lleva); logo_url viaja en canonicalAugmentExpr.
	setGymLogo.SyncTouch = syncStore

	// Releases (ADR-005) — GET público para el Tauri updater + POST admin
	// con shared secret para el pipeline. RELEASES_ADMIN_TOKEN vacío
	// deshabilita el POST (devuelve 503) — válido para dev local.
	releasesStore := releasesInfra.NewPostgresStore()
	releasesGet := releasesApp.NewGetLatest(releasesStore, uow).
		WithPilotGyms(parsePilotGyms(os.Getenv("TINTA_RELEASE_PILOT_GYMS")))
	releasesRegister := releasesApp.NewRegisterRelease(releasesStore, uow)
	releasesController := releasesCtrl.NewController(
		releasesGet,
		releasesApp.NewGetReleaseByVersion(releasesStore, uow),
		releasesRegister,
		releasesApp.NewSetReleaseRollout(releasesStore, uow),
		os.Getenv("RELEASES_ADMIN_TOKEN"),
	)
	releasesController.RegisterRoutes(r)

	// Background workers (Sesión 7 §dispatcher + scheduler).
	bgCtx, cancelBg := context.WithCancel(context.Background())
	defer cancelBg()
	dispatchInterval := time.Duration(envInt("NOTIFICATIONS_DISPATCH_INTERVAL_S", 5)) * time.Second
	expiryInterval := time.Duration(envInt("NOTIFICATIONS_EXPIRY_INTERVAL_M", 60)) * time.Minute
	dispatchWorker := notiApp.NewWorker(dispatchNoti, dispatchInterval)
	expiryScheduler := notiApp.NewScheduler(enqueueExpiry, expiryInterval)
	go dispatchWorker.Start(bgCtx)
	go expiryScheduler.Start(bgCtx)

	// Renovación OXXO anual: el plan OXXO no es subscription en Stripe (no
	// renueva sola), así que el cloud manda recordatorios + link de re-checkout
	// a 30/14/3/0 días del vencimiento, y tras 7 días de gracia post-vencimiento
	// dispara EventCancelled. Una sola goroutine que corre diaria (default 24h).
	oxxoReminderUC := subApp.NewRunOXXORenewalReminders(oxxoRenewalReader, notificationRepo, gymRepo, userRepo, startCheckout, uow)
	oxxoCancelUC := subApp.NewCancelExpiredOXXO(oxxoRenewalReader, recordSubEvent, uow)
	oxxoInterval := time.Duration(envInt("OXXO_RENEWAL_REMINDER_INTERVAL_H", 24)) * time.Hour
	oxxoWorker := subApp.NewOXXORenewalWorker(oxxoReminderUC, oxxoCancelUC, oxxoInterval)
	go oxxoWorker.Start(bgCtx)

	// Fin de la prueba gratis (UC-002): cierra las pruebas vencidas sin pago.
	// Les da TrialGraceDays de acceso completo y después la recepción queda en
	// solo lectura con check-in. Corre cada hora (barato e idempotente).
	expireTrials := subApp.NewExpireTrials(subDB.NewTrialExpiryPostgresReader(), recordSubEvent, uow)
	trialInterval := time.Duration(envInt("TRIAL_EXPIRY_INTERVAL_M", 60)) * time.Minute
	trialWorker := subApp.NewTrialExpiryWorker(expireTrials, trialInterval)
	go trialWorker.Start(bgCtx)

	port := envOrDefault("PORT", "8080")
	log.Printf("tinta-server starting on :%s", port)

	// Graceful shutdown: cada release reinicia el proceso, y matarlo en
	// seco a media entrega abre la ventana de duplicado del dispatcher
	// (Twilio ya aceptó el mensaje pero markSent no alcanzó a commitear →
	// al reiniciar, pasado el claimWindow, la fila vuelve a elegible y el
	// socio recibe el WhatsApp DOS veces). Con SIGTERM: dejamos de aceptar
	// requests, cancelamos los loops de los workers y ESPERAMOS a que el
	// tick en vuelo termine (los ticks corren con WithoutCancel — el
	// cancel para el loop, nunca aborta la llamada al provider a medias).
	srv := &http.Server{Addr: ":" + port, Handler: r}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("gin: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("tinta-server: señal de apagado — drenando workers y requests en vuelo…")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("tinta-server: http shutdown: %v", err)
	}
	cancelBg()
	for _, done := range []<-chan struct{}{
		dispatchWorker.Done(),
		expiryScheduler.Done(),
		oxxoWorker.Done(),
		trialWorker.Done(),
	} {
		select {
		case <-done:
		case <-shutdownCtx.Done():
		}
	}
	log.Printf("tinta-server: apagado limpio")
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required env var %s not set", key)
	}
	return v
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// parseTwilioContentSIDs decodifica un mapa template_key→Content SID
// desde una env var con formato `expiry_reminder_3d=HXabc...,receipt=HXdef...`.
// Vacío o malformado devuelve un mapa nulo; el provider degradará a
// freeform y Twilio rechazará fuera de la ventana 24h (lo que es
// preferible a enviar un mensaje "raw" no-aprobado por Meta y arriesgar
// suspensión del número WhatsApp Business).
func parseTwilioContentSIDs(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := map[string]string{}
	for _, pair := range strings.Split(raw, ",") {
		kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		if k == "" || v == "" {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

// buildSubscriptionGateways registers a CheckoutGateway for each processor
// whose creds are present. Missing creds → that provider stays absent from
// the map; the use case maps that to ErrGatewayUnavailable so the FE shows
// "this method isn't available" instead of crashing.
//
// Required for Stripe: STRIPE_SECRET_KEY + STRIPE_PRICE_STANDARD/PLUS (price
// ids created in the Stripe MX dashboard). Required for MP: MP_ACCESS_TOKEN
// + MP_AMOUNT_STANDARD/PLUS (amounts in MXN per month).
func buildSubscriptionGateways() map[subDomain.Provider]subDomain.CheckoutGateway {
	out := map[subDomain.Provider]subDomain.CheckoutGateway{}
	if g := subPay.NewStripeGateway(subPay.StripeConfig{
		SecretKey:               os.Getenv("STRIPE_SECRET_KEY"),
		PriceStandard:           os.Getenv("STRIPE_PRICE_STANDARD"),
		PriceStandardAnnual:     os.Getenv("STRIPE_PRICE_STANDARD_ANNUAL"),
		PriceStandardAnnualOXXO: os.Getenv("STRIPE_PRICE_STANDARD_ANNUAL_OXXO"),
		PricePlus:               os.Getenv("STRIPE_PRICE_PLUS"),
	}); g != nil {
		out[subDomain.ProviderStripe] = g
	} else {
		log.Printf("[subscriptions] STRIPE_SECRET_KEY missing — Stripe checkout disabled")
	}
	if g := subPay.NewMercadoPagoGateway(subPay.MercadoPagoConfig{
		AccessToken:    os.Getenv("MP_ACCESS_TOKEN"),
		AmountStandard: envFloat("MP_AMOUNT_STANDARD", 0),
		AmountPlus:     envFloat("MP_AMOUNT_PLUS", 0),
		BackURL:        os.Getenv("MP_BACK_URL"),
	}); g != nil {
		out[subDomain.ProviderMercadoPago] = g
	} else {
		log.Printf("[subscriptions] MP_ACCESS_TOKEN missing — Mercado Pago checkout disabled")
	}
	return out
}

// buildWhatsAppProvider wires the configured WhatsApp provider. When
// `WHATSAPP_PROVIDER=twilio` and creds are present, the Twilio impl is
// used; otherwise we fall back to stdout (logs only, dev-friendly).
func buildWhatsAppProvider(baseURL string) notiDomain.WhatsAppProvider {
	provider := strings.ToLower(envOrDefault("WHATSAPP_PROVIDER", "stdout"))
	prod := os.Getenv("ENVIRONMENT") == "production"
	if provider == "twilio" {
		sid := os.Getenv("TWILIO_ACCOUNT_SID")
		token := os.Getenv("TWILIO_AUTH_TOKEN")
		if sid == "" || token == "" {
			if prod {
				warnWhatsAppDisabledInProd("WHATSAPP_PROVIDER=twilio pero faltan TWILIO_ACCOUNT_SID / TWILIO_AUTH_TOKEN")
			}
			log.Printf("[notifications] TWILIO creds missing — falling back to stdout provider")
			return notiWhatsApp.NewStdoutProvider()
		}
		// ADR-009: el número maestro de Tinta (sender de Standard/trial + el
		// `from` de los OTPs de UC-037) se toma de TWILIO_WHATSAPP_NUMBER —
		// el nombre intuitivo donde el operador pone su sender de Twilio.
		// TWILIO_OTP_FROM queda como alias de compatibilidad.
		masterFrom := envOrDefault("TWILIO_WHATSAPP_NUMBER", "")
		if strings.TrimSpace(masterFrom) == "" {
			masterFrom = envOrDefault("TWILIO_OTP_FROM", "")
		}
		opts := notiWhatsApp.TwilioOptions{
			AccountSID:          sid,
			AuthToken:           token,
			StatusCallbackURL:   envOrDefault("TWILIO_WEBHOOK_URL", baseURL+"/api/v1/webhooks/twilio"),
			MasterFromNumber:    masterFrom,
			TemplateContentSIDs: parseTwilioContentSIDs(os.Getenv("TWILIO_CONTENT_SIDS")),
		}
		p, err := notiWhatsApp.NewTwilioProvider(opts)
		if err != nil {
			log.Printf("[notifications] twilio init failed: %v — using stdout fallback", err)
			return notiWhatsApp.NewStdoutProvider()
		}
		return p
	}
	if provider == "mock" {
		return notiWhatsApp.NewMockProvider()
	}
	if prod {
		warnWhatsAppDisabledInProd("WHATSAPP_PROVIDER=" + provider + " (no es 'twilio')")
	}
	return notiWhatsApp.NewStdoutProvider()
}

// warnWhatsAppDisabledInProd imprime un banner imposible de ignorar cuando el
// servidor de PRODUCCIÓN arranca sin un proveedor real de WhatsApp: en ese
// caso TODOS los mensajes (vencimientos, recibos, bienvenida con número, OTP
// de UC-037, alertas al dueño) sólo se loguean y NUNCA se entregan, sin error
// visible — el modo de falla más silencioso para un diferenciador headline.
// No abortamos (un lanzamiento sin WhatsApp puede ser deliberado), pero el
// banner deja el problema a la vista en los logs de boot.
func warnWhatsAppDisabledInProd(reason string) {
	const bar = "============================================================"
	log.Print(bar)
	log.Print("[notifications] ⚠️  WHATSAPP DESHABILITADO EN PRODUCCIÓN")
	log.Printf("[notifications] %s", reason)
	log.Print("[notifications] Los mensajes NO se enviarán — sólo se loguean a stdout.")
	log.Print("[notifications] Configura WHATSAPP_PROVIDER=twilio + credenciales Twilio.")
	log.Print(bar)
}

// resendAuthSender adapts a notifications-side ResendProvider to
// shared/email.Sender so the auth flows (recovery, transfer OTP, email
// verification) hit the same Resend account as the notifications BC.
// Without it, EMAIL_PROVIDER=resend only routed notification mail and
// every auth email silently fell back to stdout in production.
type resendAuthSender struct{ p *notiEmail.ResendProvider }

func (s resendAuthSender) Send(ctx context.Context, m email.Message) error {
	_, err := s.p.SendTransactional(ctx, m.To, m.Subject, m.Body, m.Tag)
	return err
}

// buildEmailProviders wires the configured email backend for BOTH the
// shared/email.Sender (auth flows) and the notifications-side
// EmailProvider, so prod can't end up with one going to Resend/SMTP and
// the other silently logging to stdout. The same concrete sender backs
// both interfaces.
func buildEmailProviders() (email.Sender, notiDomain.EmailProvider) {
	provider := strings.ToLower(envOrDefault("EMAIL_PROVIDER", "stdout"))
	from := envOrDefault("EMAIL_FROM", "noreply@entinta.mx")
	if provider == "resend" {
		key := os.Getenv("RESEND_API_KEY")
		if key == "" {
			log.Printf("[email] RESEND_API_KEY missing — falling back to stdout for all email")
			return email.NewStdoutSender(), notiEmail.NewStdoutProvider()
		}
		p, err := notiEmail.NewResendProvider(notiEmail.ResendOptions{APIKey: key, From: from})
		if err != nil {
			log.Printf("[email] resend init failed: %v — using stdout fallback", err)
			return email.NewStdoutSender(), notiEmail.NewStdoutProvider()
		}
		return resendAuthSender{p: p}, p
	}
	if provider == "smtp" {
		s, err := email.NewSMTPSender(email.SMTPOptions{
			Host:     envOrDefault("SMTP_HOST", "smtp.zoho.com"),
			Port:     envOrDefault("SMTP_PORT", "587"),
			Username: os.Getenv("SMTP_USER"),
			Password: os.Getenv("SMTP_PASSWORD"),
			From:     from,
		})
		if err != nil {
			log.Printf("[email] smtp init failed: %v — using stdout fallback", err)
			return email.NewStdoutSender(), notiEmail.NewStdoutProvider()
		}
		// SMTPSender satisfies notiDomain.EmailProvider too — single
		// connection pool, single set of credentials.
		return s, s
	}
	if provider == "mock" {
		return email.NewStdoutSender(), notiEmail.NewMockProvider()
	}
	return email.NewStdoutSender(), notiEmail.NewStdoutProvider()
}

// logRuntimeMode imprime el modo activo al boot. En production guarda
// silencio (es el default); en test emite un INFO; en dev grita un WARN
// para que sea imposible no notar que los gates Plus están relajados.
func logRuntimeMode() {
	switch runtime.Current() {
	case runtime.ModeDev:
		log.Printf("WARN ⚠️ TINTA_MODE=dev — Plus gates DISABLED — no apuntar a cloud de prod")
	case runtime.ModeTest:
		log.Printf("INFO TINTA_MODE=test — Plus gates respected")
	}
}

// prodHostRegexp detecta hosts de producción dentro de URLs de DB o cloud.
// Match contra entinta.app (con subdominios api., db., etc.) y cualquier
// host que contenga literalmente "prod" — los staging/CI typically usan
// "staging" o "dev" así que el cruce de patrones es aceptable.
var prodHostRegexp = regexp.MustCompile(`(?i)(api\.)?entinta\.app|prod`)

// guardDevAgainstProd aborta el arranque si TINTA_MODE=dev coincide con
// DATABASE_URL o TINTA_CLOUD_URL apuntando a infra de producción. El
// riesgo es accidentalmente desbloquear features Plus contra la base
// real — el bypass es deliberadamente process-wide, así que mejor que
// el binario no levante a que sirva tráfico con gates abiertos.
func guardDevAgainstProd() {
	if !runtime.IsDev() {
		return
	}
	for _, key := range []string{"DATABASE_URL", "TINTA_CLOUD_URL"} {
		v := os.Getenv(key)
		if v == "" {
			continue
		}
		if prodHostRegexp.MatchString(v) {
			log.Fatalf("TINTA_MODE=dev con %s apuntando a prod — abortando para evitar bypass de gates Plus en producción", key)
		}
	}
}
