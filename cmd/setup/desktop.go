package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

var (
	//go:embed desktop/index.html
	page string
	//go:embed desktop/setup.css
	styles string
	//go:embed desktop/setup.js
	script string
)

func openBrowser(ctx context.Context, url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "/usr/bin/open", url).Run()
	case "windows":
		return exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", url).Run()
	case "linux":
		if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
			// xdg-open can become the browser or wait for it to exit.
			// Never kill that process when the launch deadline expires.
			return exec.Command("xdg-open", url).Run()
		}
	}
	return errDesktop
}

func showDesktop(c connection) error {
	return window(c, openBrowser, 45*time.Second, 15*time.Minute)
}

// One top-level browser navigation, one socket. Close the HTTP listener
// before enabling input. A stale tab can never POST to a reused port.
func window(c connection, launch func(context.Context, string) error, startup, lifetime time.Duration) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return errDesktop
	}
	// An opener can fail before Serve registers the listener with Server.
	// Close the original socket on every exit, even in that startup race.
	defer listener.Close()
	ctx, stop := context.WithTimeout(context.Background(), startup)
	defer stop()
	host := listener.Addr().String()
	sockets := make(chan *websocket.Conn)
	server := &http.Server{
		Handler:           bootstrap(ctx, host, sockets),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    8192,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	defer server.Close()
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			stop()
		}
	}()
	launched := make(chan error, 1)
	go func() { launched <- launch(ctx, "http://"+host+"/") }()
	for {
		select {
		case err := <-launched:
			if err != nil {
				return errDesktop
			}
		case <-ctx.Done():
			return errDesktop
		case socket := <-sockets:
			defer socket.Close()
			if err := server.Close(); err != nil {
				return errDesktop
			}
			stop()
			return interact(socket, c, time.Now().Add(lifetime))
		}
	}
}

func bootstrap(ctx context.Context, host string, sockets chan<- *websocket.Conn) http.Handler {
	token, nonce := rand.Text(), rand.Text()
	var served, claimed atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'; connect-src ws://"+host)
		if r.Method != http.MethodGet || r.Host != host || r.URL.IsAbs() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.RequestURI {
		case "/":
			if r.Header.Get("Sec-Fetch-Site") != "none" || r.Header.Get("Sec-Fetch-Mode") != "navigate" ||
				r.Header.Get("Sec-Fetch-Dest") != "document" || len(r.Header.Values("Origin")) != 0 ||
				!served.CompareAndSwap(false, true) {
				http.Error(w, "This setup link is inactive. Ask your assistant to reconnect.", http.StatusForbidden)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			html := strings.NewReplacer("{{nonce}}", nonce, "{{token}}", token, "{{styles}}", styles, "{{script}}", script)
			_, _ = html.WriteString(w, page)
		case "/connect":
			if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != "http://"+host ||
				r.Header.Get("Sec-WebSocket-Protocol") != token || !served.Load() || !claimed.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			upgrader := websocket.Upgrader{Subprotocols: []string{token}, HandshakeTimeout: 5 * time.Second}
			socket, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			select {
			case sockets <- socket:
			case <-ctx.Done():
				_ = socket.Close()
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

type view struct {
	Token  string `json:"token,omitempty"`
	Public string `json:"public,omitempty"`
	Error  string `json:"error,omitempty"`
	State  string `json:"state,omitempty"`
}

type submission struct {
	Token  string `json:"token"`
	Action string `json:"action"`
	ID     string `json:"id"`
}

func interact(socket *websocket.Conn, c connection, deadline time.Time) error {
	socket.SetReadLimit(1024)
	if err := socket.SetReadDeadline(deadline); err != nil {
		return errClosed
	}
	send := func(v view) error {
		if err := socket.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		return socket.WriteJSON(v)
	}
	next := view{Public: c.public}
	for {
		// Each reply authorizes exactly one operation. Old frames queued while
		// checking credentials can never commit or cancel a later retry.
		next.Token = rand.Text()
		if send(next) != nil {
			return errClosed
		}
		kind, data, err := socket.ReadMessage()
		if err != nil {
			return errClosed
		}
		var request submission
		err = json.Unmarshal(data, &request)
		clear(data)
		if kind != websocket.TextMessage || err != nil || request.Token != next.Token || !time.Now().Before(deadline) {
			return errClosed
		}
		state := "connected"
		switch request.Action {
		case "cancel":
			state = "cancelled"
			err = c.cancel()
		case "verify":
			err = c.verify(request.ID)
		default:
			return errClosed
		}
		if err == nil {
			if state == "connected" && c.manual {
				state = "pending"
			}
			_ = send(view{State: state})
			return nil
		}
		if err == errRollback || err == errExpired || err == errPending {
			_ = send(view{State: "stopped", Error: feedback(err)})
			return err
		}
		next = view{Error: feedback(err)}
	}
}
