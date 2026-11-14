package game

import "strings"

type Lock struct {
	ID            int
	Position      int
	Prompt        string
	correctAnswer string
}

type AnswerResult string

const (
	AnswerEmpty     AnswerResult = "empty"
	AnswerIncorrect AnswerResult = "incorrect"
	AnswerCorrect   AnswerResult = "correct"
	AnswerFinished  AnswerResult = "finished"
)

func NewLock(id, position int, prompt, correctAnswer string) Lock {
	return Lock{
		ID:            id,
		Position:      position,
		Prompt:        prompt,
		correctAnswer: correctAnswer,
	}
}

func (lock Lock) checkAnswer(answer string) AnswerResult {
	if answer == "" {
		return AnswerEmpty
	}
	if strings.EqualFold(answer, lock.correctAnswer) {
		return AnswerCorrect
	}
	return AnswerIncorrect
}
