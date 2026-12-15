package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/respublica-br/garimpo-publico/internal/classificador"
	"github.com/respublica-br/garimpo-publico/internal/config"
	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/er"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/ingest"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
	"github.com/respublica-br/garimpo-publico/internal/server"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "garimpo",
		Short: "Garimpo Publico — plataforma local de dados publicos, IA local e observabilidade",
	}

	root.AddCommand(
		cmdServe(),
		cmdMigrate(),
		cmdIngest(),
		cmdStatus(),
		cmdReset(),
	)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func openDeps(ctx context.Context, cfg config.Config, autoMigrate bool) (*pgxpool.Pool, *db.PGStore, *coleta.Client, *ollama.Client, error) {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, nil, nil, fmt.Errorf("ping postgres: %w", err)
	}
	if autoMigrate {
		if err := db.Migrate(ctx, pool); err != nil {
			pool.Close()
			return nil, nil, nil, nil, fmt.Errorf("migrate: %w", err)
		}
	}
	col, err := coleta.NewClient(coleta.WithCacheDir(cfg.CacheDir))
	if err != nil {
		pool.Close()
		return nil, nil, nil, nil, fmt.Errorf("coleta client: %w", err)
	}
	store := db.NewPGStore(pool)
	oll := ollama.NewClient(cfg.OllamaHost, store)
	return pool, store, col, oll, nil
}

func cmdServe() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Aplica migracoes e sobe a API REST e o painel web local (/ui)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.LoadFromEnv()
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			pool, store, col, oll, err := openDeps(ctx, cfg, true)
			if err != nil {
				return err
			}
			defer pool.Close()

			clf := classificador.NewClassifier(store, oll, cfg.OllamaChatModel)
			runner := ingest.NewRunner(store, col, cfg.CGUAPIKey, clf)
			runner.SetMatcher(er.NewMatcher(oll, cfg.OllamaChatModel))
			runner.SetOllama(oll, cfg.OllamaChatModel)
			handler, err := server.New(store, oll, clf, runner)
			if err != nil {
				return err
			}

			srv := &http.Server{
				Addr:              cfg.Addr,
				Handler:           handler,
				ReadHeaderTimeout: 10 * time.Second,
			}

			go func() {
				<-ctx.Done()
				shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = srv.Shutdown(shCtx)
			}()

			slog.Info("garimpo-publico listening", "addr", cfg.Addr, "ui", "http://localhost"+cfg.Addr+"/ui")
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return err
			}
			return nil
		},
	}
}

func cmdMigrate() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Executa as migracoes SQL embutidas no PostgreSQL",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.LoadFromEnv()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			pool, _, _, _, err := openDeps(ctx, cfg, true)
			if err != nil {
				return err
			}
			pool.Close()
			fmt.Println("Migracoes aplicadas com sucesso.")
			return nil
		},
	}
}

func cmdIngest() *cobra.Command {
	return &cobra.Command{
		Use:   "ingest [fonte]",
		Short: "Executa ingestao sincrona (ibge, cgu-sancoes, catmat, catser, pncp, receita-cnpj)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.LoadFromEnv()
			ctx := context.Background()

			pool, store, col, oll, err := openDeps(ctx, cfg, true)
			if err != nil {
				return err
			}
			defer pool.Close()

			clf := classificador.NewClassifier(store, oll, cfg.OllamaChatModel)
			runner := ingest.NewRunner(store, col, cfg.CGUAPIKey, clf)
			runner.SetMatcher(er.NewMatcher(oll, cfg.OllamaChatModel))
			runner.SetOllama(oll, cfg.OllamaChatModel)
			if err := runner.Run(ctx, args[0]); err != nil {
				return err
			}
			fmt.Printf("Ingestao %s concluida.\n", args[0])
			return nil
		},
	}
}

func cmdStatus() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Mostra contagens do banco e status do Ollama em JSON",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.LoadFromEnv()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			pool, store, _, oll, err := openDeps(ctx, cfg, false)
			if err != nil {
				return err
			}
			defer pool.Close()

			st, err := store.Stats(ctx)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"stats":  st,
				"ollama": oll.Health(ctx),
			})
		},
	}
}

func cmdReset() *cobra.Command {
	return &cobra.Command{
		Use:   "reset",
		Short: "Limpa todos os dados ingeridos, coletas e checkpoints (mantendo o schema)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.LoadFromEnv()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			pool, store, _, _, err := openDeps(ctx, cfg, false)
			if err != nil {
				return err
			}
			defer pool.Close()

			if err := store.ResetAllData(ctx); err != nil {
				return err
			}
			fmt.Println("Banco de dados limpo com sucesso.")
			return nil
		},
	}
}
