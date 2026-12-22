package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/IbrahimBulle/schoolmanagement/internal/handlers"
	"github.com/IbrahimBulle/schoolmanagement/internal/migrate"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf(".env file not found; using environment variables")
	}
	dburl := strings.TrimSpace(os.Getenv("DBURL"))
	if dburl == "" {
		log.Fatal("DBURL is required")
	}
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < 32 {
		log.Fatal("JWT_SECRET must be set and at least 32 characters long")
	}
	os.Setenv("APP_ENV", strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))))

	db, err := sql.Open("postgres", dburl)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	db.SetMaxOpenConns(envInt("DB_MAX_OPEN_CONNS", 25))
	db.SetMaxIdleConns(envInt("DB_MAX_IDLE_CONNS", 10))
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 90*time.Second)
	if err := migrate.WaitForDatabase(startupCtx, db); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("could not connect to database: %v", err)
	}
	if err := migrate.Run(startupCtx, db); err != nil {
		startupCancel()
		_ = db.Close()
		log.Fatalf("database migration failed: %v", err)
	}
	startupCancel()
	defer db.Close()

	auth.Init(db)
	seedSuperadminFromEnv(db)

	apicfg := &handlers.Apiconfig{
		DB:           *database.New(db),
		DBConn:       db,
		LoginLimiter: auth.NewLoginLimiter(10, 15*time.Minute),
	}
	go apicfg.RunTermBillingScheduler()
	go apicfg.RunPaymentExpiryScheduler()

	// Helper middleware combinators.
	admin := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(auth.RequireAdmin(auth.SchoolHandler(h)))
	}
	teacher := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(auth.RequireTeacher(auth.SchoolHandler(h)))
	}
	student := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(auth.RequireStudent(auth.SchoolHandler(h)))
	}
	staffOrStudent := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(auth.RequireRoles("teacher", "student")(auth.SchoolHandler(h)))
	}
	superadmin := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(auth.RequireSuperAdmin(h))
	}
	authed := func(h http.HandlerFunc) http.Handler {
		return auth.Auth(h)
	}

	mux := http.NewServeMux()

	// ---------- Public ----------
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST /login", apicfg.Login)
	mux.HandleFunc("POST /logout", apicfg.Logout)
	mux.HandleFunc("POST /students/login", apicfg.StudentsLogin)
	mux.HandleFunc("POST /payments/mpesa/callback", apicfg.MPesaCallback)
	mux.HandleFunc("GET /superadmin/bootstrap/status", apicfg.SuperadminBootstrapStatus)
	mux.HandleFunc("POST /superadmin/bootstrap", apicfg.SuperadminBootstrap)

	// ---------- Session / password ----------
	mux.Handle("GET /session", authed(apicfg.GetSession))
	mux.Handle("PUT /me/password", authed(apicfg.ChangeMyPassword))

	// ---------- School administrator ----------
	mux.Handle("POST /register", admin(apicfg.CreateUser))
	mux.Handle("GET /users", admin(apicfg.GetAllUsers))
	mux.Handle("PUT /users/{id}/status", admin(apicfg.UpdateUserStatus))
	mux.Handle("POST /users/{id}/password/reset", admin(apicfg.ResetUserPassword))

	mux.Handle("GET /school", admin(apicfg.GetSchoolSettings))
	mux.Handle("PUT /school", admin(apicfg.UpdateSchoolSettings))
	mux.Handle("POST /school/setup", admin(apicfg.CompleteSchoolSetup))

	mux.Handle("GET /guardians", admin(apicfg.GetGuardians))
	mux.Handle("POST /guardians", admin(apicfg.CreateGuardian))
	mux.Handle("PUT /guardians/{id}/students", admin(apicfg.UpdateGuardianStudents))

	mux.Handle("GET /billing/platform-invoices", admin(apicfg.AdminListPlatformInvoices))
	mux.Handle("POST /billing/platform-invoices/{id}/pay", admin(apicfg.AdminPayPlatformInvoice))
	mux.Handle("POST /billing/platform-invoices/{id}/pay-paystack", admin(apicfg.AdminPayPlatformInvoicePaystack))
	mux.Handle("POST /billing/platform-invoices/paystack/verify", admin(apicfg.AdminVerifyPaystackPayment))

	mux.Handle("POST /classes", admin(apicfg.CreateClasses))
	mux.Handle("GET /classes", admin(apicfg.GetAllClasses))
	mux.Handle("PUT /classes/{id}", admin(apicfg.UpdateClass))
	mux.Handle("DELETE /classes/{id}", admin(apicfg.DeleteClass))

	mux.Handle("POST /students", admin(apicfg.CreateStudent))
	mux.Handle("GET /students", admin(apicfg.GetAllStudents))
	mux.Handle("GET /students/page", admin(apicfg.GetStudentsPage))
	mux.Handle("GET /students/{id}", admin(apicfg.GetStudent))
	mux.Handle("PUT /students/{id}", admin(apicfg.UpdateStudent))
	mux.Handle("GET /classes/{classId}/students/search", admin(apicfg.SearchStudentsByClass))
	mux.Handle("GET /classes/{classId}/fees/balances", admin(apicfg.GetClassFeeBalances))
	mux.Handle("GET /classes/{classId}/fees/balances/pdf", admin(apicfg.DownloadClassFeeBalancesPDF))

	mux.Handle("POST /teachers", admin(apicfg.CreateTeacher))
	mux.Handle("POST /teachers/register", admin(apicfg.CreateTeacherAccount))
	mux.Handle("GET /teachers", admin(apicfg.GetAllTeachers))
	mux.Handle("GET /teachers/{id}", admin(apicfg.GetTeacher))
	mux.Handle("PUT /teachers/{id}", admin(apicfg.UpdateTeacher))

	mux.Handle("POST /units", admin(apicfg.CreateUnit))
	mux.Handle("GET /units", admin(apicfg.GetAllUnits))
	mux.Handle("PUT /units/{id}", admin(apicfg.UpdateUnit))
	mux.Handle("DELETE /units/{id}", admin(apicfg.DeleteUnit))

	mux.Handle("GET /grading-scales", admin(apicfg.GetGradingScales))
	mux.Handle("POST /grading-scales", admin(apicfg.CreateGradingScale))
	mux.Handle("PUT /grading-scales/{id}", admin(apicfg.UpdateGradingScale))
	mux.Handle("DELETE /grading-scales/{id}", admin(apicfg.DeleteGradingScale))

	mux.Handle("POST /students/{id}/units", admin(apicfg.AssignUnits))
	mux.Handle("GET /students/{id}/units", admin(apicfg.GetStudentUnits))
	mux.Handle("DELETE /students/{id}/units/{unitid}", admin(apicfg.DeleteStudentUnit))

	mux.Handle("POST /teaching_assignments", admin(apicfg.CreateTeachingAssignment))
	mux.Handle("GET /teaching_assignments", admin(apicfg.GetAllTeachingAssignments))
	mux.Handle("GET /teaching_assignments/{assignment_id}", admin(apicfg.GetTeachingAssignment))
	mux.Handle("GET /teachers/{teacher_id}/assignments", admin(apicfg.GetTeachingAssignmentsByTeacher))
	mux.Handle("GET /classes/{class_id}/assignments", admin(apicfg.GetTeachingAssignmentsByClass))
	mux.Handle("DELETE /teaching_assignments/{assignment_id}", admin(apicfg.DeleteTeachingAssignment))

	mux.Handle("POST /terms", admin(apicfg.CreateTerm))
	mux.Handle("GET /terms", admin(apicfg.GetAllTerms))
	mux.Handle("GET /terms/{id}", admin(apicfg.GetTerm))
	mux.Handle("PUT /terms/{id}", admin(apicfg.UpdateTerm))

	// Marks: administrators review and approve.
	mux.Handle("GET /marks", admin(apicfg.GetAllMarks))
	mux.Handle("POST /marks/review-class", admin(apicfg.ReviewClassMarks))
	mux.Handle("GET /marks/{id}", admin(apicfg.GetMark))
	mux.Handle("PUT /marks/{id}/status", admin(apicfg.UpdateMarkStatus))
	mux.Handle("DELETE /marks/{id}", admin(apicfg.DeleteMark))
	mux.Handle("GET /students/{student_id}/marks", admin(apicfg.GetMarksByStudent))
	mux.Handle("GET /students/{student_id}/marks/by-term", admin(apicfg.GetMarksByStudentAndTerm))
	mux.Handle("GET /classes/{class_id}/marks", admin(apicfg.GetMarksByClass))
	mux.Handle("GET /classes/{class_id}/marks/by-term", admin(apicfg.GetMarksByClassAndTerm))
	mux.Handle("GET /teaching_assignments/{Assignment_id}/marks", admin(apicfg.GetMarksByTeachingAssignment))

	// Fees and payments (school fees).
	mux.Handle("POST /fee-structures", admin(apicfg.CreateFeeStructure))
	mux.Handle("GET /fee-structures", admin(apicfg.GetFeeStructures))
	mux.Handle("GET /fee-structures/{id}", admin(apicfg.GetFeeStructure))
	mux.Handle("PUT /fee-structures/{id}", admin(apicfg.UpdateFeeStructure))
	mux.Handle("DELETE /fee-structures/{id}", admin(apicfg.DeleteFeeStructure))
	mux.Handle("GET /fee-structures/{id}/pdf", admin(apicfg.DownloadFeeStructurePDF))
	mux.Handle("POST /fee-structures/{id}/items", admin(apicfg.CreateFeeStructureItem))
	mux.Handle("GET /fee-structures/{id}/items", admin(apicfg.GetFeeStructureItems))
	mux.Handle("GET /fee-structure-items/{id}", admin(apicfg.GetFeeStructureItem))
	mux.Handle("PUT /fee-structure-items/{id}", admin(apicfg.UpdateFeeStructureItem))
	mux.Handle("DELETE /fee-structure-items/{id}", admin(apicfg.DeleteFeeStructureItem))

	mux.Handle("POST /student-fee-accounts", admin(apicfg.CreateStudentFeeAccount))
	mux.Handle("POST /student-fee-accounts/bulk", admin(apicfg.CreateStudentFeeAccountsBulk))
	mux.Handle("GET /student-fee-accounts/{id}", admin(apicfg.GetStudentFeeAccount))
	mux.Handle("PUT /student-fee-accounts/{id}", admin(apicfg.UpdateStudentFeeAccount))
	mux.Handle("PUT /student-fee-accounts/{id}/discount", admin(apicfg.SetStudentFeeAccountDiscount))
	mux.Handle("GET /students/{id}/fees", admin(apicfg.GetStudentFees))
	mux.Handle("GET /students/{id}/fees/summary", admin(apicfg.GetStudentFeeSummary))
	mux.Handle("GET /students/{id}/payments", admin(apicfg.GetStudentPayments))
	mux.Handle("GET /students/{id}/invoices", admin(apicfg.GetStudentInvoices))

	mux.Handle("POST /payments/admin", admin(apicfg.RecordAdminPayment))
	mux.Handle("POST /payments", admin(apicfg.CreatePayment))
	mux.Handle("GET /payments/recent", admin(apicfg.GetRecentPayments))
	mux.Handle("GET /payments/{id}", admin(apicfg.GetPayment))
	mux.Handle("PUT /payments/{id}/status", admin(apicfg.UpdatePaymentStatus))

	// Fee templates and invoice issuing.
	mux.Handle("GET /fee-templates", admin(apicfg.GetFeeTemplates))
	mux.Handle("POST /fee-templates", admin(apicfg.SaveFeeTemplate))
	mux.Handle("PUT /fee-templates/{id}", admin(apicfg.SaveFeeTemplate))
	mux.Handle("GET /fee-templates/{id}/items", admin(apicfg.GetFeeTemplateItems))
	mux.Handle("POST /fee-templates/{templateId}/items", admin(apicfg.SaveFeeTemplateItem))
	mux.Handle("PUT /fee-template-items/{id}", admin(apicfg.SaveFeeTemplateItem))
	mux.Handle("DELETE /fee-template-items/{id}", admin(apicfg.DeleteFeeTemplateItem))
	mux.Handle("POST /fees/invoices/issue-active-term", admin(apicfg.IssueActiveTermInvoices))
	mux.Handle("POST /students/{id}/password/reset", admin(apicfg.ResetStudentPassword))

	// ---------- Teacher ----------
	mux.Handle("GET /teachers/me", teacher(apicfg.GetTeacherByUserID))
	mux.Handle("GET /teachers/me/assignments", teacher(apicfg.GetMyTeachingAssignments))
	mux.Handle("GET /teachers/me/assignments/{assignment_id}/marks", teacher(apicfg.GetMyAssignmentMarks))
	mux.Handle("GET /teachers/me/classes", teacher(apicfg.GetMyAssignedClasses))
	mux.Handle("GET /teachers/me/classes/{classid}/students", teacher(apicfg.GetStudentsInMyAssignedClass))
	mux.Handle("GET /teachers/me/units/{unitid}/students", teacher(apicfg.GetStudentsInMyAssignedUnit))
	mux.Handle("POST /marks/{unitid}", teacher(apicfg.CreateMark))
	mux.Handle("PUT /marks/{id}", teacher(apicfg.UpdateMark))
	mux.Handle("GET /me/active-term", staffOrStudent(apicfg.GetMyActiveTerm))
	mux.Handle("GET /me/terms", staffOrStudent(apicfg.GetMyTerms))

	// ---------- Student & parent portal (one merged role/portal) ----------
	mux.Handle("GET /me", student(apicfg.GetStudentByUserID))
	mux.Handle("GET /me/units", student(apicfg.GetMyUnits))
	mux.Handle("GET /me/results", student(apicfg.GetMyApprovedMarksByTerm))
	mux.Handle("GET /me/results/pdf", student(apicfg.DownloadMyResultsPDF))
	mux.Handle("GET /me/fees/summary", student(apicfg.GetMyFeeSummary))
	mux.Handle("GET /me/payments", student(apicfg.GetMyPayments))
	mux.Handle("POST /me/payments", student(apicfg.StartMyPayment))

	mux.Handle("GET /portal/students", student(apicfg.PortalStudents))
	mux.Handle("GET /portal/terms", student(apicfg.PortalTerms))
	mux.Handle("GET /portal/students/{id}", student(apicfg.PortalStudentProfile))
	mux.Handle("GET /portal/students/{id}/units", student(apicfg.PortalStudentUnits))
	mux.Handle("GET /portal/students/{id}/results", student(apicfg.PortalStudentResults))
	mux.Handle("GET /portal/students/{id}/results/pdf", student(apicfg.DownloadPortalStudentResultsPDF))
	mux.Handle("GET /portal/students/{id}/fees", student(apicfg.PortalStudentFees))
	mux.Handle("GET /portal/students/{id}/payments", student(apicfg.PortalStudentPaymentsList))
	mux.Handle("POST /portal/students/{id}/payments", student(apicfg.PortalStudentPay))

	// ---------- Superadmin ----------
	mux.Handle("GET /superadmin/overview", superadmin(apicfg.SuperadminOverview))
	mux.Handle("GET /superadmin/schools", superadmin(apicfg.SuperadminListSchools))
	mux.Handle("POST /superadmin/schools", superadmin(apicfg.SuperadminCreateSchool))
	mux.Handle("PUT /superadmin/schools/{id}", superadmin(apicfg.SuperadminUpdateSchool))
	mux.Handle("POST /superadmin/schools/{id}/status", superadmin(apicfg.SuperadminSchoolStatus))
	mux.Handle("POST /superadmin/schools/{id}/admin", superadmin(apicfg.SuperadminCreateSchoolAdmin))
	mux.Handle("GET /superadmin/admins", superadmin(apicfg.SuperadminListAdmins))
	mux.Handle("PUT /superadmin/admins/{id}/status", superadmin(apicfg.SuperadminAdminStatus))
	mux.Handle("POST /superadmin/admins/{id}/password/reset", superadmin(apicfg.SuperadminResetAdminPassword))
	mux.Handle("GET /superadmin/plans", superadmin(apicfg.SuperadminListPlans))
	mux.Handle("POST /superadmin/plans", superadmin(apicfg.SuperadminSavePlan))
	mux.Handle("PUT /superadmin/plans/{id}", superadmin(apicfg.SuperadminSavePlan))
	mux.Handle("DELETE /superadmin/plans/{id}", superadmin(apicfg.SuperadminDeletePlan))
	mux.Handle("GET /superadmin/invoices", superadmin(apicfg.SuperadminListInvoices))
	mux.Handle("POST /superadmin/invoices", superadmin(apicfg.SuperadminCreateInvoice))
	mux.Handle("POST /superadmin/invoices/{id}/void", superadmin(apicfg.SuperadminVoidInvoice))
	mux.Handle("GET /superadmin/payments", superadmin(apicfg.SuperadminListPlatformPayments))
	mux.Handle("POST /superadmin/payments", superadmin(apicfg.SuperadminRecordPlatformPayment))
	mux.Handle("GET /superadmin/revenue", superadmin(apicfg.SuperadminRevenue))
	mux.Handle("GET /superadmin/activity", superadmin(apicfg.SuperadminActivity))
	mux.Handle("GET /superadmin/mpesa-settings", superadmin(apicfg.SuperadminGetMPesaSettings))
	mux.Handle("PUT /superadmin/mpesa-settings", superadmin(apicfg.SuperadminSaveMPesaSettings))
	mux.Handle("GET /superadmin/paystack-settings", superadmin(apicfg.SuperadminGetPaystackSettings))
	mux.Handle("PUT /superadmin/paystack-settings", superadmin(apicfg.SuperadminSavePaystackSettings))
	mux.Handle("GET /superadmin/backups", superadmin(apicfg.SuperadminListBackups))
	mux.Handle("POST /superadmin/backups", superadmin(apicfg.SuperadminCreateBackup))
	mux.Handle("GET /superadmin/backups/{id}/download", superadmin(apicfg.SuperadminDownloadBackup))
	mux.Handle("POST /superadmin/backups/{id}/restore", superadmin(apicfg.SuperadminRestoreBackup))
	mux.Handle("POST /superadmin/backups/restore-file", superadmin(apicfg.SuperadminRestoreBackupFile))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	handler := auth.SecurityHeaders(auth.CORS(auth.Gzip(mux)))

	log.Printf("server listening on :%s", port)
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.ListenAndServe() }()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			_ = server.Close()
		}
	}
}

func seedSuperadminFromEnv(db *sql.DB) {
	phone := strings.TrimSpace(os.Getenv("SUPERADMIN_PHONE"))
	password := os.Getenv("SUPERADMIN_PASSWORD")
	if phone == "" || password == "" {
		return
	}
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE role='superadmin')`).Scan(&exists); err != nil || exists {
		return
	}
	if !auth.IsStrongPassword(password) {
		log.Printf("SUPERADMIN_PASSWORD does not meet the password policy; superadmin not seeded")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("could not hash SUPERADMIN_PASSWORD: %v", err)
		return
	}
	name := strings.TrimSpace(os.Getenv("SUPERADMIN_NAME"))
	if name == "" {
		name = "Platform Administrator"
	}
	if _, err := db.Exec(`INSERT INTO users(name, phone_number, password_hash, role, school_id, active) VALUES($1,$2,$3,'superadmin',NULL,TRUE)`,
		name, phone, string(hash)); err != nil {
		log.Printf("could not seed superadmin: %v", err)
		return
	}
	log.Printf("seeded superadmin account from environment")
}

func envInt(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		log.Fatalf("%s must be a positive integer", name)
	}
	return parsed
}
