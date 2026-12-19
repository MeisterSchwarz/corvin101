package i18n

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed de.json
var german []byte

//go:embed en.json
var english []byte

var catalogs = map[string]map[string]string{
	"de": decode(german),
	"en": decode(english),
}

var language = "de"

func decode(data []byte) map[string]string {
	var catalog map[string]string
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic(err)
	}
	return catalog
}

// Configure is called at startup, before starting the tray and overlay.
// The returned language also selects the Ravendex translation files.
func Configure(requested string) string {
	language = strings.ToLower(strings.TrimSpace(requested))
	if catalogs[language] == nil {
		language = "de"
	}
	return language
}

func Text(key string, args ...any) string {
	return TextFor(language, key, args...)
}

func TextFor(lang, key string, args ...any) string {
	message := catalogs[lang][key]
	if message == "" {
		message = catalogs["de"][key]
	}
	if message == "" {
		message = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(message, args...)
	}
	return message
}
