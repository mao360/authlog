package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func init() {
	cmd := exec.Command("goose", "-dir", "migrations", "up")
	cmd.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+os.Getenv("DATABASE_URL"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal("goose: ", err)
	}
}

func main() {
	if err := serve(); err != nil {
		log.Fatal(err)
	}
}

func serve() error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /failed-logins", handler(pool))
	return http.ListenAndServe(":8080", mux)
}

type user struct {
	Username             string `json:"username"`
	UnsuccessfulAttempts int64  `json:"unsuccessful_attempts"`
}

func handler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT username, COUNT(result) AS unsuccessful_attempts
			FROM users
			WHERE result = FALSE
			GROUP BY username
			ORDER BY unsuccessful_attempts DESC
			LIMIT 5;`)
		if err != nil {
			log.Print(err)
			http.Error(w, "failed to load users", http.StatusInternalServerError)
			return
		}

		users, err := pgx.CollectRows(rows, pgx.RowToStructByPos[user])
		if err != nil {
			log.Print(err)
			http.Error(w, "failed to load users", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(users); err != nil {
			log.Print(err)
		}
	}
}
