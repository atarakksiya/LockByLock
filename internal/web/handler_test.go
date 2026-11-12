package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"lockbylock/internal/web"
)

func TestSubmitAnswerRedirectsToFeedback(t *testing.T) {
	handler := web.NewHandler()
	cases := []struct {
		name   string
		answer string
		want   string
	}{
		{name: "wrong answer", answer: "12", want: "Неверный ответ."},
		{name: "significant zero", answer: "016", want: "Неверный ответ."},
		{name: "empty after trimming", answer: " \t ", want: "Введи ответ, чтобы открыть замок."},
		{name: "correct with spaces", answer: " 16 ", want: "Замок открыт!"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"answer": {tc.answer}}
			post := httptest.NewRequest(http.MethodPost, "/attempts", strings.NewReader(form.Encode()))
			post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			redirect := httptest.NewRecorder()
			handler.ServeHTTP(redirect, post)
			if redirect.Code != http.StatusSeeOther {
				t.Fatalf("POST status = %d, want %d", redirect.Code, http.StatusSeeOther)
			}

			page := httptest.NewRecorder()
			get := httptest.NewRequest(http.MethodGet, redirect.Header().Get("Location"), nil)
			handler.ServeHTTP(page, get)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), tc.want) {
				t.Errorf("GET status = %d, want 200 with %q in the page", page.Code, tc.want)
			}
		})
	}
}
