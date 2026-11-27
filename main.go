package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"time"
	"unicode/utf8"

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
	mux.HandleFunc("GET /reports/failed-logins", failedLoginRanking(pool))
	mux.HandleFunc("POST /login-attempts", recordLoginAttempt(pool))
	return http.ListenAndServe(":8080", mux)
}

type userFailureCount struct {
	Username       string `json:"username"`
	FailedAttempts int64  `json:"failed_attempts"`
}

type loginAttempt struct {
	Username    string    `json:"username"`
	Succeeded   *bool     `json:"succeeded,string"`
	OperationID string    `json:"operation_id"`
	AttemptedAt time.Time `json:"attempted_at"`
}

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func failedLoginRanking(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT username, COUNT(result) AS failed_attempts
			FROM login_attempts
			WHERE result = FALSE
			GROUP BY username
			ORDER BY failed_attempts DESC
			LIMIT 5;`)
		if err != nil {
			log.Print(err)
			http.Error(w, "failed to load login ranking", http.StatusInternalServerError)
			return
		}
		ranking, err := pgx.CollectRows(rows, pgx.RowToStructByPos[userFailureCount])
		if err != nil {
			log.Print(err)
			http.Error(w, "failed to load login ranking", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(ranking); err != nil {
			log.Print(err)
		}
	}
}

func recordLoginAttempt(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var attempt loginAttempt
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&attempt); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "invalid login attempt", http.StatusBadRequest)
			return
		}
		if !uuidPattern.MatchString(attempt.OperationID) {
			http.Error(w, "operation_id must be a UUID", http.StatusBadRequest)
			return
		}
		if attempt.Username == "" || utf8.RuneCountInString(attempt.Username) > 50 || attempt.Succeeded == nil || attempt.AttemptedAt.IsZero() {
			http.Error(w, "expected username (1-50 characters), succeeded and attempted_at", http.StatusBadRequest)
			return
		}

		tag, err := pool.Exec(r.Context(), `
			INSERT INTO login_attempts (id, username, result, entered_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO NOTHING`, attempt.OperationID, attempt.Username, *attempt.Succeeded, attempt.AttemptedAt)
		if err != nil {
			log.Print(err)
			http.Error(w, "failed to save login attempt", http.StatusInternalServerError)
			return
		}

		if tag.RowsAffected() == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
}
