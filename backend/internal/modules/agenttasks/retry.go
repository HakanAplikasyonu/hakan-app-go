package agenttasks

// Hata yönetimi (sözleşme §11, göç 000265): biten bir Luca aktarımında ofisin
// iki çıkışı var.
//
//   - "Tekrar dene" (Retry): görev yeniden sıraya girer. Yalnızca Luca'nın
//     hiç almadığı dosyalar yeniden bekler; Luca'nın aldığı (ok) ya da kısmen
//     aldığı (imported_count > 0) dosya yeniden gönderilmez.
//   - "Elle yap" (ManualComplete): kullanıcı aynı dosyaları Luca'ya kendisi
//     yükler (OfficeFile ile indirir) ve "elle tamamlandı" der. Luca'nın
//     almadığı dosyalar "manual" olur, fiş aktarımları "aktarıldı" sayılır;
//     görev bir daha denenmez, aynı belgeler ikinci kez gönderilmez.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Retry puts a failed or partial Luca export back in the queue. Files Luca
// took (wholly or partly) stay as they are; a file it did not take waits
// again and its journal transfer is reopened. Refused (ErrState) for a
// task that is not a finished export, one closed by the office, one whose
// period has another open export of one of its kinds, or one with nothing
// left to send.
func (s *Service) Retry(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	if r.ErrorCode.String == CodeHelperDidNotTake && !r.ClaimedAt.Valid {
		// "Yardımcı almadı": the task never reached the helper, it has no
		// files; it only queues again.
		if _, err := s.q.RequeueUntakenAgentTask(ctx, db.RequeueUntakenAgentTaskParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) || isUniqueViolation(err) {
			return Task{}, ErrState
		} else if err != nil {
			return Task{}, err
		}
		return s.Get(ctx, sc, id)
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.RequeueAgentTask(ctx, db.RequeueAgentTaskParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) || isUniqueViolation(err) {
			return ErrState
		} else if err != nil {
			return err
		}
		if _, err := q.ResetAgentTaskFilesForRetry(ctx, db.ResetAgentTaskFilesForRetryParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
		}); err != nil {
			return err
		}
		files, err := q.ListTaskFilesOfTask(ctx, db.ListTaskFilesOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		pending := 0
		for _, f := range files {
			if f.Status != FilePending {
				continue
			}
			pending++
			if !f.TransferID.Valid {
				continue
			}
			if _, err := q.ReopenLucaWebTransfer(ctx, db.ReopenLucaWebTransferParams{
				OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: f.TransferID.Int64,
			}); err != nil {
				return err
			}
		}
		if pending == 0 {
			// Luca took every file (at least partly): nothing to send again.
			return ErrState
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// ManualComplete records that the office uploaded the export's remaining
// files to Luca by hand. Files Luca did not take become "manual"; their
// journal transfers are imported, so the same documents are never sent
// again; the task is not retried.
func (s *Service) ManualComplete(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	// Yardımcı görevi üstlendiyse (Luca'ya yazıyor olabilir) elle kapatılmaz.
	if r.Kind == KindBulkExport && helperHolds(r.Status) {
		return Task{}, ErrTaskRunning
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.ManualCompleteAgentTask(ctx, db.ManualCompleteAgentTaskParams{
			UserID: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		files, err := q.MarkAgentTaskFilesManual(ctx, db.MarkAgentTaskFilesManualParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
		})
		if err != nil {
			return err
		}
		done := map[int64]bool{}
		for _, f := range files {
			if !f.TransferID.Valid || done[f.TransferID.Int64] {
				continue
			}
			done[f.TransferID.Int64] = true
			if _, err := q.ManualFinishLucaWebTransfer(ctx, db.ManualFinishLucaWebTransferParams{
				CompletedBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: f.TransferID.Int64,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, ErrState) {
		// Yarış: okumadan sonra yardımcı görevi üstlendiyse açık hata.
		if cur, rerr := s.row(ctx, sc, id); rerr == nil && cur.Kind == KindBulkExport && helperHolds(cur.Status) {
			return Task{}, ErrTaskRunning
		}
	}
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// helperHolds: the helper claimed the task and may be writing to Luca.
func helperHolds(status string) bool {
	return status == StatusClaimed || status == StatusWaitingUser || status == StatusRunning
}

// PrepareManual builds the files of a queued Luca export that no helper
// took yet, so the office can download them and upload them to Luca by hand
// (Luca otomatik aktarımı henüz açık değil). The same builder and double
// export guard as the helper's claim; the files are built once, whoever
// comes first (MarkAgentTaskFilesBuilt locks the row). The task stays
// queued: a helper may still take it, or the office closes it with
// ManualComplete after uploading. A task whose files exist is returned as
// is; one the helper holds is refused (ErrTaskRunning).
func (s *Service) PrepareManual(ctx context.Context, sc Scope, id uuid.UUID) (Task, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if r.Kind != KindBulkExport {
		return Task{}, ErrState
	}
	if helperHolds(r.Status) {
		return Task{}, ErrTaskRunning
	}
	if r.Status != StatusQueued || r.ClaimedAt.Valid {
		return s.Get(ctx, sc, id)
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		built, err := s.markFilesBuilt(ctx, q, sc, r)
		if err != nil || !built {
			return err
		}
		return s.buildFiles(ctx, q, sc, r, 0, false, false)
	})
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, id)
}

// OfficeFile returns a file of a Luca export for the office to upload by
// hand ("Elle yap"): any status, unlike the agent download (File).
func (s *Service) OfficeFile(ctx context.Context, sc Scope, id, file uuid.UUID) (FileRef, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return FileRef{}, err
	}
	f, err := s.q.GetAgentTaskFile(ctx, db.GetAgentTaskFileParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Uuid: file})
	if errors.Is(err, pgx.ErrNoRows) {
		return FileRef{}, ErrNotFound
	}
	if err != nil {
		return FileRef{}, err
	}
	return FileRef{Name: f.Name, ContentType: f.ContentType, SHA256: f.Sha256, StorageKey: f.StorageKey, Size: f.Size}, nil
}

// isUniqueViolation: an open export of the same period and kind took the
// slot (trigger trg_agent_tasks_bulk_open_kinds, migration 000302).
func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
