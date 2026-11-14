UPDATE sessions
SET current_lock_id = (SELECT id FROM locks WHERE position = 2)
WHERE finished_at IS NULL
  AND current_lock_id = (SELECT id FROM locks WHERE position = 1)
  AND EXISTS (
      SELECT 1 FROM attempts
      WHERE session_id = sessions.id AND lock_id = sessions.current_lock_id AND is_correct = 1
  );

PRAGMA user_version = 2;
