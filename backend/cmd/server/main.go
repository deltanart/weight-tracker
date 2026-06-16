package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"weight-tracker/internal/db"
	"weight-tracker/internal/handlers"
)

//go:embed all:frontend/dist
var staticFS embed.FS

func main() {
	godotenv.Load()

	database, dialect, err := db.Open()
	if err != nil {
		log.Fatalf("db.Open: %v", err)
	}
	defer database.Close()

	rh := handlers.NewRecordHandler(database, dialect)
	ih := handlers.NewImportHandler(database, dialect)
	ph := handlers.NewProfileHandler(database, dialect)
	bh := handlers.NewBloodPressureHandler(database, dialect)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Post("/api/records", rh.HandleAddRecord)
	r.Get("/api/records", rh.HandleGetRecords)
	r.Get("/api/records/recent", rh.HandleGetRecentRecords)
	r.Get("/api/settings/records", rh.HandleGetSettingsRecords)
	r.Get("/api/profile", ph.HandleGetProfile)
	r.Put("/api/profile", ph.HandleUpdateProfile)
	r.Post("/api/bloodpressure", bh.HandleAddRecord)
	r.Get("/api/bloodpressure", bh.HandleGetRecords)
	r.Post("/api/bloodpressure/import", bh.HandleImport)
	r.Get("/api/bloodpressure/template", bh.HandleDownloadTemplate)
	r.Post("/api/import", ih.HandleImport)
	r.Get("/api/template", ih.HandleDownloadTemplate)

	// Astro generates graph/index.html and settings/index.html; redirect bare paths.
	r.Get("/graph", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/graph/", http.StatusMovedPermanently)
	})
	r.Get("/settings", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/settings/", http.StatusMovedPermanently)
	})
	r.Get("/bloodpressure", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/bloodpressure/", http.StatusMovedPermanently)
	})

	sub, err := fs.Sub(staticFS, "frontend/dist")
	if err != nil {
		log.Fatalf("fs.Sub: %v", err)
	}
	r.Handle("/*", http.FileServer(http.FS(sub)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Serve HTTP/2 cleartext (h2c) so HTTP/2 works without TLS; HTTP/1.1
	// clients fall back transparently.
	srv := &http.Server{
		Addr:    ":" + port,
		Handler: h2c.NewHandler(r, &http2.Server{}),
	}

	log.Printf("listening on :%s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}
