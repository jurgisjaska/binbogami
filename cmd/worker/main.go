package main

import (
	"fmt"
	"log"
	"log/slog"

	"github.com/hibiken/asynq"
	"github.com/jurgisjaska/binbogami/internal"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	"github.com/jurgisjaska/binbogami/internal/queue"
	"github.com/jurgisjaska/binbogami/internal/service/extraction"
	"github.com/jurgisjaska/binbogami/internal/service/extraction/ai"
	"github.com/jurgisjaska/binbogami/internal/service/extraction/ocr"
	ls "github.com/jurgisjaska/binbogami/internal/service/log"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
)

// Worker service processes asynchronous background tasks via Redis and Asynq,
// including Tesseract OCR and Gemini AI extraction.

func main() {
	log.Println("starting worker service")

	config, err := internal.CreateConfig()
	if err != nil {
		log.Fatalln("configuration load failure")
	}

	logger := slog.New(ls.CreateLoki(config.Loki))
	logger = logger.With("service", "_").WithGroup(ls.GroupSystem)
	slog.SetDefault(logger)
	slog.Info("starting worker service")
	defer slog.Warn("stopping worker service")

	auditlog := slog.New(ls.CreateLoki(config.Loki))
	auditlog = auditlog.With("service", "worker").WithGroup(ls.GroupAudit)

	database, err := internal.ConnectDatabase(config.Database)
	if err != nil {
		slog.Error("database connection failure", "error", err, "group", "system")
		log.Fatalln("database connection failure")
	}
	defer func() { _ = database.Close() }()

	server := asynq.NewServer(
		asynq.RedisClientOpt{
			Addr:     fmt.Sprintf("%s:%d", config.Redis.Connection.Hostname, config.Redis.Connection.Port),
			Username: config.Redis.Connection.Username,
			Password: config.Redis.Connection.Password,
		},
		asynq.Config{
			Concurrency: config.Redis.Concurrency,
			Logger:      ls.CreateAsynq(auditlog),
		},
	)

	// S3-compatible object storage (SeaweedFS)
	s3Storage := storage.CreateS3(config.Storage, auditlog)

	// Tesseract OCR engine
	tesseract := ocr.CreateTesseract(auditlog)
	defer func() { _ = tesseract.Close() }()

	extractors := map[string]extraction.Extractor{
		receiptdb.ProcessorOCR: tesseract,
	}

	// Gemini AI engine
	gemini, err := ai.CreateGemini(ai.ModelGemini35FlashLite, config.GenAI, auditlog)
	if err != nil {
		slog.Error("gemini initialization failure", "error", err)
	} else {
		extractors[receiptdb.ProcessorAI] = gemini
	}

	extractorService := extraction.CreateService(database, s3Storage, auditlog, extractors)

	mux := asynq.NewServeMux()
	queue.CreateQueue(mux, extractorService, auditlog)

	if err := server.Run(mux); err != nil {
		log.Fatalf("could not run server: %v", err)
	}
}
