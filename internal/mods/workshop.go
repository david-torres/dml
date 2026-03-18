package mods

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

type workshopCatalogLoader struct {
	fs common.FS
}

func newWorkshopCatalogLoader(fs common.FS) workshopCatalogLoader {
	return workshopCatalogLoader{fs: fs}
}

func (l workshopCatalogLoader) Load(root string) (map[string]domain.WorkshopMod, error) {
	manifestPath := workshopManifestPath(root)
	data, err := l.fs.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}

	rootNode, err := parseVDF(data)
	if err != nil {
		return nil, err
	}

	appWorkshop := childNode(rootNode, "appworkshop")
	if appWorkshop == nil {
		return map[string]domain.WorkshopMod{}, nil
	}

	items := map[string]domain.WorkshopMod{}
	mergeWorkshopInstallState(items, childNode(appWorkshop, "workshopitemsinstalled"), manifestPath)
	mergeWorkshopDetails(items, childNode(appWorkshop, "workshopitemdetails"), manifestPath)
	return items, nil
}

func workshopManifestPath(root string) string {
	appID := filepath.Base(root)
	return filepath.Join(filepath.Dir(filepath.Dir(root)), "appworkshop_"+appID+".acf")
}

func hydrateWorkshopMetadata(mod domain.Mod, catalog map[string]domain.WorkshopMod) domain.Mod {
	workshopID := mod.WorkshopID
	if !isWorkshopID(workshopID) && mod.Source.Kind == domain.ModSourceWorkshop {
		workshopID = inferWorkshopID(mod.Path)
		if workshopID != "" {
			mod.WorkshopID = workshopID
		}
	}

	if workshopID == "" {
		return mod
	}

	item, ok := catalog[workshopID]
	if !ok {
		return mod
	}

	if mod.DisplayName == "" || mod.DisplayName == mod.ID {
		if item.Title != "" {
			mod.DisplayName = item.Title
		}
	}
	if mod.Description == "" && item.Description != "" {
		mod.Description = item.Description
	}
	for _, depID := range item.Dependencies {
		mod.Dependencies = append(mod.Dependencies, domain.ModDependency{
			ID:     depID,
			Reason: "steam_workshop",
		})
	}
	mod.Dependencies = uniqDependencies(mod.Dependencies)
	return mod
}

func inferWorkshopID(path string) string {
	base := filepath.Base(path)
	if isWorkshopID(base) {
		return base
	}
	return ""
}

func isWorkshopID(value string) bool {
	if value == "" {
		return false
	}
	if value == "0" {
		return false
	}
	return workshopIDPattern.MatchString(value)
}

var workshopIDPattern = regexp.MustCompile(`^\d+$`)

type vdfNode struct {
	value    string
	children map[string]*vdfNode
}

func parseVDF(data []byte) (*vdfNode, error) {
	root := &vdfNode{children: map[string]*vdfNode{}}
	stack := []*vdfNode{root}
	pendingKey := ""

	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		switch line {
		case "{":
			if pendingKey == "" {
				continue
			}
			parent := stack[len(stack)-1]
			child := &vdfNode{children: map[string]*vdfNode{}}
			parent.children[strings.ToLower(pendingKey)] = child
			stack = append(stack, child)
			pendingKey = ""
			continue
		case "}":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			pendingKey = ""
			continue
		}

		parts := quotedFields(line)
		switch len(parts) {
		case 1:
			pendingKey = parts[0]
		case 2:
			parent := stack[len(stack)-1]
			parent.children[strings.ToLower(parts[0])] = &vdfNode{value: parts[1]}
			pendingKey = ""
		default:
			pendingKey = ""
		}
	}

	return root, nil
}

func quotedFields(line string) []string {
	var parts []string
	inQuote := false
	current := strings.Builder{}

	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			if inQuote {
				parts = append(parts, current.String())
				current.Reset()
			}
			inQuote = !inQuote
		default:
			if inQuote {
				current.WriteByte(line[i])
			}
		}
	}

	return parts
}

func childNode(node *vdfNode, key string) *vdfNode {
	if node == nil {
		return nil
	}
	return node.children[strings.ToLower(key)]
}

func mergeWorkshopInstallState(items map[string]domain.WorkshopMod, node *vdfNode, manifestPath string) {
	if node == nil {
		return
	}
	for workshopID := range node.children {
		item := items[workshopID]
		item.WorkshopID = workshopID
		item.Installed = true
		item.MetadataFile = manifestPath
		items[workshopID] = item
	}
}

func mergeWorkshopDetails(items map[string]domain.WorkshopMod, node *vdfNode, manifestPath string) {
	if node == nil {
		return
	}
	for workshopID, child := range node.children {
		item := items[workshopID]
		item.WorkshopID = workshopID
		item.Title = stringValue(child, "title")
		item.Description = stringValue(child, "description")
		item.Dependencies = childrenValues(childNode(child, "children"))
		item.MetadataFile = manifestPath
		items[workshopID] = item
	}
}

func stringValue(node *vdfNode, key string) string {
	child := childNode(node, key)
	if child == nil {
		return ""
	}
	return child.value
}

func childrenValues(node *vdfNode) []string {
	if node == nil {
		return nil
	}
	values := make([]string, 0, len(node.children))
	for _, child := range node.children {
		if child.value == "" {
			continue
		}
		values = append(values, child.value)
	}
	values = uniqStrings(values)
	slices.Sort(values)
	return values
}
