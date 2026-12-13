package main

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	db      *pgxpool.Pool
	words   = map[string][]string{}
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

func normalize(s string) []rune {
	s = strings.ToLower(strings.TrimSpace(s))
	rep := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u")
	return []rune(rep.Replace(s))
}

func main() {
	ctx := context.Background()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("falta DATABASE_URL")
	}

	var err error
	db, err = pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	rows, err := db.Query(ctx, "SELECT country, word FROM words ORDER BY id")
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var c, w string
		if err := rows.Scan(&c, &w); err != nil {
			log.Fatal(err)
		}
		c = strings.ToLower(strings.TrimSpace(c))
		nw := string(normalize(w))
		if c != "" && len([]rune(nw)) == 5 {
			words[c] = append(words[c], nw)
		}
	}
	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
	if len(words) == 0 {
		log.Fatal("no hay palabras válidas")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/countries", countries)
	mux.HandleFunc("GET /api/daily", daily)
	mux.HandleFunc("POST /api/guess", guess)
	mux.HandleFunc("POST /api/result", saveResult)
	mux.HandleFunc("GET /api/leaderboard", leaderboard)
	mux.HandleFunc("GET /api/rank", rank)

	port := getenv("PORT", "8080")
	log.Println("escuchando en :" + port)
	log.Fatal(http.ListenAndServe(":"+port, cors(mux)))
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

func hasCountry(country string) bool {
	c := strings.ToLower(strings.TrimSpace(country))
	return len(words[c]) > 0
}

// Selecciona palabra determinística por día o pseudo-aleatoria por ronda (seed > 0)
func answer(country string, seed int) (string, bool) {
	c := strings.ToLower(strings.TrimSpace(country))
	ws := words[c]
	if len(ws) == 0 {
		return "", false
	}
	if seed <= 0 {
		idx := dayIndex() % len(ws)
		if idx < 0 {
			idx += len(ws)
		}
		return ws[idx], true
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(c))
	idx := (int(h.Sum32()) + dayIndex()*31 + seed*97) % len(ws)
	if idx < 0 {
		idx += len(ws)
	}
	return ws[idx], true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func bad(w http.ResponseWriter, msg string) {
	writeJSON(w, 400, map[string]string{"error": msg})
}

func countries(w http.ResponseWriter, r *http.Request) {
	list := make([]string, 0, len(words))
	for c, ws := range words {
		if len(ws) > 0 {
			list = append(list, c)
		}
	}
	sort.Strings(list)
	writeJSON(w, 200, map[string]any{"countries": list})
}

func daily(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]int{"day": dayIndex() + 1})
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
		Country string `json:"country"`
		Seed    int    `json:"seed"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		bad(w, "solicitud inválida")
		return
	}
	country := strings.ToLower(strings.TrimSpace(req.Country))
	ans, ok := answer(country, req.Seed)
	if !ok {
		bad(w, "país no disponible")
		return
	}
	g := normalize(req.Guess)
	if len(g) != 5 {
		bad(w, "deben ser 5 letras")
		return
	}
	for _, c := range g {
		if !(c >= 'a' && c <= 'z') && c != 'ñ' {
			bad(w, "solo letras")
			return
		}
	}
	ansRunes := []rune(ans)
	res := evaluate(ansRunes, g)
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
		Country  string `json:"country"`
		Attempts int    `json:"attempts"`
		Solved   bool   `json:"solved"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil ||
		len(req.PlayerID) < 8 || len(req.PlayerID) > 64 || req.Attempts < 1 || req.Attempts > 6 {
		bad(w, "solicitud inválida")
		return
	}
	country := strings.ToLower(strings.TrimSpace(req.Country))
	if !hasCountry(country) {
		bad(w, "país no disponible")
		return
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = "Anónimo"
	}
	if rn := []rune(nick); len(rn) > 16 {
		nick = string(rn[:16])
	}
	// Si ya jugó hoy, actualiza su apodo o mejora sus intentos si resolvió en menos pasos
	_, err := db.Exec(r.Context(),
		`INSERT INTO results (player_id, nickname, country, day, attempts, solved)
		 VALUES ($1,$2,$3,$4,$5,$6)
		 ON CONFLICT (player_id, country, day)
		 DO UPDATE SET
		   nickname = EXCLUDED.nickname,
		   attempts = LEAST(results.attempts, EXCLUDED.attempts)`,
		req.PlayerID, nick, country, dayIndex()+1, req.Attempts, req.Solved)
	if err != nil {
		log.Println(err)
		writeJSON(w, 500, map[string]string{"error": "no se pudo guardar"})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func leaderboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	country := strings.ToLower(strings.TrimSpace(q.Get("country")))
	if !hasCountry(country) {
		bad(w, "país no disponible")
		return
	}
	rows, err := db.Query(r.Context(),
		`SELECT nickname, attempts, player_id=$3 FROM results
		 WHERE day=$1 AND country=$2 AND solved ORDER BY attempts ASC, created_at ASC LIMIT 20`,
		dayIndex()+1, country, q.Get("player_id"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "error"})
		return
	}
	defer rows.Close()
	type row struct {
		Nickname string `json:"nickname"`
		Attempts int    `json:"attempts"`
		Me       bool   `json:"me"`
	}
	list := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.Nickname, &x.Attempts, &x.Me); err == nil {
			list = append(list, x)
		}
	}
	writeJSON(w, 200, list)
}

func rank(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	country := strings.ToLower(strings.TrimSpace(q.Get("country")))
	if !hasCountry(country) {
		bad(w, "país no disponible")
		return
	}
	var pos, total int
	err := db.QueryRow(r.Context(),
		`SELECT s.pos, s.total FROM (
		   SELECT player_id,
		          ROW_NUMBER() OVER (ORDER BY attempts ASC, created_at ASC) AS pos,
		          COUNT(*) OVER () AS total
		   FROM results WHERE day=$1 AND country=$2 AND solved
		 ) s WHERE s.player_id=$3`,
		dayIndex()+1, country, q.Get("player_id")).Scan(&pos, &total)
	if err != nil {
		writeJSON(w, 200, map[string]int{"rank": 0, "total": 0})
		return
	}
	writeJSON(w, 200, map[string]int{"rank": pos, "total": total})
}
