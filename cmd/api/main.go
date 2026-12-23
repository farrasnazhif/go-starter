package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/farrasnazhif/go-starter/docs"
	"github.com/farrasnazhif/go-starter/internal/database"
	"github.com/farrasnazhif/go-starter/internal/dodo"
	"github.com/farrasnazhif/go-starter/internal/handler"
	"github.com/farrasnazhif/go-starter/internal/mailer"
	"github.com/farrasnazhif/go-starter/internal/repository"
	"github.com/farrasnazhif/go-starter/internal/router"
	"github.com/farrasnazhif/go-starter/internal/service"
)

//	@title			Go Starter API
//	@version		1.0
//	@description	User authentication, profile management, and Dodo Payments billing API

//	@host		localhost:8080
//	@BasePath	/api/v1
//	@schemes	http https

//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				Bearer token (e.g. "Bearer xxx")

func main() {
	addr := getEnv("ADDR", ":8080")
	jwtSecret := getEnv("JWT_SECRET", "your-secret-key")
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")
	env := getEnv("ENV", "development")

	if env == "production" && (jwtSecret == "" || jwtSecret == "your-secret-key") {
		log.Fatal("JWT_SECRET must be set in production")
	}

	// Database
	db, err := database.New(database.Config{
		Addr:         getEnv("DB_ADDR", "postgres://admin:adminpassword@localhost/go-starter?sslmode=disable"),
		MaxOpenConns: 30,
		MaxIdleConns: 30,
		MaxIdleTime:  "15m",
	})
	if err != nil {
		log.Fatal("failed to connect to database:", err)
	}
	defer db.Close()
	log.Println("database connection pool established")

	// Repositories
	userRepo := repository.NewUserRepository(db)
	otpRepo := repository.NewOTPRepository(db)
	billingRepo := repository.NewBillingRepository(db)

	// Dodo Payments
	dodoClient := dodo.NewClient(dodo.Config{
		APIKey:     getEnv("DODO_PAYMENTS_API_KEY", ""),
		WebhookKey: getEnv("DODO_PAYMENTS_WEBHOOK_KEY", ""),
		BaseURL:    getEnv("DODO_PAYMENTS_BASE_URL", "https://test.dodopayments.com"),
		ProductID:  getEnv("DODO_PAYMENTS_PRO_PRODUCT_ID", ""),
		ReturnURL:  getEnv("DODO_PAYMENTS_RETURN_URL", frontendURL+"/billing/success"),
		CancelURL:  getEnv("DODO_PAYMENTS_CANCEL_URL", frontendURL+"/billing/cancel"),
	})

	// Mailer
	m := mailer.NewResend(getEnv("RESEND_API_KEY", ""), getEnv("FROM_EMAIL", "onboarding@resend.dev"))

	// Services
	authSvc := service.NewAuthService(userRepo, otpRepo, m, jwtSecret, env)
	userSvc := service.NewUserService(userRepo)
	billingSvc := service.NewBillingService(billingRepo, userRepo, dodoClient)

	// Handlers
	authHandler := handler.NewAuthHandler(authSvc)
	userHandler := handler.NewUserHandler(userSvc)
	billingHandler := handler.NewBillingHandler(billingSvc)

	// Router
	mux := router.New(router.Config{
		FrontendURL:     frontendURL,
		JWTSecret:       jwtSecret,
		RateLimit:       30,
		RegisterLimit:   5,
		RateLimitWindow: time.Minute,
		EnableSwagger:   env != "production",
	}, authHandler, userHandler, billingHandler, userRepo)

	// Server
	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		WriteTimeout: 30 * time.Second,
		ReadTimeout:  10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	log.Printf("server starting on %s [env=%s]", addr, env)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()

	select {
	case err := <-serverErr:
		log.Fatal(err)
	case <-ctx.Done():
	}
	stop() // a second signal exits immediately

	log.Println("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}
