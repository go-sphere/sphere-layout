//go:build embed_dash

package dash

import "embed"

// Assets holds the dashboard that `make build/assets` builds in $(DASH_DIR) and
// copies here. It replaces the page in index.html.
//
//go:embed all:dashboard/dist
var Assets embed.FS

var AssetsPath = "dashboard/dist"
