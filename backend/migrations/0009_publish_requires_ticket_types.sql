-- 券種が 0 件のイベントは公開できない。受付期間の検証（events_validate_ticket_periods）と同じく、
-- 公開状態を書き込む UPDATE の中で券種を数えるので、券種の削除と競合しても 0 件のまま公開にはならない。
-- 作成（INSERT）の時点では券種は必ず 0 件のため、公開での作成は API が入力だけで拒む。
CREATE TRIGGER events_require_ticket_types BEFORE UPDATE OF publication_status ON events
WHEN NEW.publication_status = 'published'
BEGIN
  SELECT RAISE(ABORT, 'ticket_types_required') WHERE NOT EXISTS (
    SELECT 1 FROM ticket_types t WHERE t.event_id = NEW.id
  );
END;
