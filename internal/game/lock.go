package game

import "strings"

type Lock struct {
	Position      int
	Prompt        string
	correctAnswer string
}

type AnswerResult string

const (
	AnswerEmpty     AnswerResult = "empty"
	AnswerIncorrect AnswerResult = "incorrect"
	AnswerCorrect   AnswerResult = "correct"
)

func FirstLock() Lock {
	return Lock{
		Position:      1,
		Prompt:        "Продолжи ряд 2, 4, 8, … Каждое следующее число вдвое больше предыдущего.",
		correctAnswer: "16",
	}
}

func (lock Lock) CheckAnswer(answer string) AnswerResult {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return AnswerEmpty
	}
	if strings.EqualFold(answer, lock.correctAnswer) {
		return AnswerCorrect
	}
	return AnswerIncorrect
}
