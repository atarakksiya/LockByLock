package web

import (
	"embed"
	"html/template"
	"log"
	"net/http"

	"lockbylock/internal/game"
)

//go:embed static/game.css templates/lock.html
var assets embed.FS

type controller struct {
	lock game.Lock
	page *template.Template
}

type lockPage struct {
	Position int
	Prompt   string
	Error    string
	Opened   bool
}

func NewHandler() http.Handler {
	c := controller{
		lock: game.FirstLock(),
		page: template.Must(template.ParseFS(assets, "templates/lock.html")),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", c.play)
	mux.HandleFunc("GET /play", c.play)
	mux.HandleFunc("POST /attempts", c.submitAnswer)
	mux.Handle("GET /static/game.css", http.FileServerFS(assets))
	return mux
}

func (c controller) play(w http.ResponseWriter, r *http.Request) {
	page := lockPage{Position: c.lock.Position, Prompt: c.lock.Prompt}
	// In the prototype, feedback selects a view without storing game progress.
	switch game.AnswerResult(r.URL.Query().Get("feedback")) {
	case game.AnswerEmpty:
		page.Error = "Введи ответ, чтобы открыть замок."
	case game.AnswerIncorrect:
		page.Error = "Неверный ответ. Попробуй ещё раз."
	case game.AnswerCorrect:
		page.Opened = true
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.page.Execute(w, page); err != nil {
		log.Printf("Ошибка вывода страницы замка: %v", err)
	}
}

func (c controller) submitAnswer(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать ответ.", http.StatusBadRequest)
		return
	}

	result := c.lock.CheckAnswer(r.PostForm.Get("answer"))
	http.Redirect(w, r, "/play?feedback="+string(result), http.StatusSeeOther)
}
