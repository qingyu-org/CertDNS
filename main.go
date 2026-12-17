package main

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	_ "time/tzdata"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"
	"github.com/pocketbase/pocketbase/tools/hook"

	"qingyu-certdns/cmd"
	"qingyu-certdns/internal/app"
	"qingyu-certdns/internal/rest/routes"
	"qingyu-certdns/internal/scheduler"
	"qingyu-certdns/internal/settings"
	"qingyu-certdns/internal/workflow"
	"qingyu-certdns/ui"

	_ "qingyu-certdns/migrations"
)

func main() {
	pb := app.GetApp().(*pocketbase.PocketBase)
	if len(os.Args) < 2 {
		slog.Error("[QINGYU-CERTDNS] missing exec args, maybe you forgot the 'serve' command?")
		os.Exit(1)
		return
	}

	migratecmd.MustRegister(pb, pb.RootCmd, migratecmd.Config{
		Automigrate: strings.HasPrefix(os.Args[0], os.TempDir()),
	})

	pb.RootCmd.AddCommand(cmd.NewInternalCommand(pb))
	pb.RootCmd.AddCommand(cmd.NewVersionCommand(pb))
	pb.RootCmd.AddCommand(cmd.NewWinscCommand(pb))

	isServeCmd := slices.Contains(os.Args[1:], "serve")

	if isServeCmd {
		pb.OnBootstrap().BindFunc(func(e *core.BootstrapEvent) error {
			if err := e.Next(); err != nil {
				return err
			}

			settings.Setup()

			return nil
		})

		pb.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
			Func: func(e *core.ServeEvent) error {
				e.Router.
					GET("/{path...}", apis.Static(ui.DistDirFS, false)).
					Bind(apis.Gzip())
				return e.Next()
			},
			Priority: 999,
		})

		pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
			scheduler.Setup()
			workflow.Setup()
			routes.BindRouter(e.Router)

			if err := e.Next(); err != nil {
				return err
			}

			slog.Info("[QINGYU-CERTDNS] Serving on " + e.Server.Addr)
			return nil
		})

		pb.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
			if pb.IsBootstrapped() {
				workflow.Teardown()
			}

			return e.Next()
		})
	}

	if err := cmd.Serve(pb); err != nil {
		if isServeCmd {
			slog.Error("[QINGYU-CERTDNS] Serve failed.", slog.Any("error", err))
		} else {
			slog.Error("[QINGYU-CERTDNS] Start failed.", slog.Any("error", err))
		}
	}
}
