package main

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aion/backend"
	"aion/backend/store"
	"aion/frontend"
)

const (
	updaterStateFilename       = ".updater-state.json"
	legacyUpdaterStateFilename = "updater.json"
	defaultFirstCheckDelay     = 10 * time.Second
	defaultRetryBackoff        = time.Hour
	progressNotifyMinBytes     = 64 * 1024
)

type updateRelease struct {
	Version, Notes string
	Date           time.Time
	Install        func(ctx context.Context, progress func(downloaded, total int64)) error
}

type updaterDiskState struct {
	LastCheck      time.Time `json:"last_check,omitempty"`
	SkippedVersion string    `json:"skipped_version,omitempty"`
}

type legacyUpdaterDiskState struct {
	LastCheck      time.Time `json:"lastCheck,omitempty"`
	SkippedVersion string    `json:"skippedVersion,omitempty"`
}

type updateControllerOptions struct {
	DataDir, Version, ReleasesURL string
	IsDev, CanSelfUpdate          bool
	Policy                        backend.UpdateCheckPolicy
	FirstCheckDelay, RetryBackoff time.Duration
	Now                           func() time.Time
	Check                         func(ctx context.Context) (*updateRelease, error)
	Relaunch                      func()
	OnChange                      func(frontend.UpdateCapability)
}

type updateController struct {
	dataDir, version, releasesURL string
	isDev, canSelfUpdate          bool
	firstCheckDelay, retryBackoff time.Duration
	now                           func() time.Time
	check                         func(ctx context.Context) (*updateRelease, error)
	relaunch                      func()
	onChange                      func(frontend.UpdateCapability)

	emitMu, diskMu, mu    sync.Mutex
	saveDiskHook          func(updaterDiskState)
	beforeDiskPersistHook func()

	policy                      backend.UpdateCheckPolicy
	disk                        updaterDiskState
	status                      frontend.UpdateStatus
	available                   *updateRelease
	installedVersion, lastError string
	downloadedBytes, totalBytes int64
	checking, checkingUser      bool
	checkGen, timerGen          uint64
	checkCancel, installCancel  context.CancelFunc
	installing, launchChecked   bool
	started, closed             bool
	failedAt                    time.Time
	timer                       *time.Timer
	wg                          sync.WaitGroup
}

