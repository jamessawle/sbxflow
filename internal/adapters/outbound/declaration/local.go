package declaration

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	declarationport "github.com/jamessawle/sbxflow/internal/ports/declaration"
)

// ResolveLocalKits checks selected local filesystem references and returns
// their canonical targets in declaration order.
func ResolveLocalKits(declarationPath string, requests []declarationport.LocalKitRequest) ([]declarationport.LocalKit, error) {
	declarationDirectory := filepath.Dir(declarationPath)
	canonicalRoots := make(map[string]string)
	targets := make([]declarationport.LocalKit, 0, len(requests))

	for _, request := range requests {
		// Key by source and root, so the agent kit request cannot reuse a
		// source that happens to share its name.
		rootKey := request.Source + "\x00" + request.Root
		root, ok := canonicalRoots[rootKey]
		if !ok {
			var err error
			root, err = resolveLocalRoot(declarationDirectory, request.Source, request.Root)
			if err != nil {
				return nil, err
			}
			canonicalRoots[rootKey] = root
		}

		kit := request.Kit
		if filepath.IsAbs(kit) || filepath.VolumeName(kit) != "" || isURIReference(kit) {
			return nil, fmt.Errorf("%s for local source %q must be a relative host filesystem path", localKitField(request.Index), request.Source)
		}
		candidate := filepath.Join(root, filepath.FromSlash(kit))
		canonicalTarget, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return nil, fmt.Errorf("%s %q is unavailable: %w", localKitField(request.Index), kit, err)
		}
		canonicalTarget, err = filepath.Abs(canonicalTarget)
		if err != nil {
			return nil, fmt.Errorf("resolve %s %q: %w", localKitField(request.Index), kit, err)
		}
		if !containedBy(root, canonicalTarget) {
			return nil, fmt.Errorf("%s %q escapes local source root %q", localKitField(request.Index), kit, request.Root)
		}
		targets = append(targets, declarationport.LocalKit{Index: request.Index, Source: request.Source, Kit: kit, Path: canonicalTarget})
	}

	return targets, nil
}

// localKitField names the declaration field of a local kit request.
func localKitField(index int) string {
	if index == declarationport.AgentKitIndex {
		return "sandbox.agent"
	}
	return fmt.Sprintf("sandbox.kits.use[%d].kit", index)
}

func resolveLocalRoot(declarationDirectory, sourceName, value string) (string, error) {
	if isURIReference(value) {
		return "", fmt.Errorf("sandbox.kits.sources.%s.root must be a host filesystem path", sourceName)
	}
	root := filepath.FromSlash(value)
	if !filepath.IsAbs(root) {
		root = filepath.Join(declarationDirectory, root)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("sandbox.kits.sources.%s.root %q is unavailable: %w", sourceName, value, err)
	}
	canonicalRoot, err = filepath.Abs(canonicalRoot)
	if err != nil {
		return "", fmt.Errorf("resolve sandbox.kits.sources.%s.root %q: %w", sourceName, value, err)
	}
	info, err := os.Stat(canonicalRoot)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("sandbox.kits.sources.%s.root %q is unavailable or is not a directory", sourceName, value)
	}
	return canonicalRoot, nil
}

func isURIReference(value string) bool {
	if filepath.IsAbs(value) || filepath.VolumeName(value) != "" {
		return false
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "git@") {
		return true
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme != ""
}

func containedBy(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
