package main

import (
	"embed"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"alist-subscription/internal/api"
	"alist-subscription/internal/store"
)

//go:embed web/admin.html
var adminHTML string

//go:embed web/assets
var assetsFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "subscription.db", "path to sqlite database file")
	adminUser := flag.String("admin-user", "", "admin username (can also be set via SUB_ADMIN_USER)")
	adminPass := flag.String("admin-password", "", "admin password (can also be set via SUB_ADMIN_PASSWORD)")
	seedDemo := flag.Bool("seed-demo", true, "seed a demo plan and site on first run")
	flag.Parse()

	if *adminUser == "" {
		*adminUser = os.Getenv("SUB_ADMIN_USER")
	}
	if *adminPass == "" {
		*adminPass = os.Getenv("SUB_ADMIN_PASSWORD")
	}
	if *adminUser == "" {
		*adminUser = "admin"
	}
	if *adminPass == "" {
		*adminPass = "admin123"
		log.Println("warning: using default admin password 'admin123', set -admin-password or SUB_ADMIN_PASSWORD in production")
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if err := st.EnsureAdminPassword(*adminPass); err != nil {
		log.Printf("ensure admin password: %v", err)
	}

	if *seedDemo {
		if err := st.SeedDemo(); err != nil {
			log.Printf("seed demo: %v", err)
		}
	}

	uploadDir := filepath.Join(filepath.Dir(*dbPath), "app")
	handler := api.New(st, *adminUser, *adminPass, adminHTML, assetsFS, uploadDir)
	log.Printf("subscription server listening on %s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}

