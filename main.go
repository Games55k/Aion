package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"aion/backend"
	"aion/cli"
	"aion/frontend"
	"aion/ipc"
	"aion/mcp"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

const releasesURL = "https://github.com/Games55k/Aion/releases"

func callOpt(fn func()) {
	if fn != nil {
		fn()
	}
}

func main() {
	exitOnErr := func(prefix string, err error) {
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", prefix, err)
			os.Exit(1)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		exitOnErr("aion mcp", runMCP(os.Args[2:], os.Stdin, os.Stdout))
		return
	}
	if len(os.Args) > 1 && cli.IsSubcommand(os.Args[1]) {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
		stop()
		exitOnErr("aion", err)
		return
	}
	dataDir := flag.String("data-dir", "", "custom local data directory")
	snapshotPath := flag.String("snapshot", "", "render a headless PNG snapshot of the UI to this path and exit")
	flag.Parse()
	if err := run(*dataDir, *snapshotPath); err != nil {
		log.Fatalf("aion: %v", err)
	}
}

func runMCP(args []string, in io.ReadCloser, out io.Writer) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data-dir", "", "custom local data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	router, err := ipc.NewRouter(ipc.RouterOptions{DataDir: *dataDir})
	if err != nil {
		return fmt.Errorf("init local router: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err = mcp.NewServer(router, mcp.ServerInfo{Name: "aion", Version: mygo.App.Version()}).Serve(ctx, in, out); errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func resolveExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func fileFilters(extensions []string) []mygo.FileFilter {
	if len(extensions) == 0 {
		return nil
	}
	return []mygo.FileFilter{{Name: "Files", Extensions: extensions}}
}

func run(dataDir, snapshotPath string) error {
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{DataDir: dataDir, DisableScheduler: snapshotPath != ""})
	if err != nil {
		return fmt.Errorf("failed to open backend: %w", err)
	}
	wb := frontend.New(app, frontend.Host{})
	var ipcMu sync.Mutex
	var ipcSrv *ipc.Server
	closeIPC := func() {
		ipcMu.Lock()
		srv := ipcSrv
		ipcSrv = nil
		ipcMu.Unlock()
		if srv != nil {
			_ = srv.Close()
		}
	}
	shutdown := newShutdownFunc(wb, app, closeIPC)
	defer shutdown()
	if snapshotPath != "" {
		return writeSnapshot(snapshotPath, app.DataDir(), wb.View)
	}
	if savedTheme, err := app.Settings.Theme(ctx); err == nil {
		applyNativeThemeSource(savedTheme)
	}
	initialUpdatePolicy := backend.DefaultUpdateCheckPolicy()
	if savedPolicy, err := app.Settings.UpdateCheckPolicy(ctx); err == nil {
		initialUpdatePolicy = savedPolicy
	}
	if dataDir != "" {
		mygo.App.SetPath(mygo.PathUserData, app.DataDir())
	}
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.SetName("Aion")

	mygo.App.WhenReady(func() {
		var openSettings, checkUpdates func()
		setMenu := func() {
			mygo.App.SetMenu(buildAppMenu(func() { callOpt(openSettings) }, func() { callOpt(checkUpdates) }))
		}
		setMenu()
		mygo.App.OnLocaleChanged(func(string) { setMenu() })

		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "Aion", Width: 1320, Height: 840, MinWidth: 960, MinHeight: 620,
			TitleBarStyle: mygo.TitleBarHiddenInset, TrafficLightPosition: &mygo.Point{X: 13, Y: 14}, Content: ui.View(wb.View),
		})
		focusAndRun := func(fn func()) {
			if win.IsMinimized() {
				win.Restore()
			}
			if !win.IsVisible() {
				win.Show()
			}
			if !win.IsFocused() {
				win.Focus()
			}
			win.Update(fn)
		}
		openSettings, checkUpdates = func() { focusAndRun(wb.OpenSettings) }, func() { focusAndRun(wb.CheckForUpdatesAndShow) }

		updCtrl := newUpdateController(updateControllerOptions{
			DataDir: app.DataDir(), Version: mygo.App.Version(), IsDev: mygo.IsDev(),
			CanSelfUpdate: mygo.Updater.Enabled(), ReleasesURL: releasesURL, Policy: initialUpdatePolicy,
			Check: func(checkCtx context.Context) (*updateRelease, error) {
				up, err := mygo.Updater.Check(checkCtx)
				if err != nil || up == nil {
					return nil, err
				}
				return &updateRelease{Version: up.Version, Notes: up.Notes, Date: up.Date, Install: up.Install}, nil
			},
			Relaunch: func() { mygo.App.Relaunch() },
			OnChange: func(info frontend.UpdateCapability) { win.Update(func() { wb.SetUpdateCapability(info) }) },
		})

		mcpCap := localMCPCapability(app)
		if srv, err := ipc.StartServer(app.DataDir(), ipc.NewHandler(app, func(ev ipc.ChangeEvent) {
			win.Update(func() {
				wb.HandleExternalChange(frontend.ExternalChange{Scope: string(ev.Scope), ProjectID: ev.ProjectID, TaskID: ev.TaskID, JobID: ev.JobID})
			})
		})); err != nil {
			mcpCap.LastError = err.Error()
			log.Printf("aion: local IPC server unavailable: %v", err)
		} else {
			ipcMu.Lock()
			ipcSrv = srv
			ipcMu.Unlock()
			mcpCap.Ready, mcpCap.SocketPath = true, srv.SocketPath()
		}

		wb.SetHost(frontend.Host{
			Dispatch: win.Update,
			PickOpenFiles: func(title string, multiple bool, exts ...string) ([]string, error) {
				return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Multiple: multiple, Filters: fileFilters(exts)})
			},
			PickDirectory: func(title, defaultPath string) (string, error) {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, DefaultPath: defaultPath, Directory: true, CreateDirectories: true})
				if err != nil || len(paths) == 0 {
					return "", err
				}
				return paths[0], nil
			},
			PickSaveFile: func(title, defaultName string, exts ...string) (string, error) {
				return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: title, DefaultPath: defaultName, Filters: fileFilters(exts), CreateDirectories: true})
			},
			AttachmentOpenCopy: runtime.GOOS == "windows", OpenPath: mygo.Shell.OpenPath,
			RevealPath: func(path string) error { mygo.Shell.ShowItemInFolder(path); return nil },
			OpenURL:    mygo.Shell.OpenExternal, SetTheme: applyNativeThemeSource, UpdateInfo: updCtrl.Snapshot(), MCPInfo: mcpCap,
			CheckForUpdates: updCtrl.CheckForUpdates, InstallUpdate: updCtrl.InstallUpdate, CancelUpdate: updCtrl.CancelUpdate,
			SkipUpdateVersion: updCtrl.SkipVersion, RelaunchToUpdate: updCtrl.Relaunch, SetUpdateCheckPolicy: updCtrl.SetPolicy,
			ProbeLocalIntegrations: frontend.DefaultProbeLocalIntegrations, ApplyLocalIntegration: frontend.DefaultApplyLocalIntegration,
			LoadFavicon: frontend.DefaultFaviconLoader,
		})

		offResume := mygo.Power.OnResume(updCtrl.OnResume)
		updCtrl.Start()

		win.OnClose(func(ev *mygo.CloseEvent) {
			if !wb.PrepareClose() {
				ev.PreventDefault()
				win.Show()
				win.Focus()
				win.Update(func() {})
				return
			}
			wb.WaitForTasks()
		})
		mygo.App.OnQuit(func() { offResume(); updCtrl.Close(); shutdown() })
		go func() {
			for bgErr := range app.Errors() {
				if bgErr != nil {
					win.Update(func() { wb.RecordAsyncError(bgErr) })
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("app run error: %w", err)
	}
	return nil
}

func localMCPCapability(app *backend.App) frontend.MCPCapability {
	return frontend.MCPCapability{ExecutablePath: resolveExecutablePath(), DataDirArg: app.DataDir()}
}

func newShutdownFunc(wb *frontend.Workbench, app *backend.App, beforeClose ...func()) func() {
	return sync.OnceFunc(func() {
		for _, fn := range beforeClose {
			callOpt(fn)
		}
		wb.WaitForTasks()
		if err := wb.FlushPending(); err != nil {
			log.Printf("aion: failed to flush pending edits: %v", err)
		}
		wb.WaitForTasks()
		if err := app.Close(); err != nil {
			log.Printf("aion: failed to close backend cleanly: %v", err)
		}
	})
}

func writeSnapshot(path, dataDir string, view func(*ui.Context)) error {
	if strings.HasSuffix(path, string(os.PathSeparator)) {
		return errors.New("snapshot destination must name a file")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absPath))
	if err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return err
	}
	path = filepath.Join(parent, filepath.Base(absPath))
	rootInfo, err := os.Stat(root)
	if err != nil {
		return err
	}
	for dir := parent; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if os.SameFile(info, rootInfo) {
			return errors.New("snapshot destination must be outside the Aion data directory")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("snapshot destination must be a regular file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(parent, ".aion-snapshot-*.png")
	if err != nil {
		return fmt.Errorf("create snapshot file: %w", err)
	}
	defer os.Remove(f.Name())
	if err := png.Encode(f, ui.Render(view, 1360, 860, 1.0)); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode snapshot png: %w", err)
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("finalize snapshot file: %w", err)
	}
	return os.Rename(f.Name(), path)
}

func buildAppMenu(onOpenSettings, onCheckUpdates func()) *mygo.Menu {
	click := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { callOpt(fn) }
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: mygo.App.Name(), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, {Label: "检查更新…", Click: click(onCheckUpdates)}, mygo.Separator(),
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: click(onOpenSettings)}, mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleViewMenu}, {Role: mygo.RoleWindowMenu},
	})
}

func applyNativeThemeSource(th string) {
	mygo.Theme.SetSource(cmp.Or(map[string]mygo.ThemeSource{frontend.ThemeLight: mygo.ThemeLight, frontend.ThemeDark: mygo.ThemeDark}[th], mygo.ThemeSystem))
}
