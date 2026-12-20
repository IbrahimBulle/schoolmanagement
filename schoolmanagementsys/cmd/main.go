package main

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/IbrahimBulle/schoolmanagement/internal/handlers"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf(".env file not found; using environment variables")
	}
	dburl := strings.TrimSpace(os.Getenv("DBURL"))
	if dburl == "" {
		log.Fatal("DBURL is required")
	}
	db, err := sql.Open("postgres", dburl)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	db.SetMaxOpenConns(envInt("DB_MAX_OPEN_CONNS", 25))
	db.SetMaxIdleConns(envInt("DB_MAX_IDLE_CONNS", 10))
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		pingCancel()
		_ = db.Close()
		log.Fatalf("could not connect to database: %v", err)
	}
	pingCancel()
	defer db.Close()
	apicfg := handlers.Apiconfig{
		DB:     *database.New(db),
		DBConn: db,
	}
	go apicfg.RunTermBillingScheduler()
	go apicfg.RunPaymentExpiryScheduler()
	fmt.Println("server running at 8080")

	http.Handle(
		"GET /fee-structures/{id}/pdf",
		auth.Auth(
			auth.RequireAdmin(
				http.HandlerFunc(apicfg.DownloadFeeStructurePDF),
			),
		),
	)

	http.Handle("POST /register", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateUser))))
	http.HandleFunc("GET /admin/bootstrap/status", apicfg.GetAdminBootstrapStatus)
	http.HandleFunc("POST /admin/bootstrap", apicfg.BootstrapAdmin)
	http.HandleFunc("POST /login", apicfg.Login)
	http.HandleFunc("POST /logout", apicfg.Logout)
	http.HandleFunc("POST /students/login", apicfg.StudentsLogin)
	http.Handle("GET /session", auth.Auth(http.HandlerFunc(apicfg.GetSession)))
	http.Handle("GET /admin/backup", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DownloadBackup))))
	http.Handle("POST /admin/backup/restore", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.RestoreBackup))))
	http.Handle(
		"GET /users",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllUsers))),
	)

	http.Handle(
		"POST /classes",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateClasses))),
	)

	http.Handle(
		"GET /classes",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllClasses))),
	)

	http.Handle(
		"PUT /classes/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateClass))),
	)

	http.Handle(
		"DELETE /classes/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteClass))),
	)

	http.Handle(
		"POST /students",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateStudent))),
	)

	http.Handle(
		"GET /students",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllStudents))),
	)
	http.Handle(
		"GET /students/page",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentsPage))),
	)

	http.Handle(
		"GET /classes/{classId}/fees/balances",
		auth.Auth(
			auth.RequireAdmin(
				http.HandlerFunc(apicfg.GetClassFeeBalances),
			),
		),
	)
	http.Handle(
		"GET /classes/{classId}/fees/balances/pdf",
		auth.Auth(
			auth.RequireAdmin(
				http.HandlerFunc(apicfg.DownloadClassFeeBalancesPDF),
			),
		),
	)
	http.Handle("GET /classes/{classId}/students/search", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.SearchStudentsByClass))))

	http.Handle(
		"GET /students/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudent))),
	)

	http.Handle(
		"PUT /students/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateStudent))),
	)

	http.Handle(
		"POST /teachers",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateTeacher))),
	)
	http.Handle(
		"POST /teachers/register",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateTeacherAccount))),
	)

	http.Handle(
		"GET /teachers",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllTeachers))),
	)

	http.Handle(
		"GET /teachers/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetTeacher))),
	)

	http.Handle(
		"PUT /teachers/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateTeacher))),
	)

	http.Handle(
		"POST /units",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateUnit))),
	)

	http.Handle(
		"GET /units",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllUnits))),
	)
	http.Handle("GET /grading-scales", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetGradingScales))))
	http.Handle("POST /grading-scales", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateGradingScale))))
	http.Handle("PUT /grading-scales/{id}", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateGradingScale))))
	http.Handle("DELETE /grading-scales/{id}", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteGradingScale))))

	http.Handle(
		"PUT /units/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateUnit))),
	)

	http.Handle(
		"DELETE /units/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteUnit))),
	)

	http.Handle(
		"POST /students/{id}/units",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.AssignUnits))),
	)

	http.Handle(
		"GET /students/{id}/units",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentUnits))),
	)

	http.Handle(
		"DELETE /students/{id}/units/{unitid}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteStudentUnit))),
	)

	http.Handle(
		"POST /teaching_assignments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateTeachingAssignment))),
	)

	http.Handle(
		"GET /teaching_assignments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllTeachingAssignments))),
	)
	http.Handle(
		"GET /teachers/{teacher_id}/assignments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetTeachingAssignmentsByTeacher))),
	)
	http.Handle(
		"GET /teaching_assignments/{assignment_id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetTeachingAssignment))),
	)
	http.Handle(
		"GET /classes/{class_id}/assignments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetTeachingAssignmentsByClass))),
	)
	http.Handle(
		"DELETE /teaching_assignments/{assignment_id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteTeachingAssignment))),
	)

	http.Handle(
		"POST /terms",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateTerm))),
	)
	http.Handle(
		"GET /terms/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetTerm))),
	)
	http.Handle(
		"GET /terms",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllTerms))),
	)
	http.Handle(
		"PUT /terms/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateTerm))),
	)
	http.Handle(
		"POST /marks/{unitid}",
		auth.Auth(http.HandlerFunc(apicfg.CreateMark)),
	)
	http.Handle(
		"GET /marks",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetAllMarks))),
	)
	http.Handle(
		"PUT /marks/{id}/status",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateMarkStatus))),
	)
	http.Handle(
		"PUT /marks/{id}",
		auth.Auth(http.HandlerFunc(apicfg.UpdateMark)),
	)
	http.Handle(
		"GET /marks/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMark))),
	)
	http.Handle(
		"GET /students/{student_id}/marks",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMarksByStudent))),
	)
	http.Handle(
		"GET /students/{student_id}/marks/by-term",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMarksByStudentAndTerm))),
	)
	http.Handle(
		"GET /classes/{class_id}/marks",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMarksByClass))),
	)
	http.Handle(
		"GET /classes/{class_id}/marks/by-term",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMarksByClassAndTerm))),
	)
	http.Handle(
		"GET /teaching_assignments/{Assignment_id}/marks",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetMarksByTeachingAssignment))),
	)

	http.Handle(
		"DELETE /marks/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteMark))),
	)
	http.Handle(
		"POST /fee-structures",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateFeeStructure))),
	)

	http.Handle(
		"GET /fee-structures",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeStructures))),
	)

	http.Handle(
		"POST /payments/admin",
		auth.Auth(
			auth.RequireAdmin(
				http.HandlerFunc(apicfg.RecordAdminPayment),
			),
		),
	)
	http.Handle("POST /payments/mpesa/callback", http.HandlerFunc(apicfg.MPesaCallback))
	http.Handle("GET /teachers/me/assignments/{assignment_id}/marks", auth.Auth(http.HandlerFunc(apicfg.GetMyAssignmentMarks)))
	http.Handle(
		"GET /fee-structures/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeStructure))),
	)
	http.Handle(
		"PUT /fee-structures/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateFeeStructure))),
	)
	http.Handle(
		"DELETE /fee-structures/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteFeeStructure))),
	)
	http.Handle(
		"POST /fee-structures/{id}/items",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateFeeStructureItem))),
	)
	http.Handle(
		"GET /fee-structures/{id}/items",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeStructureItems))),
	)
	http.Handle(
		"GET /fee-structure-items/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeStructureItem))),
	)
	http.Handle(
		"PUT /fee-structure-items/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateFeeStructureItem))),
	)
	http.Handle(
		"DELETE /fee-structure-items/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteFeeStructureItem))),
	)

	http.Handle(
		"POST /student-fee-accounts",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateStudentFeeAccount))),
	)
	http.Handle(
		"POST /student-fee-accounts/bulk",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreateStudentFeeAccountsBulk))),
	)
	http.Handle(
		"GET /student-fee-accounts/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentFeeAccount))),
	)
	http.Handle(
		"GET /students/{id}/fees",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentFees))),
	)
	http.Handle(
		"PUT /student-fee-accounts/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdateStudentFeeAccount))),
	)

	http.Handle(
		"POST /payments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.CreatePayment))),
	)
	http.Handle(
		"GET /payments/{id}",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetPayment))),
	)
	http.Handle(
		"GET /payments/recent",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetRecentPayments))),
	)
	http.Handle(
		"GET /students/{id}/payments",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentPayments))),
	)
	http.Handle(
		"PUT /payments/{id}/status",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.UpdatePaymentStatus))),
	)
	http.Handle(
		"GET /students/{id}/fees/summary",
		auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentFeeSummary))),
	)
	http.Handle(
		"GET /me",
		auth.Auth(http.HandlerFunc(apicfg.GetStudentByUserID)),
	)
	http.Handle("GET /me/active-term", auth.Auth(http.HandlerFunc(apicfg.GetMyActiveTerm)))
	http.Handle("GET /me/terms", auth.Auth(http.HandlerFunc(apicfg.GetMyTerms)))
	http.Handle(
		"GET /me/units",
		auth.Auth(http.HandlerFunc(apicfg.GetMyUnits)),
	)
	http.Handle("GET /fee-templates", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeTemplates))))
	http.Handle("POST /fee-templates", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.SaveFeeTemplate))))
	http.Handle("PUT /fee-templates/{id}", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.SaveFeeTemplate))))
	http.Handle("GET /fee-templates/{id}/items", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetFeeTemplateItems))))
	http.Handle("POST /fee-templates/{templateId}/items", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.SaveFeeTemplateItem))))
	http.Handle("PUT /fee-template-items/{id}", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.SaveFeeTemplateItem))))
	http.Handle("DELETE /fee-template-items/{id}", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.DeleteFeeTemplateItem))))
	http.Handle("POST /fees/invoices/issue-active-term", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.IssueActiveTermInvoices))))
	http.Handle("GET /students/{id}/invoices", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.GetStudentInvoices))))
	http.Handle("POST /students/{id}/password/reset", auth.Auth(auth.RequireAdmin(http.HandlerFunc(apicfg.ResetStudentPassword))))
	http.Handle("PUT /me/password", auth.Auth(http.HandlerFunc(apicfg.ChangeMyPassword)))
	http.Handle(
		"GET /me/results",
		auth.Auth(http.HandlerFunc(apicfg.GetMyApprovedMarksByTerm)),
	)
	http.Handle(
		"GET /me/results/pdf",
		auth.Auth(http.HandlerFunc(apicfg.DownloadMyResultsPDF)),
	)
	http.Handle(
		"GET /me/fees/summary",
		auth.Auth(http.HandlerFunc(apicfg.GetMyFeeSummary)),
	)
	http.Handle(
		"GET /me/payments",
		auth.Auth(http.HandlerFunc(apicfg.GetMyPayments)),
	)
	http.Handle(
		"POST /me/payments",
		auth.Auth(http.HandlerFunc(apicfg.StartMyPayment)),
	)

	http.Handle(
		"GET /teachers/me",
		auth.Auth(http.HandlerFunc(apicfg.GetTeacherByUserID)),
	)
	http.Handle(
		"GET /teachers/me/assignments",
		auth.Auth(http.HandlerFunc(apicfg.GetMyTeachingAssignments)),
	)
	http.Handle(
		"GET /teachers/me/classes",
		auth.Auth(http.HandlerFunc(apicfg.GetMyAssignedClasses)),
	)
	http.Handle(
		"GET /teachers/me/classes/{classid}/students",
		auth.Auth(http.HandlerFunc(apicfg.GetStudentsInMyAssignedClass)),
	)
	http.Handle(
		"GET /teachers/me/units/{unitid}/students",
		auth.Auth(http.HandlerFunc(apicfg.GetStudentsInMyAssignedUnit)),
	)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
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
	handler := auth.CORS(http.DefaultServeMux)

	log.Printf("server listening on :%s", port)
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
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
