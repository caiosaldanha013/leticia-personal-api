package main

import (
	"log"
	"net/http"
	"net/url"
	"os"

	"leticia-personal/backend/internal/app"
	"leticia-personal/backend/internal/database"
)

func main() {
	db, dbPath, err := database.Open()
	if err != nil {
		log.Fatalf("erro ao abrir banco: %v", err)
	}
	defer db.Close()

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8080"
	}

	srv := app.NewServer(db)
	log.Printf("Leticia Personal API usando PostgreSQL: %s", redactDSN(dbPath))
	log.Printf("Servidor em http://localhost:%s", port)

	if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
		log.Fatalf("erro no servidor: %v", err)
	}
}

func redactDSN(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	parsed.User = url.UserPassword(parsed.User.Username(), "xxxxx")
	return parsed.String()
}
