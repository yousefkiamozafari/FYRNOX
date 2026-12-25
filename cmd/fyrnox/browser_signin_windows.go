//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	vpnclient "firefox-vpn-client"
	"github.com/jchv/go-webview2"
)

func launchBrowserSignInProcess(apiPort int, state, signInURL, proxyAddr string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := newSilentCmd(
		exe,
		"-browser-signin",
		"-port", fmt.Sprintf("%d", apiPort),
		"-signin-state", state,
		"-signin-url", signInURL,
		"-signin-proxy", proxyAddr,
	)
	args := fmt.Sprintf(`--proxy-server=http://%s --user-agent="%s"`, proxyAddr, vpnclient.FirefoxUserAgent())
	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(entry), "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=") {
			env = append(env, entry)
		}
	}
	cmd.Env = append(env, "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS="+args)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

const fxaWebChannelHookJS = `
(function () {
  if (window.__fyrnoxWebChannelHooked) return;
  window.__fyrnoxWebChannelHooked = true;
  if (window.location.origin !== "https://accounts.firefox.com") return;

  function replyContent(id, message) {
    try {
      window.dispatchEvent(new CustomEvent("WebChannelMessageToContent", {
        detail: { id: id, message: message }
      }));
    } catch (e) {}
  }

  function onChannel(e) {
    var d = e.detail;
    if (typeof d === "string") {
      try { d = JSON.parse(d); } catch (err) { return; }
    }
    if (!d || !d.message || !d.message.command) return;
    var cmd = d.message.command;
    if (cmd === "fxaccounts:fxa_status") {
      replyContent(d.id, {
        command: cmd,
        messageId: d.message.messageId,
        data: { signedInUser: null, capabilities: { multiService: true, engines: [] } }
      });
      return;
    }
    if (cmd === "fxaccounts:can_link_account") {
      replyContent(d.id, {
        command: cmd,
        messageId: d.message.messageId,
        data: { ok: true }
      });
      return;
    }
    if (cmd === "fxaccounts:login" && typeof window.nativeBrowserSignInComplete === "function") {
      window.nativeBrowserSignInComplete(window.location.origin, JSON.stringify(d));
    }
  }

  window.addEventListener("WebChannelMessageToChrome", onChannel);
  document.addEventListener("WebChannelMessageToChrome", onChannel);
})();
`

// runBrowserSignInWindow runs an isolated WebView2 sign-in window in a dedicated subprocess.
func runBrowserSignInWindow(apiPort int, state, signInURL, proxyAddr string) {
	if state == "" || signInURL == "" || proxyAddr == "" {
		return
	}

	tmpDir, err := os.MkdirTemp("", "fyrnox-signin-wv2-*")
	if err == nil {
		defer os.RemoveAll(tmpDir)
	}

	args := fmt.Sprintf(`--proxy-server=http://%s --user-agent="%s"`, proxyAddr, vpnclient.FirefoxUserAgent())
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", args)

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  tmpDir,
		WindowOptions: webview2.WindowOptions{
			Title:  "Sign In — Firefox Account",
			Width:  480,
			Height: 700,
			Center: true,
		},
	})
	if w == nil {
		postBrowserSignInCancel(apiPort, state, "webview2_startup_failed")
		return
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	if hwnd != 0 {
		enableDarkTitleBar(hwnd)
		bindWindowIcon(hwnd)
	}

	var completed atomic.Bool
	var submitted atomic.Bool

	_ = w.Bind("nativeBrowserSignInComplete", func(origin, rawDetail string) {
		if !submitted.CompareAndSwap(false, true) {
			return
		}
		parsed, err := vpnclient.ValidateWebChannelMessage(origin, rawDetail)
		if err != nil {
			submitted.Store(false)
			return
		}
		if err := postBrowserSignInComplete(apiPort, state, parsed.Email, parsed.SessionToken); err != nil {
			submitted.Store(false)
			return
		}

		// Poll local backend until Mozilla confirms session verification and OAuth exchange finishes.
		go func() {
			client := &http.Client{Timeout: 5 * time.Second}
			statusURL := fmt.Sprintf("http://127.0.0.1:%d/api/login/browser/status?state=%s", apiPort, url.QueryEscape(state))
			for i := 0; i < 450; i++ {
				time.Sleep(1 * time.Second)
				resp, err := client.Get(statusURL)
				if err != nil {
					continue
				}
				var st vpnclient.BrowserSignInStatus
				_ = json.NewDecoder(resp.Body).Decode(&st)
				resp.Body.Close()
				if st.Step == vpnclient.BrowserStepDone {
					completed.Store(true)
					w.Dispatch(func() { w.Terminate() })
					return
				}
				if st.Step == vpnclient.BrowserStepFailed || st.Step == vpnclient.BrowserStepCancelled {
					w.Dispatch(func() { w.Terminate() })
					return
				}
			}
		}()
	})

	w.Init(fxaWebChannelHookJS)
	w.Navigate(signInURL)
	w.Run()

	if !completed.Load() {
		reason := "closed_before_webchannel"
		if submitted.Load() {
			reason = "closed_before_verification"
		}
		postBrowserSignInCancel(apiPort, state, reason)
	}
}

func postBrowserSignInComplete(apiPort int, state, email, sessionToken string) error {
	payload, _ := json.Marshal(map[string]string{
		"state":         state,
		"email":         email,
		"session_token": sessionToken,
	})
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(
		fmt.Sprintf("http://127.0.0.1:%d/api/login/browser/complete", apiPort),
		"application/json",
		bytes.NewReader(payload),
	)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("complete returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func postBrowserSignInCancel(apiPort int, state, reason string) {
	payload, _ := json.Marshal(map[string]string{
		"state":  state,
		"reason": reason,
	})
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Post(
		fmt.Sprintf("http://127.0.0.1:%d/api/login/browser/cancel", apiPort),
		"application/json",
		bytes.NewReader(payload),
	)
	if err == nil {
		resp.Body.Close()
	}
}
