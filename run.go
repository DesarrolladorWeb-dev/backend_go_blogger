package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	db      *pgxpool.Pool
	words   []string
	origin  = getenv("ALLOWED_ORIGIN", "*")
	lima, _ = time.LoadLocation("America/Lima")
	epoch   = time.Date(2026, 1, 1, 0, 0, 0, 0, lima)
)

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	ctx := context.Background()
	var err error
	db, err = pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	rows, err := db.Query(ctx, "SELECT word FROM words ORDER BY id")
	if err != nil {
		log.Fatal(err)
	}
	for rows.Next() {
		var w string
		rows.Scan(&w)
		words = append(words, w)
	}
	rows.Close()
	if len(words) == 0 {
		log.Fatal("no hay palabras: ejecuta schema.sql")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/daily", daily)
	mux.HandleFunc("POST /api/guess", guess)
	mux.HandleFunc("POST /api/result", saveResult)
	mux.HandleFunc("GET /api/leaderboard", leaderboard)

	log.Println("escuchando en :" + getenv("PORT", "8080"))
	log.Fatal(http.ListenAndServe(":"+getenv("PORT", "8080"), cors(mux)))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func dayIndex() int {
	n := time.Now().In(lima)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, lima)
	return int(today.Sub(epoch).Hours() / 24)
}

func answer() string { return words[dayIndex()%len(words)] }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func daily(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]int{"day": dayIndex() + 1})
}

func normalize(s string) []rune {
	s = strings.ToLower(strings.TrimSpace(s))
	rep := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u")
	return []rune(rep.Replace(s))
}

func evaluate(ans, g []rune) []string {
	res := make([]string, 5)
	left := map[rune]int{}
	for i := range g {
		if g[i] == ans[i] {
			res[i] = "correct"
		} else {
			left[ans[i]]++
		}
	}
	for i := range g {
		if res[i] == "correct" {
			continue
		}
		if left[g[i]] > 0 {
			res[i] = "present"
			left[g[i]]--
		} else {
			res[i] = "absent"
		}
	}
	return res
}

func guess(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Guess   string `json:"guess"`
		Attempt int    `json:"attempt"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		writeJSON(w, 400, map[string]string{"error": "solicitud inválida"})
		return
	}
	g := normalize(req.Guess)
	if len(g) != 5 {
		writeJSON(w, 400, map[string]string{"error": "deben ser 5 letras"})
		return
	}
	for _, c := range g {
		if !(c >= 'a' && c <= 'z') && c != 'ñ' {
			writeJSON(w, 400, map[string]string{"error": "solo letras"})
			return
		}
	}
	ans := answer()
	res := evaluate([]rune(ans), g)
	solved := string(g) == ans
	out := map[string]any{"result": res, "solved": solved}
	if !solved && req.Attempt >= 6 {
		out["answer"] = ans
	}
	writeJSON(w, 200, out)
}

func saveResult(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlayerID string `json:"player_id"`
		Nickname string `json:"nickname"`
		Attempts int    `json:"attempts"`
		Solved   bool   `json:"solved"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil ||
		len(req.PlayerID) < 8 || len(req.PlayerID) > 64 || req.Attempts < 1 || req.Attempts > 6 {
		writeJSON(w, 400, map[string]string{"error": "solicitud inválida"})
		return
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = "Anónimo"
	}
	if rn := []rune(nick); len(rn) > 16 {
		nick = string(rn[:16])
	}
	_, err := db.Exec(r.Context(),
		`INSERT INTO results (player_id, nickname, day, attempts, solved)
		 VALUES ($1,$2,$3,$4,$5) ON CONFLICT (player_id, day) DO NOTHING`,
		req.PlayerID, nick, dayIndex()+1, req.Attempts, req.Solved)
	if err != nil {
		log.Println(err)
		writeJSON(w, 500, map[string]string{"error": "no se pudo guardar"})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func leaderboard(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(r.Context(),
		`SELECT nickname, attempts FROM results
		 WHERE day=$1 AND solved ORDER BY attempts, created_at LIMIT 20`, dayIndex()+1)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "error"})
		return
	}
	defer rows.Close()
	type row struct {
		Nickname string `json:"nickname"`
		Attempts int    `json:"attempts"`
	}
	list := []row{}
	for rows.Next() {
		var x row
		rows.Scan(&x.Nickname, &x.Attempts)
		list = append(list, x)
	}
	writeJSON(w, 200, list)
}