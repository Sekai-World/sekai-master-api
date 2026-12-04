package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
)

type fakeStartupSyncer struct {
	cancel context.CancelFunc // invoked by SyncAll when set

	interrupted    []string
	interruptedErr error
	recoverErr     error
	syncErr        error

	inspectCalls int
	recoverCalls int
	syncCalls    int
	pollCalls    int
	pollInterval time.Duration
}

func (f *fakeStartupSyncer) InterruptedRegions(context.Context) ([]string, error) {
	f.inspectCalls++
	return f.interrupted, f.interruptedErr
}

func (f *fakeStartupSyncer) RecoverInterruptedSync(context.Context) ([]string, error) {
	f.recoverCalls++
	return f.interrupted, f.recoverErr
}

func (f *fakeStartupSyncer) SyncAll(context.Context) error {
	f.syncCalls++
	if f.cancel != nil {
		f.cancel()
	}
	return f.syncErr
}

func (f *fakeStartupSyncer) RunPollLoop(_ context.Context, interval time.Duration) {
	f.pollCalls++
	f.pollInterval = interval
}

func TestRunStartupSync(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name          string
		opts          startupSyncOptions
		fake          fakeStartupSyncer
		cancelInSync  bool
		wantInspect   int
		wantRecover   int
		wantSync      int
		wantPoll      int
		wantPollEvery time.Duration
	}{
		{
			name:          "recovery off, auto sync ok polls",
			opts:          startupSyncOptions{AutoSync: true, PollIntervalSeconds: 30, RegionCount: 2},
			wantSync:      1,
			wantPoll:      1,
			wantPollEvery: 30 * time.Second,
		},
		{
			name:        "inspect error continues to sync and poll",
			opts:        startupSyncOptions{RecoverInterrupted: true, AutoSync: true, PollIntervalSeconds: 5},
			fake:        fakeStartupSyncer{interruptedErr: boom},
			wantInspect: 1, wantSync: 1, wantPoll: 1, wantPollEvery: 5 * time.Second,
		},
		{
			name:        "inspect cancelled stops",
			opts:        startupSyncOptions{RecoverInterrupted: true, AutoSync: true, PollIntervalSeconds: 5},
			fake:        fakeStartupSyncer{interruptedErr: context.Canceled},
			wantInspect: 1,
		},
		{
			name:        "no interrupted regions continues",
			opts:        startupSyncOptions{RecoverInterrupted: true, AutoSync: true, PollIntervalSeconds: 5},
			wantInspect: 1, wantSync: 1, wantPoll: 1, wantPollEvery: 5 * time.Second,
		},
		{
			name:        "interrupted regions with auto sync defers to full sync",
			opts:        startupSyncOptions{RecoverInterrupted: true, AutoSync: true, PollIntervalSeconds: 5, RegionCount: 2},
			fake:        fakeStartupSyncer{interrupted: []string{"jp"}},
			wantInspect: 1, wantSync: 1, wantPoll: 1, wantPollEvery: 5 * time.Second,
		},
		{
			name:        "recovery only success never polls",
			opts:        startupSyncOptions{RecoverInterrupted: true, PollIntervalSeconds: 5},
			fake:        fakeStartupSyncer{interrupted: []string{"jp"}},
			wantInspect: 1, wantRecover: 1,
		},
		{
			name:        "recovery only error never polls",
			opts:        startupSyncOptions{RecoverInterrupted: true, PollIntervalSeconds: 5},
			fake:        fakeStartupSyncer{interrupted: []string{"jp"}, recoverErr: boom},
			wantInspect: 1, wantRecover: 1,
		},
		{
			name:        "recovery only cancelled never polls",
			opts:        startupSyncOptions{RecoverInterrupted: true, PollIntervalSeconds: 5},
			fake:        fakeStartupSyncer{interrupted: []string{"jp"}, recoverErr: context.Canceled},
			wantInspect: 1, wantRecover: 1,
		},
		{
			name:        "recovery only with nothing interrupted never polls",
			opts:        startupSyncOptions{RecoverInterrupted: true, PollIntervalSeconds: 5},
			wantInspect: 1,
		},
		{
			name: "auto sync off never syncs or polls",
			opts: startupSyncOptions{PollIntervalSeconds: 5},
		},
		{
			name:     "sync error still polls",
			opts:     startupSyncOptions{AutoSync: true, PollIntervalSeconds: 5},
			fake:     fakeStartupSyncer{syncErr: boom},
			wantSync: 1, wantPoll: 1, wantPollEvery: 5 * time.Second,
		},
		{
			name:     "sync context.Canceled with live context still polls",
			opts:     startupSyncOptions{AutoSync: true, PollIntervalSeconds: 5},
			fake:     fakeStartupSyncer{syncErr: context.Canceled},
			wantSync: 1, wantPoll: 1, wantPollEvery: 5 * time.Second,
		},
		{
			name:         "sync error with cancelled context does not poll",
			opts:         startupSyncOptions{AutoSync: true, PollIntervalSeconds: 5},
			fake:         fakeStartupSyncer{syncErr: context.Canceled},
			cancelInSync: true,
			wantSync:     1,
		},
		{
			name:         "sync ok but context cancelled does not poll",
			opts:         startupSyncOptions{AutoSync: true, PollIntervalSeconds: 5},
			cancelInSync: true,
			wantSync:     1,
		},
		{
			name:     "interval zero does not poll",
			opts:     startupSyncOptions{AutoSync: true, PollIntervalSeconds: 0},
			wantSync: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fake := tt.fake
			if tt.cancelInSync {
				fake.cancel = cancel
			}

			runStartupSync(ctx, tt.opts, zap.NewNop().Sugar(), &fake)

			if fake.inspectCalls != tt.wantInspect || fake.recoverCalls != tt.wantRecover ||
				fake.syncCalls != tt.wantSync || fake.pollCalls != tt.wantPoll {
				t.Fatalf("calls inspect/recover/sync/poll = %d/%d/%d/%d, want %d/%d/%d/%d",
					fake.inspectCalls, fake.recoverCalls, fake.syncCalls, fake.pollCalls,
					tt.wantInspect, tt.wantRecover, tt.wantSync, tt.wantPoll)
			}
			if fake.pollInterval != tt.wantPollEvery {
				t.Fatalf("poll interval = %s, want %s", fake.pollInterval, tt.wantPollEvery)
			}
		})
	}
}
