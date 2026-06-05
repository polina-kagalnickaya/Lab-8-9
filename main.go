package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"newyear-app/internal/cache"
	"newyear-app/internal/config"
	"newyear-app/internal/handler"
	"newyear-app/internal/middleware"
	"newyear-app/internal/oauth"
	"newyear-app/internal/queue"
	"newyear-app/internal/repository"
	"newyear-app/internal/service"
	"newyear-app/internal/storage"
	"newyear-app/internal/templates"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	log.Println("🎄 Starting New Year Wishes App 2026...")

	// Загрузка конфигурации
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Failed to load config:", err)
	}

	// Подключение к MongoDB
	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://admin:admin123@localhost:27017"
	}
	mongoDB := os.Getenv("MONGO_DB")
	if mongoDB == "" {
		mongoDB = "newyear_app"
	}

	mongoClient, err := mongo.Connect(context.Background(), options.Client().ApplyURI(mongoURI))
	if err != nil {
		log.Fatal("Failed to connect to MongoDB:", err)
	}
	defer mongoClient.Disconnect(context.Background())
	log.Println("✅ Connected to MongoDB")

	db := mongoClient.Database(mongoDB)

	// Подключение к Redis
	redisCache, err := cache.NewRedisCache(cfg.RedisHost, cfg.RedisPort, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Println("⚠️ Redis connection failed, continuing without cache:", err)
		redisCache = nil
	} else {
		log.Println("✅ Connected to Redis")
		defer redisCache.Close()
	}

	// Подключение к RabbitMQ (опционально)
	var rabbitClient *queue.RabbitMQClient
	var eventPublisher *queue.EventPublisher
	var eventConsumer *queue.EventConsumer

	rabbitHost := os.Getenv("RABBITMQ_HOST")
	if rabbitHost == "" {
		rabbitHost = "localhost"
	}
	rabbitPort := os.Getenv("RABBITMQ_PORT")
	if rabbitPort == "" {
		rabbitPort = "5672"
	}
	rabbitUser := os.Getenv("RABBITMQ_USER")
	if rabbitUser == "" {
		rabbitUser = "student"
	}
	rabbitPass := os.Getenv("RABBITMQ_PASS")
	if rabbitPass == "" {
		rabbitPass = "student_secure_rabbit_pass"
	}

	rabbitClient, err = queue.NewRabbitMQClient(rabbitHost, rabbitPort, rabbitUser, rabbitPass)
	if err != nil {
		log.Println("⚠️ RabbitMQ connection failed, events will be disabled:", err)
		rabbitClient = nil
	} else {
		log.Println("✅ Connected to RabbitMQ")
		defer rabbitClient.Close()

		if err := rabbitClient.DeclareInfrastructure(); err != nil {
			log.Println("⚠️ Failed to declare RabbitMQ infrastructure:", err)
		} else {
			eventPublisher = queue.NewEventPublisher(rabbitClient)

			// Настройка email сервиса для consumer
			smtpHost := os.Getenv("SMTP_HOST")
			smtpPort := os.Getenv("SMTP_PORT")
			smtpUser := os.Getenv("SMTP_USER")
			smtpPass := os.Getenv("SMTP_PASS")
			smtpFrom := os.Getenv("SMTP_FROM")
			if smtpFrom == "" {
				smtpFrom = smtpUser
			}

			if smtpHost != "" && smtpUser != "" && smtpPass != "" {
				emailService := queue.NewEmailService(smtpHost, smtpPort, smtpUser, smtpPass, smtpFrom)
				eventConsumer = queue.NewEventConsumer(rabbitClient, emailService, redisCache)

				// Запуск consumer в горутине
				go func() {
					if err := eventConsumer.Start(); err != nil {
						log.Println("⚠️ Failed to start event consumer:", err)
					}
				}()
				log.Println("✅ Event consumer started")
			} else {
				log.Println("⚠️ SMTP not configured, email sending disabled")
			}
		}
	}

	// Подключение к MinIO (опционально)
	var minioClient *storage.MinioClient
	minioEndpoint := os.Getenv("MINIO_ENDPOINT")
	if minioEndpoint == "" {
		minioEndpoint = "localhost:9000"
	}
	minioAccessKey := os.Getenv("MINIO_ACCESS_KEY")
	if minioAccessKey == "" {
		minioAccessKey = "minio_admin"
	}
	minioSecretKey := os.Getenv("MINIO_SECRET_KEY")
	if minioSecretKey == "" {
		minioSecretKey = "minio_secure_password_change_in_prod"
	}
	minioBucket := os.Getenv("MINIO_BUCKET")
	if minioBucket == "" {
		minioBucket = "newyear-files"
	}
	minioUseSSL := os.Getenv("MINIO_USE_SSL") == "true"

	if minioEndpoint != "" {
		minioClient, err = storage.NewMinioClient(storage.MinioConfig{
			Endpoint:   minioEndpoint,
			AccessKey:  minioAccessKey,
			SecretKey:  minioSecretKey,
			BucketName: minioBucket,
			UseSSL:     minioUseSSL,
		})
		if err != nil {
			log.Println("⚠️ MinIO connection failed, file upload disabled:", err)
			minioClient = nil
		} else {
			log.Println("✅ Connected to MinIO")
		}
	}

	// Инициализация репозиториев
	userRepo := repository.NewUserRepository(db)
	wishRepo := repository.NewWishRepository(db)
	var fileRepo *repository.FileRepository
	if minioClient != nil {
		fileRepo = repository.NewFileRepository(db)
	}

	// Инициализация сервисов
	authService := service.NewAuthService(
		userRepo,
		redisCache,
		eventPublisher,
		cfg.JWTSecret,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
		cfg.ProfileCacheTTL,
	)
	log.Println("✅ Auth service initialized")

	wishService := service.NewWishService(wishRepo, redisCache, cfg.WishesCacheTTL)
	log.Println("✅ Wish service initialized")

	var fileService *service.FileService
	if fileRepo != nil && minioClient != nil && redisCache != nil {
		maxFileSize := int64(10 << 20) // 10MB default
		fileService = service.NewFileService(fileRepo, minioClient, redisCache, maxFileSize)
		log.Println("✅ File service initialized")
	}

	// OAuth провайдеры
	yandexProvider := oauth.NewYandexProvider(cfg.YandexClientID, cfg.YandexClientSecret, cfg.YandexCallbackURL)
	oauthService := service.NewOAuthService(userRepo, redisCache, authService, yandexProvider)
	log.Println("✅ OAuth service initialized")

	// Инициализация хендлеров
	authHandler := handler.NewAuthHandler(authService, oauthService)
	wishHandler := handler.NewWishHandler(wishService)
	var fileHandler *handler.FileHandler
	if fileService != nil {
		fileHandler = handler.NewFileHandler(fileService)
	}
	authMiddleware := middleware.NewAuthMiddleware(authService)

	// Настройка HTML страниц
	pageHandlers := templates.NewPageHandlers(authService, wishService)

	// Настройка роутера chi
	r := chi.NewRouter()

	// Middleware
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.RealIP)

	// Health checks для Kubernetes
	r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		ready := true
		if redisCache != nil {
			if err := redisCache.GetClient().Ping(redisCache.GetContext()).Err(); err != nil {
				ready = false
			}
		}
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Not ready"))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Инфо эндпоинт
	r.Get("/info", handler.InfoHandler)

	// HTML страницы
	r.Get("/", pageHandlers.HomePageHandler)
	r.Get("/login", pageHandlers.LoginPageHandler)
	r.Get("/register", pageHandlers.RegisterPageHandler)
	r.Get("/public", pageHandlers.PublicWishesPageHandler)
	r.Get("/profile-page", pageHandlers.ProfilePageHandler)
	r.Get("/forgot-password", pageHandlers.ForgotPasswordPageHandler)
	r.Get("/reset-password", pageHandlers.ResetPasswordPageHandler)

	// Auth endpoints
	r.Post("/auth/register", authHandler.Register)
	r.Post("/auth/login", authHandler.Login)
	r.Get("/auth/oauth/yandex", authHandler.YandexAuth)
	r.Get("/auth/oauth/yandex/callback", authHandler.YandexCallback)
	r.Post("/auth/forgot-password", authHandler.ForgotPassword)
	r.Post("/auth/reset-password", authHandler.ResetPassword)
	
	// Protected auth routes
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				authMiddleware.Authenticate(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r)
				})(w, r)
			})
		})
		r.Get("/auth/whoami", authHandler.Whoami)
		r.Get("/auth/profile", authHandler.GetProfile)
		r.Put("/auth/profile", authHandler.UpdateProfile)
	})

	// Wishes endpoints (с middleware)
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				authMiddleware.Authenticate(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r)
				})(w, r)
			})
		})
		r.Get("/wishes", wishHandler.GetAllWishes)
		r.Get("/wishes/{id}", wishHandler.GetWishByID)
		r.Post("/wishes", wishHandler.CreateWish)
		r.Put("/wishes/{id}", wishHandler.UpdateWish)
		r.Delete("/wishes/{id}", wishHandler.DeleteWish)
	})

	// Files endpoints (если включены)
	if fileHandler != nil {
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					authMiddleware.Authenticate(func(w http.ResponseWriter, r *http.Request) {
						next.ServeHTTP(w, r)
					})(w, r)
				})
			})
			r.Post("/files/upload", fileHandler.UploadFile)
			r.Get("/files/{id}", fileHandler.GetFile)
			r.Delete("/files/{id}", fileHandler.DeleteFile)
		})
	}

	// Logout
	r.Post("/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "access_token", Value: "", MaxAge: -1, Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "refresh_token", Value: "", MaxAge: -1, Path: "/auth/refresh"})
		http.Redirect(w, r, "/", http.StatusFound)
	})
	
	r.Post("/logout-all", func(w http.ResponseWriter, r *http.Request) {
		// Временно без middleware для простоты
		w.WriteHeader(http.StatusOK)
	})

	// Запуск сервера
	port := cfg.ServerPort
	if port == "" {
		port = "4200"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		log.Printf("🚀 Server starting on http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("🛑 Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("✅ Server exited gracefully")
}