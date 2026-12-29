//go:build linux && !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

package guigo

/*
#cgo pkg-config: gtk+-3.0
#cgo LDFLAGS: -ldl
#include <stdlib.h>
#include "guigo_gtk3_linux.h"
*/
import "C"

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// guigo3Script 通过本机 HTTP 和 SSE 接入共用的 GUIGo 调用桥。
func guigo3Script(origin, token string, options WindowOptions) string {
	_, limit := resolveCallLimits(options.MaxConcurrentCalls)
	return bridgeScript(limit, options.DirectCalls, `
	if (window !== window.top || location.origin !== `+bridgeScriptQuoted(origin)+`) return;
	const bridgeToken = `+bridgeScriptQuoted(token)+`;
	const nativeFetch = window.fetch.bind(window);
	const dropEnabled = false;
	const reportError = error => console.error(error);
	const events = new EventSource("/__guigo/events?token=" + encodeURIComponent(bridgeToken));
	const connected = new Promise(resolve => events.addEventListener("open", resolve, {once:true}));
	let onMessage = () => {};
	const receive = data => onMessage({data});
	events.onmessage = event => receive(JSON.parse(event.data));
	const requests = new Map();
	const transport = {
		fetch: nativeFetch,
		addEventListener: (name, listener) => { if (name === "message") onMessage = listener; },
		postMessage(message) {
			if (message.type === "cancel") requests.get(message.id)?.abort();
			const controller = message.type === "call" ? new AbortController() : null;
			if (controller) requests.set(message.id, controller);
			connected.then(async () => {
				if (controller?.signal.aborted) return;
				const response = await nativeFetch("/__guigo/message", {
					method: "POST",
					headers: {"Content-Type": "application/json", "X-Guigo-Token": bridgeToken},
					signal: controller?.signal,
					body: JSON.stringify(message)
				});
				if (!response.ok) throw new Error("GUIGo request failed (" + response.status + ")");
				if (message.type === "call") receive(await response.json());
			}).catch(error => {
				if (message.type === "call") receive({type:"reply", id:message.id, error:error.message});
			}).finally(() => {
				if (controller) requests.delete(message.id);
			});
		}
	};
	addEventListener("pagehide", () => events.close(), {once:true});
`)
}

var guigo3Active atomic.Pointer[nativeWindow]

func supportsWindowMaterial(material WindowMaterial) bool {
	return material == WindowSolid
}

type nativeWindow struct {
	options        WindowOptions
	ready          chan struct{}
	origin         string
	token          string
	pageCtx        context.Context
	calls          atomic.Pointer[callQueue]
	pageCancel     context.CancelFunc
	closed         atomic.Bool
	infoMu         sync.Mutex
	info           TitleBarInfo
	dialogMu       sync.Mutex
	dialogsPending map[uint64]chan guigo3DialogResult
	nextDialog     uint64
	printTrack     printTracker
	peersMu        sync.Mutex
	peers          map[chan string]context.Context
}

var activeApp atomic.Pointer[nativeApp]

type nativeApp struct {
	options  AppOptions
	ctx      context.Context
	cancel   context.CancelFunc
	requests chan guigo3WindowRequest
	window   atomic.Pointer[nativeWindow]
	started  atomic.Bool
}

type guigo3WindowRequest struct {
	window *nativeWindow
	done   chan error
}

func runApp(parent context.Context, options AppOptions) error {
	if err := parent.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	app := &nativeApp{options: options, ctx: ctx, cancel: cancel, requests: make(chan guigo3WindowRequest)}
	if !activeApp.CompareAndSwap(nil, app) {
		cancel()
		return ErrAlreadyRunning
	}
	defer activeApp.Store(nil)
	defer func() {
		cancel()
		if options.OnClose != nil {
			options.OnClose()
		}
	}()
	if options.OnReady != nil {
		go options.OnReady(&App{native: app})
	}
	select {
	case request := <-app.requests:
		app.window.Store(request.window)
		request.done <- request.window.run(ctx)
		app.window.Store(nil)
	case <-ctx.Done():
	}
	return parent.Err()
}

func (app *nativeApp) handleSystemThemeChanged() {
	if callback := app.options.OnSystemThemeChanged; callback != nil && app.ctx.Err() == nil {
		go callback(systemDark())
	}
}

func (app *nativeApp) quit() error {
	if app.ctx.Err() != nil {
		return ErrClosed
	}
	app.cancel()
	return nil
}

