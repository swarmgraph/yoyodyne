package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// The ownership package names the configuration's sections and files without
// importing this package, which imports it, to judge a step asking the operator
// to change one (ownership.NamedSections). Its lists are the configuration's
// own: every top-level key, and the files a project's configuration is read
// from, so a key added here is a section a step can name there.
func TestOwnershipNamesTheConfigurationsOwnSectionsAndFiles(t *testing.T) {
	t.Parallel()
	var keys []string
	kind := reflect.TypeOf(Config{})
	for index := range kind.NumField() {
		name, _, _ := strings.Cut(kind.Field(index).Tag.Get("yaml"), ",")
		if name != "" && name != "-" {
			keys = append(keys, name)
		}
	}
	if !slices.Equal(ownership.ConfigurationSections, keys) {
		t.Fatalf("ownership.ConfigurationSections = %q, want the configuration's top-level keys %q", ownership.ConfigurationSections, keys)
	}
	if files := []string{DirectoryName + "/" + FileName, LegacyFileName}; !slices.Equal(ownership.ConfigurationFiles, files) {
		t.Fatalf("ownership.ConfigurationFiles = %q, want %q", ownership.ConfigurationFiles, files)
	}
}
