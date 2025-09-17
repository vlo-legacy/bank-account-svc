package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/docs"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/consts"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/env"
	"gitlab.osdev.cloud/f19/vlo/be/spam-evaluator-svc/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	instana "github.com/instana/go-sensor"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"

	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type application struct {
	config       config
	store        store.Storage
	logger       *zap.SugaredLogger
	wg           sync.WaitGroup
	redisCluster *redis.ClusterClient
	kafkaWriter  *kafka.Writer
	httpClient   *http.Client
}

type config struct {
	port       int
	db         dbConfig
	env        string
	version    string
	redisCfg   redisConfig
	kafkaCfg   kafkaConfig
	fileSvcCfg fileSvcConfig
}

type redisConfig struct {
	addr      string
	addresses string
	username  string
	password  string
}

type dbConfig struct {
	dsn          string
	maxOpenConns int
	maxIdleConns int
	maxIdleTime  string
	maxLifetime  string
}

type kafkaConfig struct {
	brokers []string
}

type fileSvcConfig struct {
	baseURL string
	timeout time.Duration
}

func (cf *config) getAddr() string {
	return fmt.Sprintf(":%d", cf.port)
}

func (app *application) mount() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	if app.config.env == "production" {
		r.Use(instanaChiMiddleware)
	}

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{env.GetString("CORS_ALLOWED_ORIGIN", "*")},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300, // Maximum value not ignored by any of major browsers
	}))

	// Set a timeout value on the request context (ctx), that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(middleware.Timeout(60 * time.Second))

	docsURL := fmt.Sprintf("%s/swagger/doc.json", app.config.getAddr())
	r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL(docsURL)))

	r.Get("/health", app.healthCheckHandler)

	r.Route("/v1", func(r chi.Router) {
		r.Use(app.UserContextMiddleware)

		r.Route("/bank", func(r chi.Router) {
			r.Get("/", app.getBanksHandler)
		})

		r.Route("/bank-account-blacklist", func(r chi.Router) {
			r.Post("/", app.WithActionLog("createBankAccountBlacklist")(app.createBankAccountBlacklistHandler))
			r.Post("/simple", app.WithActionLog("createBankAccountBlacklistSimple")(app.createBankAccountBlacklistSimpleHandler))
			r.Get("/", app.WithActionLog("getBlackAccountBlacklist")(app.getBankAccountBlacklistHandler))
		})

		// Moderator-only endpoints
		r.Route("/cms", func(r chi.Router) {
			r.Get("/banks", app.getBanksHandler)
			r.Post("/banks", app.WithActionLog("createBank")(app.createBankHandler))
			r.Get("/banks/{id}", app.getBankHandler)
			r.Put("/banks/{id}", app.WithActionLog("updateBank")(app.updateBankHandler))
			r.Patch("/banks/{id}", app.patchBankHandler)
			r.Delete("/banks/{id}", app.WithActionLog("deleteBank")(app.deleteBankHandler))

			r.Route("/bank-account-blacklist", func(r chi.Router) {
				r.Patch("/accept-spam", app.WithActionLog("acceptSpamRequest")(app.acceptSpamRequestHandler))
				r.Patch("/reject-spam", app.WithActionLog("rejectSpamRequest")(app.rejectSpamRequestHandler))

				r.Post("/create", app.WithActionLog("createAdminBankBlacklist")(app.createAdminBankBlacklistHandler))
			})
		})
	})

	return r
}

func (app *application) run(mux http.Handler) error {
	// Docs
	docs.SwaggerInfo.Version = app.config.version

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var handler http.Handler

	if app.config.env == "production" {
		handler = instana.TracingHandlerFunc(
			instana.NewSensor("spam-evaluator-svc"),
			"/",
			func(w http.ResponseWriter, r *http.Request) {
				mux.ServeHTTP(w, r)
			},
		)
	} else {
		handler = mux
	}

	srv := &http.Server{
		Addr:         app.config.getAddr(),
		Handler:      handler,
		WriteTimeout: time.Second * 30,
		ReadTimeout:  time.Second * 10,
		IdleTimeout:  time.Minute,
	}

	shutdown := make(chan error)

	// Handle shutdown signal
	go app.handleShutdown(srv, cancel, shutdown)

	app.startKafkaConsumers(ctx)

	app.logger.Infow("server has started", "addr", app.config.getAddr(), "env", app.config.env)

	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	err = <-shutdown
	if err != nil {
		return err
	}

	app.logger.Infow("server has stopped", "addr", app.config.getAddr(), "env", app.config.env)

	return nil
}

func (app *application) handleShutdown(srv *http.Server, cancel context.CancelFunc, done chan<- error) {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	s := <-quit

	app.logger.Infow("signal caught", "signal", s.String())

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	// Stop HTTP server
	if err := srv.Shutdown(shutdownCtx); err != nil {
		done <- err
		return
	}

	// Cancel background workers
	cancel()

	app.logger.Infow("completing background tasks", "addr", app.config.getAddr(), "env", app.config.env)

	// Blocking until the background goroutines have finished.
	app.wg.Wait()

	done <- nil
}

func (app *application) startKafkaConsumers(ctx context.Context) {
	topicHandlers := map[string]func(context.Context, kafka.Message) error{
		// consts.PHONE_SEARCH_TOPIC:    app.handlePhoneSearchMessage,
		// consts.RECOMPUTE_SCORE_TOPIC: app.handleRecomputeScoreMessage,
	}

	for topic, handler := range topicHandlers {
		topic := topic
		handler := handler
		app.background(func() {
			app.consumeKafkaTopic(ctx, topic, handler)
		})
	}
}

func (app *application) consumeKafkaTopic(ctx context.Context, topic string, handler func(context.Context, kafka.Message) error) {
	groupID := fmt.Sprintf("%s-%s", consts.SERVICE_NAME, topic)

	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers: app.config.kafkaCfg.brokers,
		Topic:   topic,
		GroupID: groupID,
	})

	defer r.Close()
	app.logger.Infow("Kafka consumer started", "topic", topic)

	for {
		m, err := r.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				app.logger.Infow("Kafka consumer stopped", "topic", topic)
				return
			}
			app.logger.Errorw("Kafka read error", "err", err)
			continue
		}

		if err := handler(ctx, m); err != nil {
			app.logger.Errorw("handler failed", "topic", topic, "err", err)
			// Optionally: DLQ or retry
		}
	}
}