func (app *nativeApp) listWindows() []*Window {
	window := app.window.Load()
	if window != nil && !window.closed.Load() {
		select {
		case <-window.ready:
			return []*Window{{native: window}}
		default:
		}
	}
	return nil
}

func (app *nativeApp) newWindow(ctx context.Context, options WindowOptions) (*Window, error) {
	if app.ctx.Err() != nil {
		return nil, ErrClosed
	}
	if !app.started.CompareAndSwap(false, true) {
		return nil, ErrUnsupportedPlatform
	}
	if len(options.Icon) == 0 && options.IconPath == "" {
		options.Icon, options.IconPath = app.options.Icon, app.options.IconPath
	}
	if options.OnError == nil {
		options.OnError = app.options.OnError
	}
	window := &nativeWindow{options: options, ready: make(chan struct{})}
	done := make(chan error, 1)
	select {
	case app.requests <- guigo3WindowRequest{window: window, done: done}:
	case <-ctx.Done():
		app.started.Store(false)
		return nil, ctx.Err()
	case <-app.ctx.Done():
		return nil, ErrClosed
	}
	select {
	case <-window.ready:
		return &Window{native: window}, nil
	case err := <-done:
		if err == nil {
			err = ErrClosed
		}
		return nil, err
	case <-ctx.Done():
		app.cancel()
		return nil, ctx.Err()
	}
}

func (app *nativeApp) newTray(context.Context, TrayOptions) (*Tray, error) {
	return nil, ErrUnsupportedPlatform
}

func (app *nativeApp) dialogs(ctx context.Context, owner *nativeWindow, options DialogOptions, mode int) ([]string, error) {
	if owner == nil {
		owner = app.window.Load()
	}
	if owner == nil {
		return nil, ErrUnsupportedPlatform
	}
	select {
	case <-owner.ready:
		return owner.dialogs(ctx, options, mode)
	default:
		return nil, ErrClosed
	}
}

func (app *nativeApp) dialog(ctx context.Context, owner *nativeWindow, options DialogOptions, mode int) (string, error) {
	paths, err := app.dialogs(ctx, owner, options, mode)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", ErrCanceled
	}
	return paths[0], nil
}

func (app *nativeApp) saveDialog(ctx context.Context, owner *nativeWindow, options DialogOptions) (SaveResult, error) {
	if owner == nil {
		owner = app.window.Load()
	}
	if owner == nil {
		return SaveResult{}, ErrClosed
	}
	select {
	case <-owner.ready:
		return owner.saveDialog(ctx, options)
	default:
		return SaveResult{}, ErrClosed
	}
}

func (app *nativeApp) showPrinterProperties(context.Context, *nativeWindow, string) error {
	return ErrPrintUnsupported
}

func (n *nativeWindow) run(parent context.Context) error {
	if parent.Err() != nil {
		return parent.Err()
	}
	options := n.options
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	n.token = rand.Text()
	n.pageCtx = ctx
	n.peers = make(map[chan string]context.Context)
	n.resetPage()
	if options.TitleBar == TitleBarContent {
		n.info = TitleBarInfo{Height: 36, Right: 108, Colors: options.TitleBarColors, Material: WindowSolid}
	}
	if !guigo3Active.CompareAndSwap(nil, n) {
		return ErrAlreadyRunning
	}
	defer guigo3Active.Store(nil)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	n.origin = "http://" + listener.Addr().String()
	server := &http.Server{Handler: n.handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) && options.OnError != nil {
			options.OnError(err)
		}
	}()
	defer server.Close()
	url := cString(resourceAddress(n.origin, options.EntryPath))
	defer C.free(unsafe.Pointer(url))
	background := cString(options.BackgroundColor)
	defer C.free(unsafe.Pointer(background))
	script := cString(guigo3Script(n.origin, n.token, options))
	defer C.free(unsafe.Pointer(script))
	title := cString(options.Title)
	defer C.free(unsafe.Pointer(title))
	colors := cString(titlebarCSS(options.TitleBarColors))
	defer C.free(unsafe.Pointer(colors))
	var icon *C.uchar
	iconData, err := iconData(options.Icon, options.IconPath)
	if err != nil {
		return err
	}
	if len(iconData) > 0 {
		icon = (*C.uchar)(unsafe.Pointer(&iconData[0]))
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	finished := make(chan struct{})
	defer close(finished)
	stop := context.AfterFunc(parent, func() {
		select {
		case <-n.ready:
			if !n.closed.Load() {
				C.guigo3Close()
			}
		case <-finished:
		}
	})
	defer stop()
	code := C.guigo3Run(url, script, title, C.int(options.Width), C.int(options.Height),
		C.int(options.MinWidth), C.int(options.MinHeight),
		cBool(options.TitleBar == TitleBarContent), cBool(options.Maximized), cBool(options.Hidden),
		colors, background, icon, C.int(len(iconData)))
	runtime.KeepAlive(iconData)
	n.closed.Store(true)
	n.printTrack.closeAll()
	cancel()
	if code != 0 {
		return fmt.Errorf("%w: GTK 3 / WebKit2GTK (%d)", ErrRuntimeUnavailable, int(code))
	}
	if options.OnClose != nil {
		options.OnClose()
	}
	return parent.Err()
}

func cBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func cString(value string) *C.char { return C.CString(value) }

func (n *nativeWindow) resetPage() {
	if n.pageCancel != nil {
		n.pageCancel()
	}
	ctx, cancel := context.WithCancel(n.pageCtx)
	n.pageCancel = cancel
	n.calls.Store(newCallQueue(ctx, n.options.MaxConcurrentCalls, n.options.DirectCalls))
}

func titlebarCSS(colors TitleBarColors) string {
	if colors == (TitleBarColors{}) {
		return ""
	}
	return fmt.Sprintf(".guigo-controls button { background:%s; color:%s; border:0; border-radius:0; }"+
		".guigo-controls:backdrop button { background:%s; color:%s; }",
		colors.Background, colors.Foreground, colors.InactiveBackground, colors.InactiveForeground)
}

// GTK 3 的回环 HTTP 请求已经有标准请求头，回调结束时释放引用。
type fastResourceHeaders struct {
	headers http.Header
}

func (h *fastResourceHeaders) active() bool              { return h.headers != nil }
func (h *fastResourceHeaders) header(name string) string { return h.headers.Get(name) }
func (h *fastResourceHeaders) close()                    { h.headers = nil }

func (n *nativeWindow) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if "http://"+r.Host != n.origin || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != n.origin) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch r.URL.Path {
		case "/__guigo/events":
			n.serveEvents(w, r)
			return
		case "/__guigo/call":
			n.serveCall(w, r)
			return
		case "/__guigo/message":
			n.serveMessage(w, r)
			return
		}
		if isReservedPath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if n.options.FastResourceHandler != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			req := FastResourceRequest{
				Method: r.Method,
				URL:    n.origin + r.URL.RequestURI(),
				native: fastResourceHeaders{headers: r.Header},
			}
			res, hit, err := invokeFastResourceHandler(n.options.FastResourceHandler, &req)
			if err != nil {
				if res != nil && res.Body != nil {
					res.Body.Close()
				}
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if hit && res != nil {
				serveGTK3Resource(w, r.Method, res)
				return
			}
		}
		if n.options.ResourceHandler != nil {
			res, err := n.options.ResourceHandler(r)
			if err != nil {
				if res != nil && res.Body != nil {
					res.Body.Close()
				}
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if res != nil {
				serveGTK3Resource(w, r.Method, res)
				return
			}
		}
		n.options.Handler.ServeHTTP(w, r)
	})
}

func serveGTK3Resource(w http.ResponseWriter, method string, res *Resource) {
	defer invokeDiscard(res.onDone)
	if res.Body != nil {
		defer res.Body.Close()
	}
	status := normalizeLinuxStatus(res.StatusCode)
	size := int64(-1)
	parts := res.Parts
	if res.Bytes != nil {
		parts = [][]byte{res.Bytes}
	}
	if parts != nil {
		size, _, _ = resourcePartsInfo(parts)
	} else if res.Body == nil && statusAllowsBody(status) && method != http.MethodHead {
		invokeDiscard(res.onFail)
		http.Error(w, "missing response body", http.StatusInternalServerError)
		return
	}
	applyLinuxHeaderSpecToMap(w.Header(), linuxHeaderSpecFromResource(res, size, !statusAllowsBody(status)))
	w.WriteHeader(status)
	if method == http.MethodHead || !statusAllowsBody(status) {
		return
	}
	if parts == nil {
		if _, err := io.Copy(w, res.Body); err != nil {
			invokeDiscard(res.onFail)
		}
		return
	}
	for _, part := range parts {
		if _, err := w.Write(part); err != nil {
			invokeDiscard(res.onFail)
			return
		}
	}
}

