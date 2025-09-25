package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/db"
	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/env"
	"gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/store"

	"github.com/golang-migrate/migrate/v4"
	instana "github.com/instana/go-sensor"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	minioService "gitlab.osdev.cloud/f19/vlo/be/bank-account-svc/internal/minio"
	"go.uber.org/zap"

	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

//	@title	API Documentation

// @securityDefinitions.apikey	UserIDHeader
// @in							header
// @name						X-Identity-Id
// @description				User ID passed via custom header
func main() {
	args := os.Args
	cmd := "serve"
	if len(args) > 1 {
		cmd = args[1]
	}

	switch cmd {
	case "serve":
		startApp()
	case "migrate":
		runMigrations()
	default:
		log.Fatalf("Unknown command: %s", cmd)
	}
}

func startApp() {
	cfg := config{
		port: env.GetInt("PORT", 4000),
		db: dbConfig{
			dsn:          env.GetString("DB_DSN", ""),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 30),
			maxIdleTime:  env.GetString("DB_MAX_IDLE_TIME", "15m"),
			maxLifetime:  env.GetString("DB_MAX_LIFETIME", "0m"),
		},
		redisCfg: redisConfig{
			addr:      env.GetString("REDIS_ADDR", "localhost:6379"),
			addresses: env.GetString("REDIS_ADDRESSES", ""),
			username:  env.GetString("REDIS_USERNAME", ""),
			password:  env.GetString("REDIS_PASSWORD", ""),
		},
		env:     env.GetString("ENV", "development"),
		version: env.GetString("SERVICE_VERSION", "1.0.0"),
		kafkaCfg: kafkaConfig{
			brokers: strings.Split(env.GetString("KAFKA_BROKERS", "localhost:9092"), ","),
		},
		fileSvcCfg: fileSvcConfig{
			baseURL: env.GetString("FILE_SVC_BASE_URL", "http://localhost:8080"),
			timeout: time.Duration(env.GetInt("FILE_SVC_TIMEOUT_SECONDS", 30)) * time.Second,
		},
		minIOCfg: minIOConfig{
			BucketName:      env.GetString("MINIO_BUCKET_NAME", "vlo"),
			Endpoint:        env.GetString("MINIO_ENDPOINT", "localhost:9000"),
			AccessKeyID:     env.GetString("MINIO_ACCESS_KEY", "minioadmin"),
			SecretAccessKey: env.GetString("MINIO_SECRET_KEY", "minioadmin"),
			UseSSL:          env.GetBool("MINIO_USE_SSL", false),
		},
	}

	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	if cfg.env == "production" {
		instana.InitCollector(&instana.Options{
			Service:           "bank-account-svc",
			EnableAutoProfile: true,
			Tracer:            instana.TracerOptions{},
		})
		logger.Info("Instana collector initialized")
	}

	db, err := db.New(
		cfg.db.dsn,
		cfg.db.maxOpenConns,
		cfg.db.maxIdleConns,
		cfg.db.maxIdleTime,
		cfg.db.maxLifetime,
	)
	if err != nil {
		logger.Fatal(err)
	}
	defer db.Close()
	logger.Info("database connection pool established")

	addresses := []string{cfg.redisCfg.addr}
	if cfg.redisCfg.addr != "" {
		addresses = strings.Split(cfg.redisCfg.addresses, ",")
	}

	redisCluster := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs:    addresses,
		Username: cfg.redisCfg.username,
		Password: cfg.redisCfg.password,
	})

	defer redisCluster.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := redisCluster.Ping(ctx).Err(); err != nil {
		logger.Fatalf("failed to connect to Redis: %v", err)
	} else {
		logger.Info("Redis cache connection established")
	}

	store := store.NewStorage(db)

	kafkaWriter := &kafka.Writer{
		Addr:         kafka.TCP(cfg.kafkaCfg.brokers...),
		RequiredAcks: kafka.RequireAll,
	}
	defer kafkaWriter.Close()

	httpClient := &http.Client{
		Timeout: cfg.fileSvcCfg.timeout,
	}

	minioClient, err := minio.New(cfg.minIOCfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.minIOCfg.AccessKeyID, cfg.minIOCfg.SecretAccessKey, ""),
		Secure: cfg.minIOCfg.UseSSL,
	})
	if err != nil {
		logger.Fatal("failed to initialize MinIO client:", err)
	} else {
		logger.Info("MinIO client initialized")
	}

	minioService := minioService.NewService(minioClient, cfg.minIOCfg.BucketName)

	app := &application{
		config:       cfg,
		store:        store,
		redisCluster: redisCluster,
		logger:       logger,
		kafkaWriter:  kafkaWriter,
		httpClient:   httpClient,
		minioService: minioService,
	}

	mux := app.mount()

	if err := app.run(mux); err != nil {
		logger.Fatalw("server exited with error", "error", err)
	}

}

func runMigrations() {
	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	dbAddr := env.GetString("DB_DSN", "")
	if dbAddr == "" {
		logger.Fatal("DB_DSN environment variable is required for migrations")
	}

	logger.Infof("running migrations on: %s", dbAddr)

	m, err := migrate.New("file://cmd/migrate/migrations", dbAddr)
	if err != nil {
		logger.Fatal("failed to init migrate:", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		logger.Fatal("migration failed:", err)
	}

	logger.Info("migrations applied successfully")
}
