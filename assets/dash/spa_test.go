//go:build !embed_dash

package dash

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDashSPAIsVue3LoginRefreshLogsPage(t *testing.T) {
	html := readDashHTML(t)
	for _, needle := range []string{
		"bolt.min.css",
		"vue@3.",
		"Vue.createApp",
		"/api/auth/login",
		"/api/auth/refresh",
		"/api/auth/logout",
		"/api/logs/history",
		"/api/logs/tail",
		"Authorization",
		"Bearer",
		"refresh_token",
		"access_token",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("index.html missing %q", needle)
		}
	}
	if strings.Contains(html, "type=\"module\"") {
		t.Error("index.html should use a classic script so file:// can load it")
	}
	if _, err := os.Stat(filepath.Join("package.json")); err == nil {
		t.Error("assets/dash must not be a Node/bundler app")
	}
}

func TestDashSPAScriptExecutesInBrowserLikeContext(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not available")
	}
	html := readDashHTML(t)
	script := lastInlineScript(t, html)
	if strings.Contains(script, "require(") || strings.Contains(script, "module.exports") {
		t.Fatal("page script must not use Node module/require")
	}

	prelude := `
globalThis.window = globalThis;
globalThis.location = { protocol: "http:", origin: "http://127.0.0.1:8800" };
globalThis.document = {
  getElementById: function () { return { textContent: "", innerHTML: "" }; }
};
globalThis.AbortController = function () {
  this.signal = {};
  this.abort = function () {};
};
globalThis.fetch = async function () {
  return {
    ok: true,
    status: 200,
    json: async function () { return { success: true, data: {} }; },
    body: null
  };
};
var mountedCtx = null;
globalThis.Vue = {
  createApp: function (options) {
    var data = typeof options.data === "function" ? options.data() : {};
    var ctx = Object.assign(data, options.methods || {});
    if (typeof options.unmounted === "function") {
      options.unmounted.call(ctx);
    }
    return {
      mount: function () {
        mountedCtx = ctx;
        return ctx;
      }
    };
  }
};
`
	checks := `
(async function () {
  if (!mountedCtx) {
    throw new Error("app did not mount");
  }
  var batch = [];
  for (var i = 1; i <= 2500; i++) {
    batch.push({ seq: i, level: "info", message: "msg-" + i });
  }
  mountedCtx.appendEntries(batch);
  if (mountedCtx.logs.length !== 2000) {
    throw new Error("expected logs capped at 2000, got " + mountedCtx.logs.length);
  }
  if (mountedCtx.logs[0].seq !== 501 || mountedCtx.logs[1999].seq !== 2500) {
    throw new Error("unexpected log slice range: " + mountedCtx.logs[0].seq + ".." + mountedCtx.logs[1999].seq);
  }

  // Test pollLogs continues after 401 refresh and clearTimers clears pollTimer.
  mountedCtx.session = { accessToken: "old", refreshToken: "ref", expiresAt: Math.floor(Date.now() / 1000) + 3600 };
  var callCount = 0;
  globalThis.fetch = async function (url) {
    callCount++;
    if (url.indexOf("/api/logs/history") >= 0 && callCount === 1) {
      return { ok: false, status: 401, json: async function () { return {}; } };
    }
    if (url.indexOf("/api/auth/refresh") >= 0) {
      return { ok: true, status: 200, json: async function () { return { data: { access_token: "new", refresh_token: "ref2", expires_at: Math.floor(Date.now() / 1000) + 3600 } }; } };
    }
    return { ok: true, status: 200, json: async function () { return { data: { entries: [] } }; } };
  };
  mountedCtx.pollLogs();
  await new Promise(function (r) { setTimeout(r, 20); });
  if (!mountedCtx.pollTimer) {
    throw new Error("pollTimer should be scheduled after 401 refresh");
  }
  mountedCtx.clearTimers();
  if (mountedCtx.pollTimer !== 0) {
    throw new Error("clearTimers should reset pollTimer");
  }

  // Test tailLogs schedules reconnect on clean chunk.done EOF while session is active.
  mountedCtx.session = { accessToken: "tok", refreshToken: "ref", expiresAt: Math.floor(Date.now() / 1000) + 3600 };
  globalThis.fetch = async function () {
    return {
      ok: true,
      status: 200,
      body: {
        getReader: function () {
          return {
            read: async function () { return { done: true, value: undefined }; }
          };
        }
      }
    };
  };
  await mountedCtx.tailLogs("s1", 10);
  if (!mountedCtx.tailTimer) {
    throw new Error("tailTimer should schedule reconnect on clean EOF");
  }
  mountedCtx.clearTimers();
  if (mountedCtx.tailTimer !== 0) {
    throw new Error("clearTimers should reset tailTimer");
  }
})().catch(function (err) {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command("node", "-e", prelude+"\n"+script+"\n"+checks)
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("page script failed in a browser-like context: %v\n%s", err, out)
	}
}

func readDashHTML(t *testing.T) string {
	t.Helper()
	raw, err := Assets.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	return string(raw)
}

func lastInlineScript(t *testing.T, html string) string {
	t.Helper()
	rest := html
	var last string
	for {
		start := strings.Index(strings.ToLower(rest), "<script")
		if start < 0 {
			break
		}
		rest = rest[start:]
		tagEnd := strings.Index(rest, ">")
		if tagEnd < 0 {
			break
		}
		openTag := rest[:tagEnd+1]
		rest = rest[tagEnd+1:]
		closeIdx := strings.Index(strings.ToLower(rest), "</script>")
		if closeIdx < 0 {
			break
		}
		body := rest[:closeIdx]
		rest = rest[closeIdx+len("</script>"):]
		if !strings.Contains(strings.ToLower(openTag), "src=") {
			last = body
		}
	}
	if last == "" {
		t.Fatal("index.html has no inline script")
	}
	return last
}
