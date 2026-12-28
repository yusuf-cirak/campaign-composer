package test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "smart-campaign-composer/"

// external marks packages that may use any third-party library of their own.
const external = "*"

var telemetryAPI = []string{"go.opentelemetry.io/otel", "go.uber.org/zap"}

// layers is the only copy of the import rule (D38). The first matching prefix decides.
var layers = []struct {
	path    string
	allowed []string
}{
	{"internal/retry", nil},
	{"internal/domain", []string{"internal/retry"}},
	{"internal/obs", telemetryAPI},
	{"internal/application", append([]string{"internal/domain", "internal/obs", "internal/retry"}, telemetryAPI...)},
	{"internal/infrastructure/bootstrap", []string{
		external, "internal/domain", "internal/application", "internal/obs", "internal/infrastructure/telemetry",
		"internal/infrastructure/config", "internal/infrastructure/postgres", "internal/infrastructure/river",
		"internal/infrastructure/valkey",
	}},
	{"internal/infrastructure/postgres", []string{
		external, "internal/domain", "internal/application", "internal/obs", "internal/infrastructure/river",
	}},
	{"internal/infrastructure/river", []string{external, "internal/domain", "internal/application", "internal/obs", "internal/retry"}},
	{"internal/infrastructure", []string{external, "internal/domain", "internal/application", "internal/obs"}},
	{"internal/presentation/worker", []string{
		external, "internal/domain", "internal/application", "internal/obs", "internal/infrastructure/river",
	}},
	{"internal/presentation/httpapi", []string{
		external, "internal/domain", "internal/application", "internal/obs", "internal/infrastructure/provider",
	}},
	{"internal/mockprovider", []string{
		external, "internal/obs", "internal/infrastructure/telemetry", "internal/infrastructure/config",
	}},
	{"internal/gate", append([]string{
		"internal/obs", "internal/infrastructure/telemetry", "internal/infrastructure/config",
	}, telemetryAPI...)},
	// It judges the application from outside: it writes its own SQL and asks the provider's records.
	{"internal/scenario", []string{
		external, "internal/domain", "internal/obs", "internal/application/composer",
		"internal/infrastructure/telemetry", "internal/infrastructure/config",
	}},
	{"internal/test", []string{external, "internal"}},
	{"cmd", []string{external, "internal/application", "internal/domain", "internal/gate", "internal/infrastructure",
		"internal/mockprovider", "internal/obs", "internal/presentation", "internal/scenario"}},
}

func under(path, prefix string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") }

// forbidden returns why file in dir may not import path, or "".
func forbidden(dir, path string) string {
	i := slices.IndexFunc(layers, func(l struct {
		path    string
		allowed []string
	},
	) bool {
		return under(dir, l.path)
	})
	if i < 0 {
		return "the package is not in the layer table"
	}
	local, isLocal := strings.CutPrefix(path, module)
	if isLocal && local == dir {
		return ""
	}
	if !isLocal && !strings.Contains(strings.Split(path, "/")[0], ".") {
		return "" // standard library
	}
	for _, allowed := range layers[i].allowed {
		if (allowed == external && !isLocal) || under(local, allowed) {
			return ""
		}
	}
	return "the layer does not allow it"
}

func TestArchitecture_ImportsFollowTheLayers(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	checked := 0
	for _, top := range []string{"cmd", "internal"} {
		err := fs.WalkDir(os.DirFS(root), top, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, name), nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			checked++
			dir := name[:strings.LastIndex(name, "/")]
			for _, spec := range file.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if why := forbidden(dir, path); why != "" {
					t.Errorf("%s imports %s: %s", name, path, why)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked == 0 {
		t.Fatal("no file was checked")
	}
}

func TestArchitecture_RuleCatchesForbiddenImports(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		dir, path string
		isAllowed bool
	}{
		{"internal/domain", "uuid", true},
		{"internal/domain", "go.uber.org/zap", false},
		{"internal/domain", module + "internal/obs", false},
		{"internal/domain", module + "internal/retry", true},
		{"internal/retry", module + "internal/domain", false},
		{"internal/application/campaign", module + "internal/application/composer", false},
		{"internal/application/delivery", module + "internal/infrastructure/postgres", false},
		{"internal/application/delivery", "github.com/jackc/pgx/v5", false},
		{"internal/infrastructure/llm", module + "internal/infrastructure/valkey", false},
		{"internal/infrastructure/postgres", module + "internal/infrastructure/river", true},
		{"internal/mockprovider", module + "internal/infrastructure/provider", false},
		{"internal/gate", module + "internal/domain", false},
		{"internal/presentation/httpapi", module + "internal/gate", false},
		{"internal/scenario", module + "internal/application/composer", true},
		{"internal/scenario", module + "internal/application/delivery", false},
		{"internal/scenario", module + "internal/infrastructure/postgres", false},
		{"internal/scenario", module + "internal/gate", false},
		{"internal/scenario", module + "internal/mockprovider", false},
		{"cmd/api", module + "internal/test/testkit", false},
		{"internal/newlayer", module + "internal/domain", false},
	} {
		if got := forbidden(tt.dir, tt.path) == ""; got != tt.isAllowed {
			t.Errorf("%s importing %s: allowed = %v, want %v", tt.dir, tt.path, got, tt.isAllowed)
		}
	}
}
