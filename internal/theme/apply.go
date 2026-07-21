package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tomlThemeLine = regexp.MustCompile(`(?m)^[ \t]*theme[ \t]*=[ \t]*['"][^'"]*['"][ \t]*$`)
	yamlThemeLine = regexp.MustCompile(`(?m)^[ \t]*theme:[ \t]*.+$`)
)

// ApplyToSite copies the Theme package into siteRoot/themes/{themeID}/ and sets
// the `theme` key in the site’s Hugo config (hugo.toml, config.toml, hugo.yaml, or config.yaml).
func ApplyToSite(siteRoot, libraryThemeDir, themeID string) (configPath string, err error) {
	if err := ValidateID(themeID); err != nil {
		return "", err
	}
	siteRoot = filepath.Clean(siteRoot)
	libraryThemeDir = filepath.Clean(libraryThemeDir)
	if !LooksLikeTheme(libraryThemeDir) {
		return "", fmt.Errorf("library path does not look like a Hugo theme: %s", libraryThemeDir)
	}

	dest := filepath.Join(siteRoot, "themes", themeID)
	if err := os.RemoveAll(dest); err != nil {
		return "", fmt.Errorf("clear site theme dir: %w", err)
	}
	if err := copyTree(libraryThemeDir, dest); err != nil {
		return "", fmt.Errorf("copy theme into site: %w", err)
	}

	cfg, err := findHugoConfig(siteRoot)
	if err != nil {
		return "", err
	}
	if err := setThemeInConfig(cfg, themeID); err != nil {
		return "", err
	}
	return cfg, nil
}

func findHugoConfig(siteRoot string) (string, error) {
	candidates := []string{
		"hugo.toml", "config.toml",
		"hugo.yaml", "hugo.yml", "config.yaml", "config.yml",
	}
	for _, name := range candidates {
		p := filepath.Join(siteRoot, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	// Create a minimal hugo.toml when none exists.
	p := filepath.Join(siteRoot, "hugo.toml")
	if err := os.WriteFile(p, []byte(""), 0o644); err != nil {
		return "", err
	}
	return p, nil
}

func setThemeInConfig(configPath, themeID string) error {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	content := string(raw)
	lower := strings.ToLower(configPath)
	var next string
	switch {
	case strings.HasSuffix(lower, ".toml"):
		line := "theme = '" + themeID + "'"
		if tomlThemeLine.MatchString(content) {
			next = tomlThemeLine.ReplaceAllString(content, line)
		} else if strings.TrimSpace(content) == "" {
			next = line + "\n"
		} else {
			next = strings.TrimRight(content, "\r\n") + "\n" + line + "\n"
		}
	case strings.HasSuffix(lower, ".yaml"), strings.HasSuffix(lower, ".yml"):
		line := "theme: " + themeID
		if yamlThemeLine.MatchString(content) {
			next = yamlThemeLine.ReplaceAllString(content, line)
		} else if strings.TrimSpace(content) == "" {
			next = line + "\n"
		} else {
			next = strings.TrimRight(content, "\r\n") + "\n" + line + "\n"
		}
	default:
		return fmt.Errorf("unsupported config format: %s", configPath)
	}
	return os.WriteFile(configPath, []byte(next), 0o644)
}
