package main

import (
	"bufio"
	"embed"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"alist-subscription/internal/api"
	"alist-subscription/internal/store"
)

//go:embed web/admin.html
var adminHTML string

//go:embed web/index.html
var homeHTML string

//go:embed web/assets
var assetsFS embed.FS

func envDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

// loadDotEnv 读取 KEY=VALUE 配置，不覆盖已经存在的系统环境变量。
func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		index := strings.Index(line, "=")
		if index <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:index])
		value := strings.TrimSpace(line[index+1:])
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

func main() {
	envFile := os.Getenv("ENV_FILE")
	loaded := false
	if envFile != "" {
		if err := loadDotEnv(envFile); err != nil && !os.IsNotExist(err) {
			log.Printf("load env file %s: %v", envFile, err)
		} else {
			loaded = true
		}
	} else {
		for _, candidate := range []string{".env", ".env.local"} {
			if err := loadDotEnv(candidate); err == nil {
				envFile = candidate
				loaded = true
				break
			}
		}
	}
	if loaded {
		log.Printf("loaded env file: %s", envFile)
	}

	addr := flag.String("addr", envDefault("SUB_ADDR", ":8080"), "listen address")
	dbPath := flag.String("db", envDefault("SUB_DB", "subscription.db"), "path to sqlite database file")
	adminUser := flag.String("admin-user", envDefault("SUB_ADMIN_USER", ""), "admin username (can also be set via SUB_ADMIN_USER)")
	adminPass := flag.String("admin-password", envDefault("SUB_ADMIN_PASSWORD", ""), "admin password (can also be set via SUB_ADMIN_PASSWORD)")
	seedDemo := flag.Bool("seed-demo", envBool("SUB_SEED_DEMO", true), "seed a demo plan and site on first run")
	flag.Parse()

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

	uploadDir := envDefault("SUB_UPLOAD_DIR", filepath.Join(filepath.Dir(*dbPath), "app"))
	handler := api.New(st, *adminUser, *adminPass, adminHTML, homeHTML, assetsFS, uploadDir)
	log.Printf("subscription server listening on %s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
