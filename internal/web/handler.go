package web

import (
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"

	"lockbylock/internal/game"
)

//go:embed static/game.css templates/*.html
var assets embed.FS

const sessionCookie = "lockbylock_session"

type controller struct {
	game  *game.Game
	pages *template.Template
}

type homePage struct {
	Continue      bool
	NicknameError bool
}

type lockPage struct {
	Position   int
	Prompt     string
	Nickname   string
	Error      string
	Opened     bool
	Submission game.Submission
}

func NewHandler(model *game.Game) http.Handler {
	c := controller{
		game:  model,
		pages: template.Must(template.ParseFS(assets, "templates/*.html")),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", c.home)
	mux.HandleFunc("POST /sessions", c.start)
	mux.HandleFunc("GET /play", c.play)
	mux.HandleFunc("POST /attempts", c.submitAnswer)
	mux.Handle("GET /static/game.css", http.FileServerFS(assets))
	return mux
}

func (c controller) home(w http.ResponseWriter, r *http.Request) {
	_, err := c.game.Session(r.Context(), sessionID(r))
	if err != nil && !errors.Is(err, game.ErrSessionNotFound) {
		internalError(w, err)
		return
	}
	c.render(w, "home.html", homePage{
		Continue:      err == nil,
		NicknameError: r.URL.Query().Get("feedback") == "nickname",
	})
}

func (c controller) start(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	id, err := c.game.Start(r.Context(), r.PostForm.Get("nickname"))
	if errors.Is(err, game.ErrInvalidNickname) {
		http.Redirect(w, r, "/?feedback=nickname", http.StatusSeeOther)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/play", http.StatusSeeOther)
}

func (c controller) play(w http.ResponseWriter, r *http.Request) {
	session, err := c.game.Session(r.Context(), sessionID(r))
	if errors.Is(err, game.ErrSessionNotFound) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	page := lockPage{
		Position: session.Lock.Position,
		Prompt:   session.Lock.Prompt,
		Nickname: session.Nickname,
		Opened:   session.LockOpened,
	}
	if !page.Opened {
		page.Submission = session.NewSubmission()
	}
	switch feedback := r.URL.Query().Get("feedback"); {
	case feedback == "stale":
		page.Error = "Эта форма устарела. Показано текущее состояние игры."
	case !page.Opened && feedback == string(game.AnswerEmpty):
		page.Error = "Введи ответ, чтобы открыть замок."
	case !page.Opened && feedback == string(game.AnswerIncorrect):
		page.Error = "Неверный ответ. Попробуй ещё раз."
	}
	c.render(w, "lock.html", page)
}

func (c controller) submitAnswer(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	position, _ := strconv.Atoi(r.PostForm.Get("lock_position"))
	form := game.Submission{
		ID:           r.PostForm.Get("submission_id"),
		SessionKey:   r.PostForm.Get("session_key"),
		LockPosition: position,
	}
	result, err := c.game.Submit(r.Context(), sessionID(r), form, r.PostForm.Get("answer"))
	switch {
	case errors.Is(err, game.ErrSessionNotFound):
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case errors.Is(err, game.ErrStaleForm):
		http.Redirect(w, r, "/play?feedback=stale", http.StatusSeeOther)
	case err != nil:
		internalError(w, err)
	case result == game.AnswerCorrect:
		http.Redirect(w, r, "/play", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/play?feedback="+string(result), http.StatusSeeOther)
	}
}

func sessionID(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
		return false
	}
	return true
}

func (c controller) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := c.pages.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("Ошибка вывода страницы: %v", err)
	}
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("Ошибка обработки запроса: %v", err)
	http.Error(w, "Не удалось загрузить или сохранить игру. Попробуй ещё раз.", http.StatusInternalServerError)
}
