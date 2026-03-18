package detect_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/detect"
	"github.com/david-torres/dml/internal/platform/common"
)

type testFS struct {
	common.OSFS
	home string
	env  map[string]string
}

func (fs testFS) UserHomeDir() (string, error) {
	return fs.home, nil
}

func (fs testFS) Getenv(key string) string {
	return fs.env[key]
}

func TestDetectorFindsSteamInstallAndWorkshopRoot(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	steamRoot := filepath.Join(home, ".local", "share", "Steam")
	gameRoot := filepath.Join(steamRoot, "steamapps", "common", "XCOM 2")
	workshopRoot := filepath.Join(steamRoot, "steamapps", "workshop", "content", "268500")

	for _, path := range []string{
		filepath.Join(steamRoot, "steamapps"),
		filepath.Join(gameRoot, "Binaries", "Linux"),
		filepath.Join(gameRoot, "XComGame", "Mods"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "XComGame", "Mods"),
		workshopRoot,
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
	}

	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders"
{
  "0"
  {
    "path" "`+steamRoot+`"
  }
}`), 0o644); err != nil {
		t.Fatalf("write libraryfolders: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameRoot, "Binaries", "Linux", "XCOM2"), []byte{}, 0o755); err != nil {
		t.Fatalf("write xcom2 binary: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux", "XCOM2WOTC"), []byte{}, 0o755); err != nil {
		t.Fatalf("write wotc binary: %v", err)
	}

	detector := detect.NewDetector(testFS{
		OSFS: common.OSFS{},
		home: home,
		env:  map[string]string{},
	})

	result, err := detector.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if len(result.Installs) != 2 {
		t.Fatalf("expected xcom2 and wotc installs, got %d", len(result.Installs))
	}
	if result.ConfigPath == "" || result.StatePath == "" || result.CachePath == "" {
		t.Fatalf("expected xdg paths, got %+v", result)
	}
	if len(result.Installs[0].ModRoots) == 0 {
		t.Fatal("expected detected mod roots")
	}
}

func TestDetectorFindsProtonInstalls(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	steamRoot := filepath.Join(home, ".local", "share", "Steam")
	gameRoot := filepath.Join(steamRoot, "steamapps", "common", "XCOM 2")
	compatData := filepath.Join(steamRoot, "steamapps", "compatdata", "268500")
	protonRoot := filepath.Join(steamRoot, "steamapps", "common", "Proton 9.0")

	for _, path := range []string{
		filepath.Join(steamRoot, "steamapps"),
		filepath.Join(gameRoot, "Binaries", "Linux"),
		filepath.Join(gameRoot, "Binaries", "Win64"),
		filepath.Join(gameRoot, "XComGame", "Mods"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "XComGame", "Mods"),
		filepath.Join(compatData, "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2", "XComGame", "Config"),
		filepath.Join(compatData, "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config"),
		protonRoot,
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
	}

	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders"
{
  "0"
  {
    "path" "`+steamRoot+`"
  }
}`), 0o644); err != nil {
		t.Fatalf("write libraryfolders: %v", err)
	}
	for _, path := range []string{
		filepath.Join(gameRoot, "Binaries", "Linux", "XCOM2"),
		filepath.Join(gameRoot, "Binaries", "Win64", "XCom2.exe"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux", "XCOM2WOTC"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64", "XCom2-WarOfTheChosen.exe"),
		filepath.Join(protonRoot, "proton"),
	} {
		if err := os.WriteFile(path, []byte{}, 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	detector := detect.NewDetector(testFS{
		OSFS: common.OSFS{},
		home: home,
		env:  map[string]string{},
	})

	result, err := detector.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if len(result.Installs) != 4 {
		t.Fatalf("expected native and proton installs for both variants, got %d", len(result.Installs))
	}

	foundProton := false
	for _, install := range result.Installs {
		if install.Runtime != "proton" {
			continue
		}
		foundProton = true
		if install.Proton == nil || install.Proton.ProtonPath == "" {
			t.Fatalf("expected proton metadata on install %+v", install)
		}
		if install.Proton.ClientInstallPath != steamRoot {
			t.Fatalf("expected steam client path %q on install %+v", steamRoot, install)
		}
		if install.ConfigRoot == "" {
			t.Fatalf("expected config root on install %+v", install)
		}
	}
	if !foundProton {
		t.Fatal("expected at least one proton install")
	}
}

func TestDetectorDedupesCanonicalSteamLibrariesAndSkipsMissingLocalRoots(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	debianRoot := filepath.Join(home, ".steam", "debian-installation")
	gameRoot := filepath.Join(debianRoot, "steamapps", "common", "XCOM 2")
	workshopRoot := filepath.Join(debianRoot, "steamapps", "workshop", "content", "268500")

	for _, path := range []string{
		filepath.Join(debianRoot, "steamapps"),
		filepath.Join(gameRoot, "Binaries", "Linux"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux"),
		workshopRoot,
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
	}

	steamLink := filepath.Join(home, ".steam", "steam")
	if err := os.Symlink(debianRoot, steamLink); err != nil {
		t.Fatalf("symlink %s -> %s: %v", steamLink, debianRoot, err)
	}

	if err := os.WriteFile(filepath.Join(debianRoot, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders"
{
  "0"
  {
    "path" "`+debianRoot+`"
  }
}`), 0o644); err != nil {
		t.Fatalf("write libraryfolders: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameRoot, "Binaries", "Linux", "XCOM2"), []byte{}, 0o755); err != nil {
		t.Fatalf("write xcom2 binary: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux", "XCOM2WOTC"), []byte{}, 0o755); err != nil {
		t.Fatalf("write wotc binary: %v", err)
	}

	detector := detect.NewDetector(testFS{
		OSFS: common.OSFS{},
		home: home,
		env:  map[string]string{},
	})

	result, err := detector.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if len(result.Installs) != 2 {
		t.Fatalf("expected canonical library dedupe to keep 2 installs, got %d", len(result.Installs))
	}

	for _, install := range result.Installs {
		if install.Root != gameRoot {
			t.Fatalf("expected canonical game root %q, got %q", gameRoot, install.Root)
		}
		for _, modRoot := range install.ModRoots {
			if strings.HasSuffix(modRoot.Root, "/Mods") {
				t.Fatalf("did not expect missing local mod root in %+v", modRoot)
			}
		}
		if len(install.ModRoots) != 1 || install.ModRoots[0].Root != workshopRoot {
			t.Fatalf("expected only workshop root, got %+v", install.ModRoots)
		}
	}
}

func TestDetectorFallsBackToAlternateLinuxExecutableNames(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	steamRoot := filepath.Join(home, ".local", "share", "Steam")
	gameRoot := filepath.Join(steamRoot, "steamapps", "common", "XCOM 2")

	for _, path := range []string{
		filepath.Join(steamRoot, "steamapps"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux"),
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
	}

	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders"
{
  "0"
  {
    "path" "`+steamRoot+`"
  }
}`), 0o644); err != nil {
		t.Fatalf("write libraryfolders: %v", err)
	}

	altBinary := filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux", "XCom2WarOfTheChosen")
	if err := os.WriteFile(altBinary, []byte{}, 0o755); err != nil {
		t.Fatalf("write alt binary: %v", err)
	}

	detector := detect.NewDetector(testFS{
		OSFS: common.OSFS{},
		home: home,
		env:  map[string]string{},
	})

	result, err := detector.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if len(result.Installs) != 2 {
		t.Fatalf("expected xcom2 and wotc installs, got %d", len(result.Installs))
	}
	for _, install := range result.Installs {
		if install.Variant != "wotc" {
			continue
		}
		if install.ExecutablePath != altBinary {
			t.Fatalf("expected fallback executable %q, got %q", altBinary, install.ExecutablePath)
		}
		return
	}

	t.Fatal("expected wotc install")
}

func TestDetectorFallsBackToAlternateWindowsExecutableNames(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	steamRoot := filepath.Join(home, ".local", "share", "Steam")
	gameRoot := filepath.Join(steamRoot, "steamapps", "common", "XCOM 2")
	compatData := filepath.Join(steamRoot, "steamapps", "compatdata", "268500")
	protonRoot := filepath.Join(steamRoot, "steamapps", "common", "Proton 9.0")

	for _, path := range []string{
		filepath.Join(steamRoot, "steamapps"),
		filepath.Join(gameRoot, "Binaries", "Win64"),
		filepath.Join(compatData, "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2", "XComGame", "Config"),
		protonRoot,
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
	}

	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders"
{
  "0"
  {
    "path" "`+steamRoot+`"
  }
}`), 0o644); err != nil {
		t.Fatalf("write libraryfolders: %v", err)
	}

	altBinary := filepath.Join(gameRoot, "Binaries", "Win64", "XCom2Final.exe")
	for _, path := range []string{
		altBinary,
		filepath.Join(protonRoot, "proton"),
	} {
		if err := os.WriteFile(path, []byte{}, 0o755); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	detector := detect.NewDetector(testFS{
		OSFS: common.OSFS{},
		home: home,
		env:  map[string]string{},
	})

	result, err := detector.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if len(result.Installs) != 2 {
		t.Fatalf("expected native and proton xcom2 installs, got %d", len(result.Installs))
	}

	for _, install := range result.Installs {
		if install.Runtime != "proton" {
			continue
		}
		if install.ExecutablePath != altBinary {
			t.Fatalf("expected fallback proton executable %q, got %q", altBinary, install.ExecutablePath)
		}
		return
	}

	t.Fatal("expected proton install")
}
