package sessionmaterialize

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"go.kenn.io/agentsview/internal/config"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

// CodexCompactionLimit returns the current home setting, never a claim about
// the configuration of a historical request. Only operator-configured homes
// can supply the file. A transcript path cannot select an arbitrary TOML file.
func CodexCompactionLimit(ctx context.Context, cfg config.Config, session *db.Session) int64 {
	if session == nil || session.Agent != string(parser.AgentCodex) || session.FilePath == nil ||
		!isLocalSessionMachine(cfg, session.Machine) || strings.Contains(session.ID, "~") ||
		!ownsLocalFile(cfg, session, parser.AgentCodex, *session.FilePath) {
		return 0
	}
	homes := cfg.ConfiguredAgentHomes(parser.AgentCodex)
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		if user, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(user, ".codex")
		}
	}
	roots := ownedLocalRoots(cfg, session, parser.AgentCodex)
	for _, candidate := range append(homes, home) {
		if !filepath.IsAbs(candidate) {
			continue
		}
		for _, name := range []string{"sessions", "archived_sessions"} {
			root := filepath.Join(candidate, name)
			if !slices.Contains(roots, root) {
				continue
			}
			if _, _, ok := parser.CodexSessionPathInfo(root, *session.FilePath); !ok {
				continue
			}
			if _, label := parser.CodexSourceLabelRoot(roots, *session.FilePath); label != "" {
				return 0
			}
			return readCodexLimit(ctx, candidate)
		}
	}
	return 0
}

func readCodexLimit(ctx context.Context, home string) int64 {
	if ctx.Err() != nil {
		return 0
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return 0
	}
	defer root.Close()
	const maxSize = 1 << 20
	info, err := root.Stat("config.toml")
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return 0
	}
	f, err := root.Open("config.toml")
	if err != nil {
		return 0
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(raw) > maxSize || ctx.Err() != nil {
		return 0
	}
	var settings struct {
		Limit    int64  `toml:"model_auto_compact_token_limit"`
		Profile  string `toml:"profile"`
		Profiles map[string]struct {
			Limit *int64 `toml:"model_auto_compact_token_limit"`
		} `toml:"profiles"`
	}
	if _, err := toml.Decode(string(raw), &settings); err != nil {
		return 0
	}
	if profile, ok := settings.Profiles[settings.Profile]; ok && settings.Profile != "" && profile.Limit != nil {
		settings.Limit = *profile.Limit
	}
	return max(settings.Limit, 0)
}
