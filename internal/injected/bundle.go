package injected

import (
	_ "embed"
	"encoding/json"
	"strings"
)

const Version = "0.1.1-go"

//go:embed composer-ui.css
var cssText string

//go:embed pixel-companions.js
var pixelCompanionsJS string

//go:embed composer-ui.js
var jsText string

// BuildInjectionScript returns the self-contained browser injection bundle.
func BuildInjectionScript() string {
	cssJSON, _ := json.Marshal(cssText)
	verJSON, _ := json.Marshal(Version)
	out := strings.Replace(jsText, "__CSS_PLACEHOLDER__", string(cssJSON), 1)
	out = strings.Replace(out, "__VERSION_PLACEHOLDER__", string(verJSON), 1)
	return pixelCompanionsJS + "\n" + out
}
