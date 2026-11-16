package web

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"lockbylock/internal/game"
)

//go:embed static/game.css templates/*.html
var assets embed.FS

const (
	sessionCookie    = "lockbylock_session"
	staleFormMessage = "Эта форма устарела. Показано текущее состояние игры."
)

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
	Notice     string
	Submission game.Submission
}

type resultPage struct {
	Nickname string
	Duration string
	Attempts int
	Errors   int
	Notice   string
}

type historyRow struct {
	Nickname     string
	StartedAt    string
	StartedAtISO string
	Status       string
	Attempts     int
	Duration     string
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
	mux.HandleFunc("GET /result", c.result)
	mux.HandleFunc("GET /history", c.history)
	mux.HandleFunc("GET /stats", c.statistics)
	mux.Handle("GET /static/game.css", http.FileServerFS(assets))
	return mux
}

func (c controller) home(w http.ResponseWriter, r *http.Request) {
	session, err := c.game.Session(r.Context(), sessionID(r))
	if err != nil && !errors.Is(err, game.ErrSessionNotFound) {
		internalError(w, err)
		return
	}
	c.render(w, "home.html", homePage{
		Continue:      err == nil && !session.Finished,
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
	feedback := r.URL.Query().Get("feedback")
	if session.Finished {
		location := "/result"
		if feedback == "stale" {
			location += "?feedback=stale"
		}
		http.Redirect(w, r, location, http.StatusSeeOther)
		return
	}
	page := lockPage{
		Position:   session.Lock.Position,
		Prompt:     session.Lock.Prompt,
		Nickname:   session.Nickname,
		Submission: session.NewSubmission(),
	}
	switch feedback {
	case "stale":
		page.Notice = staleFormMessage
	case string(game.AnswerEmpty):
		page.Error = "Введи ответ, чтобы открыть замок."
	case string(game.AnswerIncorrect):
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
	case result == game.AnswerFinished:
		http.Redirect(w, r, "/result", http.StatusSeeOther)
	case result == game.AnswerCorrect:
		http.Redirect(w, r, "/play", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/play?feedback="+string(result), http.StatusSeeOther)
	}
}

func (c controller) result(w http.ResponseWriter, r *http.Request) {
	result, err := c.game.Result(r.Context(), sessionID(r))
	switch {
	case errors.Is(err, game.ErrSessionNotFound):
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case errors.Is(err, game.ErrGameInProgress):
		http.Redirect(w, r, "/play", http.StatusSeeOther)
	case err != nil:
		internalError(w, err)
	default:
		page := resultPage{
			Nickname: result.Nickname,
			Duration: formatDuration(result.DurationSeconds()),
			Attempts: result.Attempts,
			Errors:   result.Errors,
		}
		if r.URL.Query().Get("feedback") == "stale" {
			page.Notice = staleFormMessage
		}
		c.render(w, "result.html", page)
	}
}

func (c controller) history(w http.ResponseWriter, r *http.Request) {
	entries, err := c.game.History(r.Context())
	if err != nil {
		internalError(w, err)
		return
	}
	rows := make([]historyRow, 0, len(entries))
	for _, entry := range entries {
		startedAt := time.Unix(entry.StartedAt, 0).Local()
		row := historyRow{
			Nickname:     entry.Nickname,
			StartedAt:    startedAt.Format("02.01.2006 15:04:05"),
			StartedAtISO: startedAt.Format(time.RFC3339),
			Attempts:     entry.Attempts,
		}
		if entry.DurationSeconds == nil {
			row.Status = fmt.Sprintf("Доступен замок %d", entry.LockPosition)
			row.Duration = "—"
		} else {
			row.Status = "Завершено"
			row.Duration = formatDuration(*entry.DurationSeconds)
		}
		rows = append(rows, row)
	}
	c.render(w, "history.html", rows)
}

func formatDuration(seconds int64) string {
	switch {
	case seconds >= 3600:
		return fmt.Sprintf("%d ч %d мин %d с", seconds/3600, seconds%3600/60, seconds%60)
	case seconds >= 60:
		return fmt.Sprintf("%d мин %d с", seconds/60, seconds%60)
	default:
		return fmt.Sprintf("%d с", seconds)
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
