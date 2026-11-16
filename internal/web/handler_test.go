package web_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"lockbylock/internal/game"
	"lockbylock/internal/store/sqlite"
	"lockbylock/internal/web"
)

func TestSubmitAnswerRedirectsToFeedback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.sqlite")
	model, handler := openGame(t, path)
	cases := []struct {
		name        string
		answer      string
		wantMessage string
		wantCount   int
	}{
		{name: "wrong answer", answer: "12", wantMessage: "Неверный ответ.", wantCount: 1},
		{name: "significant zero", answer: "016", wantMessage: "Неверный ответ.", wantCount: 1},
		{name: "empty after trimming", answer: " \t ", wantMessage: "Введи ответ, чтобы открыть замок."},
		{name: "correct with spaces", answer: " 16 ", wantMessage: "Замок 2", wantCount: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cookie := startSession(t, handler, "Маша")
			form := answerForm(t, model, cookie, tc.answer)
			location := redirectLocation(t, request(handler, http.MethodPost, "/attempts", form, cookie))
			assertPage(t, request(handler, http.MethodGet, location, nil, cookie), tc.wantMessage)
			assertAttemptCount(t, path, cookie.Value, tc.wantCount)
		})
	}
}

func TestAttemptWithoutSessionExplainsHowToContinue(t *testing.T) {
	_, handler := openGame(t, filepath.Join(t.TempDir(), "game.sqlite"))
	posted := request(handler, http.MethodPost, "/attempts", url.Values{"answer": {"16"}}, nil)
	location := redirectLocation(t, posted)
	assertPage(t, request(handler, http.MethodGet, location, nil, nil), "Сессия недоступна. Начни новую игру.")
}

func TestMalformedFormUsesErrorPage(t *testing.T) {
	_, handler := openGame(t, filepath.Join(t.TempDir(), "game.sqlite"))
	r := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader("nickname=%zz"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || w.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.Contains(w.Body.String(), "Не удалось прочитать форму") {
		t.Errorf("response = %d %q, want an HTML error page with status 400", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestCompleteGameAndRejectPreviousLockForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.sqlite")
	model, handler := openGame(t, path)
	if location := redirectLocation(t, request(handler, http.MethodGet, "/result", nil, nil)); location != "/" {
		t.Fatalf("result without session redirects to %q, want /", location)
	}
	cookie := startSession(t, handler, "Маша")
	if location := redirectLocation(t, request(handler, http.MethodGet, "/result", nil, cookie)); location != "/play" {
		t.Fatalf("unfinished result redirects to %q, want /play", location)
	}
	submit := func(form url.Values) string {
		t.Helper()
		return redirectLocation(t, request(handler, http.MethodPost, "/attempts", form, cookie))
	}
	submit(answerForm(t, model, cookie, "12"))
	firstLock := answerForm(t, model, cookie, "16")
	location := submit(firstLock)
	assertPage(t, request(handler, http.MethodGet, location, nil, cookie), "Замок 2")
	location = submit(firstLock)
	assertPage(t, request(handler, http.MethodGet, location, nil, cookie), "Эта форма устарела.")
	assertAttemptCount(t, path, cookie.Value, 2)

	location = submit(answerForm(t, model, cookie, " КЛЮЧ "))
	assertPage(t, request(handler, http.MethodGet, location, nil, cookie), "Замок 3")
	lastLock := answerForm(t, model, cookie, "79")
	if location = submit(lastLock); location != "/result" {
		t.Fatalf("correct final answer redirects to %q, want /result", location)
	}
	assertPage(t, request(handler, http.MethodGet, location, nil, cookie), "Все замки открыты!")
	if location = submit(lastLock); location != "/play?feedback=stale" {
		t.Fatalf("final answer replay redirects to %q, want stale form feedback", location)
	}
	location = redirectLocation(t, request(handler, http.MethodGet, location, nil, cookie))
	assertPage(t, request(handler, http.MethodGet, location, nil, cookie), "Эта форма устарела.")

	result, err := model.Result(t.Context(), cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	if result.Attempts != 4 || result.Errors != 1 || result.FinishedAt == 0 || result.DurationSeconds() < 0 {
		t.Errorf("unexpected result: %+v", result)
	}
	session, err := model.Session(t.Context(), cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	if !session.Finished || session.Lock.Position != 3 {
		t.Errorf("session finished = %t, lock = %d, want finished at lock 3", session.Finished, session.Lock.Position)
	}
}

func TestSessionPersistenceAndFormReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.sqlite")
	var first, second *http.Cookie
	var form url.Values
	t.Run("before restart", func(t *testing.T) {
		model, handler := openGame(t, path)
		first = startSession(t, handler, "Маша")
		form = answerForm(t, model, first, "12")
		redirectLocation(t, request(handler, http.MethodPost, "/attempts", form, first))
		location := redirectLocation(t, request(handler, http.MethodPost, "/attempts", form, first))
		assertPage(t, request(handler, http.MethodGet, location, nil, first), "Эта форма устарела.")
		second = startSession(t, handler, "Маша")
		if first.Value == second.Value {
			t.Fatal("reused previous session ID")
		}
		location = redirectLocation(t, request(handler, http.MethodPost, "/attempts", form, second))
		assertPage(t, request(handler, http.MethodGet, location, nil, second), "Эта форма устарела.")
	})
	if first == nil || second == nil {
		t.Fatal("both sessions must start before reopening the database")
	}
	model, handler := openGame(t, path)
	assertPage(t, request(handler, http.MethodGet, "/", nil, first), "Продолжить игру")
	assertPage(t, request(handler, http.MethodGet, "/play", nil, first), "Замок 1")
	assertAttemptCount(t, path, first.Value, 1)
	assertAttemptCount(t, path, second.Value, 0)

	fresh := answerForm(t, model, first, "12")
	redirectLocation(t, request(handler, http.MethodPost, "/attempts", fresh, first))
	assertAttemptCount(t, path, first.Value, 2)
}

func openGame(t *testing.T, path string) (*game.Game, http.Handler) {
	t.Helper()
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	model := game.New(store)
	return model, web.NewHandler(model)
}

func startSession(t *testing.T, handler http.Handler, nickname string) *http.Cookie {
	t.Helper()
	response := request(handler, http.MethodPost, "/sessions", url.Values{"nickname": {nickname}}, nil)
	if location := redirectLocation(t, response); location != "/play" {
		t.Fatalf("start redirects to %q, want /play", location)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected session cookie attributes: %v", cookies)
	}
	return cookies[0]
}

func answerForm(t *testing.T, model *game.Game, cookie *http.Cookie, answer string) url.Values {
	t.Helper()
	session, err := model.Session(t.Context(), cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	form := session.NewSubmission()
	return url.Values{
		"answer":        {answer},
		"submission_id": {form.ID},
		"session_key":   {form.SessionKey},
		"lock_position": {strconv.Itoa(form.LockPosition)},
	}
}

func request(handler http.Handler, method, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func redirectLocation(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	location := response.Header().Get("Location")
	if response.Code != http.StatusSeeOther || location == "" {
		t.Fatalf("got status %d and location %q, want redirect with status 303", response.Code, location)
	}
	return location
}

func assertPage(t *testing.T, response *httptest.ResponseRecorder, message string) {
	t.Helper()
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), message) {
		t.Fatalf("got status %d, want 200 with %q in the page", response.Code, message)
	}
}

func assertAttemptCount(t *testing.T, path, sessionID string, want int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM attempts WHERE session_id = ?`, sessionID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("attempt count = %d, want %d", count, want)
	}
}