func newUpdateController(opts updateControllerOptions) *updateController {
	pol := opts.Policy
	if pol.Interval <= 0 {
		pol = backend.DefaultUpdateCheckPolicy()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	c := &updateController{
		dataDir: opts.DataDir, version: opts.Version, isDev: opts.IsDev, canSelfUpdate: opts.CanSelfUpdate,
		releasesURL:     cmp.Or(strings.TrimSpace(opts.ReleasesURL), releasesURL),
		firstCheckDelay: cmp.Or(opts.FirstCheckDelay, defaultFirstCheckDelay),
		retryBackoff:    cmp.Or(opts.RetryBackoff, defaultRetryBackoff),
		now:             nowFn, check: opts.Check, relaunch: opts.Relaunch, onChange: opts.OnChange, policy: pol,
	}
	if p := c.statePath(); p != "" {
		if data, err := os.ReadFile(p); err == nil && json.Unmarshal(data, &c.disk) == nil {
			return c
		}
		if data, err := os.ReadFile(filepath.Join(c.dataDir, legacyUpdaterStateFilename)); err == nil {
			var leg legacyUpdaterDiskState
			if json.Unmarshal(data, &leg) == nil {
				c.disk = updaterDiskState{LastCheck: leg.LastCheck, SkippedVersion: leg.SkippedVersion}
			}
		}
	}
	return c
}

func (c *updateController) statePath() string {
	if c.dataDir == "" {
		return ""
	}
	return filepath.Join(c.dataDir, updaterStateFilename)
}

func (c *updateController) persistDiskState() {
	c.mu.Lock()
	beforeHook := c.beforeDiskPersistHook
	c.mu.Unlock()
	callOpt(beforeHook)
	c.diskMu.Lock()
	defer c.diskMu.Unlock()
	c.mu.Lock()
	st, hook := c.disk, c.saveDiskHook
	c.mu.Unlock()
	if hook != nil {
		hook(st)
	}
	if path := c.statePath(); path != "" {
		if data, err := json.Marshal(st); err == nil {
			_ = store.AtomicWriteFile(c.dataDir, ".updater-state-*.tmp", path, data)
		}
	}
}

func (c *updateController) Snapshot() frontend.UpdateCapability {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshotLocked()
}

func (c *updateController) snapshotLocked() frontend.UpdateCapability {
	snap := frontend.UpdateCapability{
		Version: c.version, InstalledVersion: c.installedVersion, Status: c.status,
		DownloadedBytes: c.downloadedBytes, TotalBytes: c.totalBytes, LastError: c.lastError,
		LastCheck: c.disk.LastCheck, IsDev: c.isDev, CanSelfUpdate: c.canSelfUpdate, ReleasesURL: c.releasesURL,
	}
	if c.available != nil {
		snap.AvailableVersion, snap.AvailableNotes = c.available.Version, c.available.Notes
	}
	return snap
}

func (c *updateController) emit() {
	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	c.mu.Lock()
	snap, fn, closed := c.snapshotLocked(), c.onChange, c.closed
	c.mu.Unlock()
	if !closed && fn != nil {
		fn(snap)
	}
}

func (c *updateController) Start() {
	c.mu.Lock()
	if c.started || c.closed {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.scheduleLocked()
	c.mu.Unlock()
	c.emit()
}

func (c *updateController) OnResume() {
	c.mu.Lock()
	if c.started && !c.closed {
		c.scheduleLocked()
	}
	c.mu.Unlock()
}

func (c *updateController) clearCheckLocked(bumpGen bool) context.CancelFunc {
	cancel := c.checkCancel
	c.checking, c.checkingUser, c.checkCancel = false, false, nil
	if bumpGen {
		c.checkGen++
	}
	return cancel
}

func (c *updateController) fallbackStatusLocked() {
	if c.available != nil {
		c.status = frontend.UpdateAvailable
	} else {
		c.status = frontend.UpdateIdle
	}
}

func (c *updateController) SetPolicy(pol backend.UpdateCheckPolicy) {
	if pol.Interval <= 0 {
		pol.Interval = backend.DefaultUpdateCheckPolicy().Interval
	}
	var cancelSilent context.CancelFunc
	c.mu.Lock()
	c.policy = pol
	if !pol.Enabled && c.checking && !c.checkingUser && c.checkCancel != nil {
		cancelSilent = c.clearCheckLocked(true)
	}
	if c.started && !c.closed {
		c.scheduleLocked()
	} else {
		c.stopTimerLocked()
	}
	c.mu.Unlock()
	callOpt(cancelSilent)
}

func (c *updateController) stopTimerLocked() {
	c.timerGen++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *updateController) scheduleLocked() {
	c.stopTimerLocked()
	if c.closed || !c.started || !c.policy.Enabled || !c.canSelfUpdate || c.isDev || c.check == nil || c.checking || c.installing || c.installedVersion != "" {
		return
	}
	wait := c.firstCheckDelay
	if c.launchChecked {
		now := c.now()
		wait = max(nextUpdateCheck(c.disk.LastCheck, c.failedAt, c.policy.Interval, c.retryBackoff, now).Sub(now), c.firstCheckDelay)
	}
	gen := c.timerGen
	c.timer = time.AfterFunc(wait, func() { c.beginCheck(false, gen) })
}

func nextUpdateCheck(last, failed time.Time, interval, retryBackoff time.Duration, now time.Time) time.Time {
	if last.After(now) {
		last = now
	}
	due := last.Add(interval)
	if !failed.IsZero() {
		if failed.After(now) {
			failed = now
		}
		if retry := failed.Add(min(interval, retryBackoff)); retry.After(due) {
			due = retry
		}
	}
	return due
}

func (c *updateController) CheckForUpdates() { c.beginCheck(true, 0) }

func (c *updateController) beginCheck(user bool, scheduledGen uint64) {
	c.mu.Lock()
	if c.closed || (!user && (!c.policy.Enabled || (scheduledGen != 0 && scheduledGen != c.timerGen))) {
		c.mu.Unlock()
		return
	}
	if !c.canSelfUpdate || c.isDev || c.check == nil || c.installedVersion != "" || c.installing || c.checking {
		emit := !c.canSelfUpdate || c.isDev || c.check == nil || c.installedVersion != "" || (c.installing && user)
		if c.installedVersion != "" {
			c.status = frontend.UpdateReady
		} else if c.checking && user && !c.checkingUser {
			c.checkingUser, c.status, c.lastError, emit = true, frontend.UpdateChecking, "", true
		}
		c.mu.Unlock()
		if emit {
			c.emit()
		}
		return
	}
	c.stopTimerLocked()
	ctx, cancel := context.WithCancel(context.Background())
	c.checkGen++
	myGen := c.checkGen
	c.checking, c.checkingUser, c.launchChecked, c.checkCancel = true, user, true, cancel
	if user {
		c.status, c.lastError = frontend.UpdateChecking, ""
	}
	c.mu.Unlock()
	if user {
		c.emit()
	}
	c.wg.Go(func() {
		defer cancel()
		rel, err := c.check(ctx)
		c.mu.Lock()
		if myGen != c.checkGen || c.installing || c.installedVersion != "" {
			if myGen == c.checkGen {
				c.clearCheckLocked(false)
			}
			c.mu.Unlock()
			return
		}
		wasUser := c.checkingUser
		c.clearCheckLocked(false)
		if ctx.Err() != nil || c.closed {
			if c.available != nil || c.status == frontend.UpdateChecking {
				c.fallbackStatusLocked()
			}
			c.scheduleLocked()
			c.mu.Unlock()
			c.emit()
			return
		}
		if err != nil {
			c.failedAt = c.now()
			if wasUser {
				c.status, c.lastError = frontend.UpdateError, err.Error()
			} else if c.available != nil {
				c.status = frontend.UpdateAvailable
			}
			c.scheduleLocked()
			c.mu.Unlock()
			if wasUser {
				c.emit()
			}
			return
		}
		c.failedAt, c.disk.LastCheck, c.lastError = time.Time{}, c.now().UTC(), ""
		switch {
		case rel == nil:
			c.available, c.status = nil, frontend.UpdateIdle
			if wasUser {
				c.status = frontend.UpdateUpToDate
			}
		case !wasUser && c.disk.SkippedVersion != "" && rel.Version == c.disk.SkippedVersion:
			c.available, c.status = nil, frontend.UpdateIdle
		default:
			c.available, c.status = rel, frontend.UpdateAvailable
		}
		c.scheduleLocked()
		c.mu.Unlock()
		c.persistDiskState()
		c.emit()
	})
}

func (c *updateController) InstallUpdate() {
	var cancelCheck context.CancelFunc
	c.mu.Lock()
	if c.closed || c.installing || c.installedVersion != "" || c.available == nil || c.available.Install == nil {
		c.mu.Unlock()
		return
	}
	c.stopTimerLocked()
	if c.checking || c.checkCancel != nil {
		cancelCheck = c.clearCheckLocked(true)
	}
	rel := c.available
	ctx, cancel := context.WithCancel(context.Background())
	c.installing, c.installCancel = true, cancel
	c.status, c.downloadedBytes, c.totalBytes, c.lastError = frontend.UpdateDownloading, 0, 0, ""
	c.mu.Unlock()
	callOpt(cancelCheck)
	c.emit()
	c.wg.Go(func() {
		defer cancel()
		var lastBytes int64
		lastPct, lastStatus := -1, frontend.UpdateDownloading
		err := rel.Install(ctx, func(downloaded, total int64) {
			nextStatus := frontend.UpdateDownloading
			if total > 0 && downloaded >= total {
				nextStatus = frontend.UpdateInstalling
			}
			emit := nextStatus != lastStatus
			if !emit && total > 0 {
				if pct := int(downloaded * 100 / total); pct != lastPct {
					emit, lastPct = true, pct
				}
			} else if !emit && downloaded-lastBytes >= progressNotifyMinBytes {
				emit = true
			}
			if !emit {
				return
			}
			lastBytes, lastStatus = downloaded, nextStatus
			c.mu.Lock()
			if c.installing && !c.closed {
				c.downloadedBytes, c.totalBytes, c.status = downloaded, total, nextStatus
			}
			c.mu.Unlock()
			c.emit()
		})
		c.mu.Lock()
		c.installing, c.installCancel = false, nil
		switch {
		case err == nil:
			c.installedVersion, c.status, c.lastError = rel.Version, frontend.UpdateReady, ""
		case ctx.Err() != nil || c.closed:
			c.downloadedBytes, c.totalBytes = 0, 0
			c.fallbackStatusLocked()
			c.scheduleLocked()
		default:
			c.downloadedBytes, c.totalBytes, c.status, c.lastError = 0, 0, frontend.UpdateError, err.Error()
			c.scheduleLocked()
		}
		wasClosed := c.closed
		c.mu.Unlock()
		if !wasClosed {
			c.emit()
		}
	})
}

func (c *updateController) CancelUpdate() {
	c.mu.Lock()
	var cancel context.CancelFunc
	if c.installing && c.status != frontend.UpdateInstalling {
		cancel = c.installCancel
	} else if !c.installing && c.checking {
		cancel = c.checkCancel
	}
	c.mu.Unlock()
	callOpt(cancel)
}

func (c *updateController) SkipVersion(version string) {
	if version = strings.TrimSpace(version); version == "" {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.disk.SkippedVersion = version
	if c.available != nil && c.available.Version == version && !c.installing && c.installedVersion == "" {
		c.available, c.status, c.lastError = nil, frontend.UpdateIdle, ""
	}
	c.scheduleLocked()
	c.mu.Unlock()
	c.persistDiskState()
	c.emit()
}

func (c *updateController) Relaunch() {
	c.mu.Lock()
	ready, fn := c.installedVersion != "" && !c.closed, c.relaunch
	c.mu.Unlock()
	if ready && fn != nil {
		fn()
	}
}

func (c *updateController) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.stopTimerLocked()
	cancelCheck, cancelInstall := c.checkCancel, c.installCancel
	c.mu.Unlock()
	callOpt(cancelCheck)
	callOpt(cancelInstall)
	c.wg.Wait()
}