func (n *nativeWindow) serveEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("token")), []byte(n.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	peer := make(chan string, 1024)
	n.peersMu.Lock()
	n.peers[peer] = r.Context()
	n.peersMu.Unlock()
	defer func() { n.peersMu.Lock(); delete(n.peers, peer); n.peersMu.Unlock() }()
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	page := n.calls.Load().ctx
	for {
		select {
		case <-r.Context().Done():
			return
		case <-page.Done():
			return
		case message := <-peer:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", message)
			flusher.Flush()
		case <-tick.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func (n *nativeWindow) serveMessage(w http.ResponseWriter, r *http.Request) {
	if !n.authorizedCall(w, r) {
		return
	}
	var message envelope
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&message); err != nil {
		http.Error(w, "invalid message", http.StatusBadRequest)
		return
	}
	calls := n.calls.Load()
	switch message.Type {
	case "notify":
		if message.Name != "" && n.options.OnNotify != nil {
			calls.enqueueNotify(message.Name, message.Args, n.options.OnNotify, n.options.OnError)
		}
		w.WriteHeader(http.StatusNoContent)
	case "cancel":
		calls.remove(message.ID)
		w.WriteHeader(http.StatusNoContent)
	case "accept":
		calls.accept(message.ID)
		w.WriteHeader(http.StatusNoContent)
	case "call":
		call, err := calls.add(message)
		if err != nil {
			writeGuigo3Reply(w, envelope{Type: "reply", ID: message.ID, Error: err.Error()})
			return
		}
		if message.Binary {
			if !writeGuigo3Reply(w, envelope{Type: "upload", ID: message.ID}) {
				calls.remove(message.ID)
			}
			return
		}
		n.runCall(w, r, calls, call, 0, false, false)
	default:
		http.Error(w, "invalid message", http.StatusBadRequest)
	}
}

func (n *nativeWindow) authorizedCall(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Guigo-Token")), []byte(n.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func (n *nativeWindow) serveCall(w http.ResponseWriter, r *http.Request) {
	if !n.authorizedCall(w, r) {
		return
	}
	calls := n.calls.Load()
	call, size, jsonBody, rawMode, status, reply := resolveCallRequest(calls, r)
	if reply != nil {
		if rawMode {
			serveGTK3Resource(w, r.Method, buildCallRawResource(callOutcome{reply: *reply}))
		} else {
			writeGuigo3Reply(w, *reply)
		}
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if !jsonBody && r.ContentLength >= 0 && size != r.ContentLength {
		calls.finish(call)
		http.Error(w, "invalid binary size", http.StatusBadRequest)
		return
	}
	n.runCall(w, r, calls, call, size, jsonBody, rawMode)
}

func (n *nativeWindow) runCall(w http.ResponseWriter, r *http.Request, calls *callQueue, call *pendingCall, size int64, jsonBody, rawMode bool) {
	stop := context.AfterFunc(r.Context(), func() { calls.remove(call.message.ID) })
	defer stop()
	var body io.Reader
	if size != 0 {
		body = r.Body
	}
	outcome := calls.runCall(call, n.options.Bindings, body, size, jsonBody, rawMode)
	serveGTK3Resource(w, r.Method, linuxCallResponse(calls, call, outcome, rawMode))
}

func writeGuigo3Reply(w http.ResponseWriter, reply envelope) bool {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	buffer, data, ok := marshalReplyBuffer(reply)
	defer releaseJSONBuffer(buffer)
	_, err := w.Write(data)
	return ok && err == nil
}

func (n *nativeWindow) emit(raw []byte) error {
	return n.emitContext(nil, raw)
}

func (n *nativeWindow) emitContext(ctx context.Context, raw []byte) error {
	if n.closed.Load() {
		return ErrClosed
	}
	buffer, data := buildEventBatchBuffer([][]byte{raw})
	message := string(data)
	releaseJSONBuffer(buffer)
	n.peersMu.Lock()
	peers := maps.Clone(n.peers)
	n.peersMu.Unlock()
	for peer, client := range peers {
		if ctx == nil {
			select {
			case peer <- message:
			default:
				return ErrEventQueueFull
			}
			continue
		}
		select {
		case peer <- message:
		case <-ctx.Done():
			return ctx.Err()
		case <-client.Done():
			return ErrClosed
		case <-n.pageCtx.Done():
			return ErrClosed
		}
	}
	return nil
}

func (n *nativeWindow) close() error {
	if n.closed.Load() {
		return ErrClosed
	}
	C.guigo3Close()
	return nil
}

func (n *nativeWindow) activate() error {
	if n.closed.Load() {
		return ErrClosed
	}
	C.guigo3Activate()
	return nil
}

func (n *nativeWindow) hide() error {
	if n.closed.Load() {
		return ErrClosed
	}
	C.guigo3Hide()
	return nil
}

func (n *nativeWindow) setTitle(title string) error {
	if n.closed.Load() {
		return ErrClosed
	}
	value := cString(title)
	C.guigo3SetTitle(value)
	C.free(unsafe.Pointer(value))
	return nil
}

func (n *nativeWindow) titleBarInfo() (TitleBarInfo, error) {
	if n.closed.Load() {
		return TitleBarInfo{}, ErrClosed
	}
	n.infoMu.Lock()
	defer n.infoMu.Unlock()
	return n.info, nil
}

func (n *nativeWindow) setTitleBarColors(colors TitleBarColors) error {
	if n.closed.Load() {
		return ErrClosed
	}
	if n.options.TitleBar != TitleBarContent {
		return errors.New("title bar colors require content title bar")
	}
	value := cString(titlebarCSS(colors))
	C.guigo3SetTitleBarColors(value)
	C.free(unsafe.Pointer(value))
	n.infoMu.Lock()
	info := n.info
	if info.Colors == colors {
		n.infoMu.Unlock()
		return nil
	}
	info.Colors = colors
	n.info = info
	n.infoMu.Unlock()
	if n.options.OnTitleBarChanged != nil {
		go n.options.OnTitleBarChanged(info)
	}
	return nil
}

func (n *nativeWindow) setBackgroundColor(color string) error {
	if n.closed.Load() {
		return ErrClosed
	}
	value := cString(color)
	defer C.free(unsafe.Pointer(value))
	C.guigo3SetBackground(value)
	return nil
}

func (n *nativeWindow) setWindowMaterial(material WindowMaterial) error {
	if n.closed.Load() {
		return ErrClosed
	}
	if material != WindowSolid {
		return ErrUnsupportedPlatform
	}
	return nil
}

func (n *nativeWindow) setDragRegions(regions []Rect) error {
	if n.closed.Load() {
		return ErrClosed
	}
	if n.options.TitleBar != TitleBarContent {
		return errors.New("content title bar is not enabled")
	}
	var region Rect
	if len(regions) > 0 {
		region = regions[0]
	}
	C.guigo3SetDrag(C.double(region.X), C.double(region.Y),
		C.double(region.Width), C.double(region.Height))
	return nil
}

func (n *nativeWindow) setSize(width, height int) error {
	if n.closed.Load() {
		return ErrClosed
	}
	C.guigo3SetSize(C.int(width), C.int(height))
	return nil
}

func (n *nativeWindow) dialogs(ctx context.Context, options DialogOptions, mode int) ([]string, error) {
	return n.chooseFiles(ctx, options, mode, nil)
}

func (n *nativeWindow) saveDialog(ctx context.Context, options DialogOptions) (SaveResult, error) {
	result := SaveResult{FilterIndex: -1}
	paths, err := n.chooseFiles(ctx, options, 1, &result.FilterIndex)
	if err != nil {
		return result, err
	}
	if len(paths) == 0 {
		return result, ErrCanceled
	}
	result.Path = paths[0]
	return result, nil
}

func (n *nativeWindow) chooseFiles(ctx context.Context, options DialogOptions, mode int, filterIndex *int) ([]string, error) {
	if n.closed.Load() || n.pageCtx.Err() != nil {
		return nil, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if options.DefaultPath != "" {
		path, err := filepath.Abs(options.DefaultPath)
		if err != nil {
			return nil, err
		}
		options.DefaultPath = path
	}
	result := make(chan guigo3DialogResult, 1)
	n.dialogMu.Lock()
	if len(n.dialogsPending) > 0 {
		n.dialogMu.Unlock()
		return nil, ErrDialogBusy
	}
	if n.dialogsPending == nil {
		n.dialogsPending = make(map[uint64]chan guigo3DialogResult)
	}
	n.nextDialog++
	id := n.nextDialog
	n.dialogsPending[id] = result
	n.dialogMu.Unlock()

	title := cString(options.Title)
	defer C.free(unsafe.Pointer(title))
	path := cString(options.DefaultPath)
	defer C.free(unsafe.Pointer(path))
	name := cString(options.DefaultName)
	defer C.free(unsafe.Pointer(name))
	filterNames := make([]*C.char, len(options.Filters))
	filterPatterns := make([]*C.char, len(options.Filters))
	for i, filter := range options.Filters {
		filterNames[i] = cString(filter.Name)
		filterPatterns[i] = cString(filter.Pattern)
	}
	defer func() {
		for i := range filterNames {
			C.free(unsafe.Pointer(filterNames[i]))
			C.free(unsafe.Pointer(filterPatterns[i]))
		}
	}()
	var names, patterns **C.char
	if len(filterNames) > 0 {
		names = &filterNames[0]
		patterns = &filterPatterns[0]
	}
	started := C.guigo3DialogStart(C.ulonglong(id), C.int(mode), title, path, name,
		names, patterns, C.int(len(filterNames)))
	runtime.KeepAlive(filterNames)
	runtime.KeepAlive(filterPatterns)
	if started == 0 {
		n.dialogMu.Lock()
		delete(n.dialogsPending, id)
		n.dialogMu.Unlock()
		return nil, ErrClosed
	}
	select {
	case value := <-result:
		if n.pageCtx.Err() != nil {
			return nil, ErrClosed
		}
		if filterIndex != nil && value.filterIndex >= 0 && value.filterIndex < len(options.Filters) {
			*filterIndex = value.filterIndex
		}
		return value.paths, value.err
	case <-ctx.Done():
		C.guigo3DialogCancel(C.ulonglong(id))
		return nil, ctx.Err()
	case <-n.pageCtx.Done():
		C.guigo3DialogCancel(C.ulonglong(id))
		return nil, ErrClosed
	}
}

type guigo3DialogResult struct {
	filterIndex int
	paths       []string
	err         error
}

func (n *nativeWindow) dialog(ctx context.Context, options DialogOptions, mode int) (string, error) {
	paths, err := n.dialogs(ctx, options, mode)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", ErrCanceled
	}
	return paths[0], nil
}

//export guigo3DialogFinished
func guigo3DialogFinished(id C.ulonglong, status C.int, paths **C.char, count, filterIndex C.int) {
	n := guigo3Active.Load()
	if n == nil {
		return
	}
	value := guigo3DialogResult{filterIndex: int(filterIndex)}
	if status == 1 && count > 0 && paths != nil {
		for _, path := range unsafe.Slice(paths, int(count)) {
			value.paths = append(value.paths, C.GoString(path))
		}
	} else if status < 0 {
		value.err = ErrClosed
	} else {
		value.err = ErrCanceled
	}
	n.dialogMu.Lock()
	result := n.dialogsPending[uint64(id)]
	delete(n.dialogsPending, uint64(id))
	n.dialogMu.Unlock()
	if result != nil {
		result <- value
	}
}

func (n *nativeWindow) showPrinterProperties(context.Context, string) error {
	return ErrPrintUnsupported
}

func openURL(raw string) error {
	cmd := exec.Command("xdg-open", raw)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

//export guigo3AllowNavigation
func guigo3AllowNavigation(uri *C.char, newWindow, userGesture C.int) C.int {
	n := guigo3Active.Load()
	if n == nil {
		return 0
	}
	raw := C.GoString(uri)
	local := parseOrigin(n.origin).match(raw)
	if newWindow == 0 && local {
		return 1
	}
	if userGesture != 0 && !local && externalURL(raw) {
		go func() {
			if err := openURL(raw); err != nil && n.options.OnError != nil {
				n.options.OnError(err)
			}
		}()
	}
	return 0
}

//export guigo3NavigationStarted
func guigo3NavigationStarted() {
	if n := guigo3Active.Load(); n != nil {
		n.resetPage()
	}
}

//export guigo3CanClose
func guigo3CanClose() C.int {
	n := guigo3Active.Load()
	if n == nil {
		return 1
	}
	if n.options.OnClosing != nil && !n.options.OnClosing(n.pageCtx) {
		return 0
	}
	return 1
}

//export guigo3Ready
func guigo3Ready() {
	n := guigo3Active.Load()
	if n != nil {
		close(n.ready)
	}
}

//export guigo3TitleChanged
func guigo3TitleChanged(active, maximized C.int) {
	n := guigo3Active.Load()
	if n == nil {
		return
	}
	n.infoMu.Lock()
	info := n.info
	info.Active = active != 0
	info.Maximized = maximized != 0
	changed := info != n.info
	n.info = info
	n.infoMu.Unlock()
	if changed && n.options.OnTitleBarChanged != nil {
		go n.options.OnTitleBarChanged(info)
	}
}
