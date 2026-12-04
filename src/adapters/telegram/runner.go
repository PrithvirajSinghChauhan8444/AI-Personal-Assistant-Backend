package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"assistant/src/gateway"
	"assistant/src/orchestrator/session"
)

// ErrMissingBotToken is returned when TELEGRAM_BOT_TOKEN is not set.
var ErrMissingBotToken = errors.New("TELEGRAM_BOT_TOKEN is not configured")

// GatewayOptions configures the shared Telegram gateway runner used by CLI entrypoints.
type GatewayOptions struct {
	Gateway        *gateway.Gateway
	Store          session.Store
	DaemonProvider DaemonProvider
	ConfigDir      string
	TargetBinary   string
	SourcePackage  string
	BannerTitle    string
	Cleanup        func()
	Out            io.Writer
	ErrOut         io.Writer
}

// RunGateway initializes and runs the Telegram BotService until ctx is canceled.
func RunGateway(ctx context.Context, opts GatewayOptions) error {
	if opts.Gateway == nil {
		return errors.New("telegram: gateway cannot be nil")
	}

	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	errOut := opts.ErrOut
	if errOut == nil {
		errOut = os.Stderr
	}

	tgCfg := LoadConfigFromEnv()
	if tgCfg.Token == "" {
		printTokenSetupGuide(errOut)
		return ErrMissingBotToken
	}

	tgCfg = applyGatewayOptions(tgCfg, opts)

	botService, err := NewBotService(tgCfg)
	if err != nil {
		return fmt.Errorf("failed to initialize Telegram bot service: %w", err)
	}

	if err := botService.Start(ctx); err != nil {
		return fmt.Errorf("failed to start Telegram bot service: %w", err)
	}

	title := opts.BannerTitle
	if title == "" {
		title = "Telegram Remote Gateway"
	}
	_, _ = fmt.Fprintf(out, "🚀 %s is running and listening for messages.\n", title)
	_, _ = fmt.Fprintf(out, "🔒 Security Filter: %d authorized User ID(s) configured.\n", len(tgCfg.AllowedUserIDs))
	_, _ = fmt.Fprintln(out, "Press Ctrl+C to terminate.")

	<-ctx.Done()
	_, _ = fmt.Fprintln(out, "\n👋 Stopping Telegram Gateway gracefully...")
	botService.Stop()
	return nil
}

func applyGatewayOptions(tgCfg Config, opts GatewayOptions) Config {
	httpClient := NewHTTPBotClient(tgCfg.Token, nil)
	if tgCfg.APIURL != "" {
		httpClient.SetBaseURL(tgCfg.APIURL)
	}

	configDir := opts.ConfigDir
	if configDir == "" {
		configDir = "config"
	}

	tgCfg.Client = httpClient
	tgCfg.Gateway = opts.Gateway
	tgCfg.Store = opts.Store
	tgCfg.DaemonProvider = opts.DaemonProvider
	tgCfg.ConfigDir = configDir
	tgCfg.Restarter = NewProcessRestarter(ProcessRestarterConfig{
		TargetBinary:  opts.TargetBinary,
		SourcePackage: opts.SourcePackage,
		WorkingDir:    ".",
		StateFilePath: filepath.Join("workspace", "logs", "restart_state.json"),
		Cleanup:       opts.Cleanup,
	})
	return tgCfg
}

func printTokenSetupGuide(w io.Writer) {
	_, _ = fmt.Fprintln(w, "❌ Error: TELEGRAM_BOT_TOKEN is not configured in your environment or .env file.")
	_, _ = fmt.Fprintln(w, "\n📋 How to configure Telegram Remote Access:")
	_, _ = fmt.Fprintln(w, "  1. Open Telegram and search for @BotFather to create a bot and get a token.")
	_, _ = fmt.Fprintln(w, "  2. Find your numeric Telegram User ID using @userinfobot.")
	_, _ = fmt.Fprintln(w, "  3. Add them to your .env file:")
	_, _ = fmt.Fprintln(w, "       TELEGRAM_BOT_TOKEN=\"your_token_here\"")
	_, _ = fmt.Fprintln(w, "       TELEGRAM_ALLOWED_USER_IDS=\"your_numeric_user_id\"")
	_, _ = fmt.Fprintln(w)
}
