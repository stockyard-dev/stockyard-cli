package cli

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed catalog.json
var catalogJSON []byte

type ToolInfo struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	DefaultPort int    `json:"default_port"`
	Repo        string `json:"repo"`
	Category    string `json:"category"`
}

var catalog []ToolInfo
var catalogBySlug map[string]*ToolInfo

func init() {
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		panic(fmt.Sprintf("failed to parse embedded catalog: %v", err))
	}
	catalogBySlug = make(map[string]*ToolInfo, len(catalog))
	for i := range catalog {
		catalogBySlug[catalog[i].Slug] = &catalog[i]
	}
}

func GetCatalog() []ToolInfo {
	return catalog
}

func LookupTool(slug string) (*ToolInfo, bool) {
	t, ok := catalogBySlug[slug]
	return t, ok
}

func SearchCatalog(query string) []ToolInfo {
	query = strings.ToLower(query)
	var results []ToolInfo
	for _, t := range catalog {
		if strings.Contains(strings.ToLower(t.Name), query) ||
			strings.Contains(strings.ToLower(t.Slug), query) ||
			strings.Contains(strings.ToLower(t.Description), query) ||
			strings.Contains(strings.ToLower(t.Category), query) {
			results = append(results, t)
		}
	}
	return results
}

func CatalogByCategory() map[string][]ToolInfo {
	cats := make(map[string][]ToolInfo)
	for _, t := range catalog {
		cats[t.Category] = append(cats[t.Category], t)
	}
	return cats
}

func CatalogCategories() []string {
	seen := make(map[string]bool)
	var cats []string
	for _, t := range catalog {
		if !seen[t.Category] {
			seen[t.Category] = true
			cats = append(cats, t.Category)
		}
	}
	sort.Strings(cats)
	return cats
}
