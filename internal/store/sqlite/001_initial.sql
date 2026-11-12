CREATE TABLE locks (
    id INTEGER PRIMARY KEY,
    position INTEGER NOT NULL UNIQUE CHECK (position BETWEEN 1 AND 3),
    prompt TEXT NOT NULL,
    correct_answer TEXT NOT NULL
);

CREATE TABLE sessions (
    id TEXT NOT NULL PRIMARY KEY,
    nickname TEXT NOT NULL,
    started_at INTEGER NOT NULL,
    current_lock_id INTEGER NOT NULL REFERENCES locks (id),
    finished_at INTEGER CHECK (finished_at >= started_at)
);

CREATE TABLE attempts (
    id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions (id),
    lock_id INTEGER NOT NULL REFERENCES locks (id),
    submission_id TEXT NOT NULL,
    answer TEXT NOT NULL,
    is_correct INTEGER NOT NULL CHECK (is_correct IN (0, 1)),
    submitted_at INTEGER NOT NULL,
    UNIQUE (session_id, submission_id)
);

CREATE INDEX attempts_by_session_lock ON attempts (session_id, lock_id, is_correct);

INSERT INTO locks (position, prompt, correct_answer) VALUES
    (1, 'Продолжи ряд 2, 4, 8, … Каждое следующее число вдвое больше предыдущего.', '16'),
    (2, 'Прочитай справа налево слово «ЧЮЛК».', 'ключ'),
    (3, 'Запиши первую и последнюю цифры числа 739 в этом порядке.', '79');

PRAGMA user_version = 1;
