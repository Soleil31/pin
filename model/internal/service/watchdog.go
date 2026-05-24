package service

import (
	"context"
	"fmt"
	"time"

	"github.com/sirupsen/logrus"

	"thesis/internal/model"
	"thesis/pkg/kie"
)

// Watchdog timings match the production bot so that the tuning described in
// thesis section 2.1.2 (2 min tick, 10 min stale threshold, 2 h timeout)
// is visible and reproducible here.
const (
	watchdogTickInterval   = 2 * time.Minute
	watchdogStaleThreshold = 10 * time.Minute
	watchdogTimeout        = 2 * time.Hour
	watchdogBatchSize      = 10
)

// RunWatchdogLoop is the long-lived goroutine that periodically scans the
// image_generation table for tasks stuck in pending/processing and tries to
// recover them.  Corresponds to the Watchdog pattern in thesis 2.1.2.
func (s *service) RunWatchdogLoop(ctx context.Context) {
	ticker := time.NewTicker(watchdogTickInterval)
	defer ticker.Stop()

	s.logger.Info("watchdog: starting generation watchdog loop")

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("watchdog: stopping generation watchdog loop")
			return
		case <-ticker.C:
			s.processStaleGenerations(ctx)
		}
	}
}

func (s *service) processStaleGenerations(ctx context.Context) {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	stale, err := s.repo.ListStalePendingGenerations(opCtx, watchdogStaleThreshold, watchdogBatchSize)
	if err != nil {
		s.logger.WithError(err).Error("watchdog: failed to list stale generations")
		return
	}
	if len(stale) == 0 {
		return
	}
	s.logger.WithField("count", len(stale)).Info("watchdog: processing stale generations")

	for _, gen := range stale {
		s.recoverGeneration(opCtx, gen)
	}
}

// recoverGeneration mirrors the production recovery strategy in narrowed form:
//
//  1. If the task exceeded the 2-hour timeout → mark failed.
//  2. Otherwise query KIE for the real state.
//  3. If KIE reports success → store the result URL and mark ready.
//  4. If KIE reports failure → increment retry_count; when retry budget is
//     exhausted, mark the generation as finally failed.
func (s *service) recoverGeneration(ctx context.Context, gen model.StalePendingGeneration) {
	log := s.logger.WithFields(logrus.Fields{
		"task_id":     gen.TaskID,
		"retry_count": gen.RetryCount,
		"age":         time.Since(gen.CreatedAt).Round(time.Second).String(),
	})

	if time.Since(gen.CreatedAt) > watchdogTimeout {
		msg := fmt.Sprintf("timeout: generation exceeded %s", watchdogTimeout)
		_ = s.repo.UpdateGenerationStatus(ctx, gen.TaskID, model.ImageGenerationStatusFailed, &msg)
		log.Warn("watchdog: task exceeded timeout threshold, marked failed")
		return
	}

	resp, err := kie.QueryTask(ctx, s.cfg.NanobananaToken, gen.TaskID)
	if err != nil {
		log.WithError(err).Debug("watchdog: query task failed, will retry later")
		return
	}
	if resp.Data == nil || !resp.Data.IsCompleted() {
		log.Debug("watchdog: task still processing")
		return
	}

	if resp.Data.IsFailed() {
		if err := s.repo.IncrementGenerationRetryCount(ctx, gen.TaskID); err != nil {
			log.WithError(err).Error("watchdog: increment retry count failed")
			return
		}
		if gen.RetryCount+1 >= model.MaxGenerationRetries {
			msg := fmt.Sprintf("kie reported failure after %d retries: %s", gen.RetryCount+1, resp.Data.Error)
			_ = s.repo.UpdateGenerationStatus(ctx, gen.TaskID, model.ImageGenerationStatusFailed, &msg)
			log.Warn("watchdog: max retries exceeded, marked failed")
			return
		}
		msg := fmt.Sprintf("kie reported failure, will retry: %s", resp.Data.Error)
		_ = s.repo.UpdateGenerationStatus(ctx, gen.TaskID, model.ImageGenerationStatusPending, &msg)
		log.Info("watchdog: marked pending for retry")
		return
	}

	if resp.Data.IsSuccess() && resp.Data.HasResult() {
		_ = s.repo.UpdateGenerationStatus(ctx, gen.TaskID, model.ImageGenerationStatusReady, nil)
		log.Info("watchdog: recovered successful task")
		return
	}

	log.Warn("watchdog: task in unexpected state")
}
