package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// writeJSON serializa v em memoria, seta Content-Length e escreve de uma
// vez. Evita a resposta sair com Transfer-Encoding: chunked, que o cliente
// HTTP minimo do app PS4 nao decodifica.
func writeJSON(w http.ResponseWriter, status int, v any) {
	buf, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "erro serializando resposta", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(buf)))
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// writeText responde texto puro com Content-Length (o http.Error do stdlib
// tambem seta, mas assim fica explicito para o cliente do PS4).
func writeText(w http.ResponseWriter, status int, msg string) {
	body := []byte(msg + "\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// humanSize formata bytes para as paginas e o log (1.5 MB, 3.0 GB...).
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit && exp < 3 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}
