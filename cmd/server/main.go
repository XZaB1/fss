package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/XZaB1/fss/internal/config"
	"github.com/XZaB1/fss/internal/db"
	"github.com/XZaB1/fss/internal/handlers"
	"github.com/XZaB1/fss/internal/repository"
	"github.com/XZaB1/fss/internal/storage"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DSN())
	if err != nil {
		log.Fatalf("connect to db: %v", err)
	}
	defer pool.Close()
	log.Println("connected to PostgreSQL")

	st, err := storage.NewLocal(cfg.UploadDir)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}
	log.Printf("upload dir: %s", cfg.UploadDir)


	repo := repository.New(pool)
	h := handlers.NewFileHandler(repo, st)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	h.Routes(r)

	fs := http.FileServer(http.Dir("./web"))
	r.Handle("/*", fs)

	log.Printf("listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, r); err != nil {
		log.Fatalf("server: %v", err)
	}
}