package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	qr "github.com/skip2/go-qrcode"
)

//go:embed index.html
var page []byte

//go:embed assets/fly.png
var logo []byte

//go:embed third_party/sha256.min.js
var shaJS []byte

//go:embed third_party/LICENSE-sha256.txt
var shaLicense []byte

//go:embed app.js
var appJS []byte

//go:embed LICENSE-qrcode.txt
var license []byte

const capacity int64 = 2 << 30
const maxText = 64 << 10

type item struct {
	ID, Name, Text string
	Size, Time     int64
	PC             bool
	seq            int
}
type room struct {
	sync.Mutex
	pairing
	dir, local, remote, admin, key string
	items                          []item
	used                           int64
	pc, phone                      time.Time
	done                           chan struct{}
	once                           sync.Once
	busy                           int
	rev                            int
	changed                        chan struct{}
	shortcut                       uint32
	failed                         int
}

// Mutations and subscriber registration share the room lock.
func (s *room) signal() { close(s.changed); s.changed = make(chan struct{}) }
func (s *room) add(x item) {
	s.rev++
	x.seq = s.rev
	x.Time = time.Now().UnixMilli()
	s.items = append([]item{x}, s.items...)
	s.signal()
}
func (s *room) online(pc bool) bool {
	if pc {
		return time.Since(s.phone) < 35*time.Second
	}
	return time.Since(s.pc) < 35*time.Second
}
func secret() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
func (s *room) stop() { s.once.Do(func() { close(s.done) }) }
func (s *room) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'unsafe-inline'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	pc := r.Host == s.local && strings.HasPrefix(r.RemoteAddr, "127.0.0.1:")
	if !pc && (s.remote == "" || r.Host != s.remote) {
		w.WriteHeader(403)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		w.WriteHeader(403)
		return
	}
	path := r.URL.Path
	if path == "/fly.png" && r.Method == "GET" {
		h.Set("Content-Type", "image/png")
		w.Write(logo)
		return
	}
	if path == "/" && r.Method == "GET" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if (path == "/app.js" || path == "/sha256.js") && r.Method == "GET" {
		h.Set("Content-Type", "application/javascript; charset=utf-8")
		if path == "/app.js" {
			w.Write(appJS)
		} else {
			w.Write(shaJS)
		}
		return
	}
	if path == "/license" {
		h.Set("Content-Type", "text/plain")
		w.Write(license)
		w.Write([]byte("\n"))
		w.Write(shaLicense)
		return
	}
	key := r.Header.Get("X-Key")
	download := strings.HasPrefix(path, "/get/") && r.Method == "GET"
	s.Lock()
	// Never put the administrator credential or session proof in a cookie.
	cookieName := "fly" + strings.Split(s.local, ":")[1]
	if download {
		expected := s.key
		if pc {
			expected = s.admin
		}
		if c, err := r.Cookie(cookieName); err == nil && expected != "" && c.Value == mac(expected, "download") {
			key = expected
		}
	}
	if s.pairingRequest(w, r, pc) {
		s.Unlock()
		return
	}
	if key == "" || (pc && key != s.admin) || (!pc && key != s.key) {
		s.Unlock()
		w.WriteHeader(401)
		return
	}
	if !s.online(!pc) {
		s.signal()
	}
	if pc {
		s.pc = time.Now()
	} else {
		s.phone = time.Now()
	}
	if download {
		id := strings.TrimPrefix(path, "/get/")
		for _, x := range s.items {
			if x.ID == id && x.Name != "" {
				f, e := os.Open(filepath.Join(s.dir, id))
				if e != nil {
					break
				}
				s.busy++
				s.Unlock()
				defer func() { f.Close(); s.Lock(); s.busy--; s.Unlock() }()
				h.Set("Content-Type", "application/octet-stream")
				h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": x.Name}))
				http.ServeContent(w, r, x.Name, time.Time{}, f)
				return
			}
		}
		s.Unlock()
		w.WriteHeader(404)
		return
	}
	if r.Method != "POST" {
		s.Unlock()
		w.WriteHeader(405)
		return
	}
	switch path {
	case "/shortcut":
		defer s.Unlock()
		if !pc {
			w.WriteHeader(403)
			return
		}
		if r.URL.RawQuery == "on" {
			if !s.enableShortcut() {
				w.WriteHeader(409)
				return
			}
		} else {
			s.disableShortcut()
		}
		s.signal()
		w.WriteHeader(204)
	case "/state":
		q := r.URL.Query()
		since, e := strconv.Atoi(q.Get("rev"))
		if e != nil || since > s.rev {
			since = -1
		}
		samePC := q.Get("hot") == strconv.FormatBool(s.shortcut != 0) && q.Get("failed") == strconv.Itoa(s.failed) && q.Get("boot") == s.boot && q.Get("paired") == strconv.FormatBool(s.paired)
		if since == s.rev && q.Get("wait") == "1" && q.Get("online") == strconv.FormatBool(s.online(pc)) && (!pc || samePC) {
			change := s.changed
			s.Unlock()
			select {
			case <-r.Context().Done():
				return
			case <-s.done:
				w.WriteHeader(410)
				return
			case <-time.After(25 * time.Second):
			case <-change:
			}
			s.Lock()
		}
		if !pc && key != s.key {
			s.Unlock()
			w.WriteHeader(401)
			return
		}
		if since < 0 {
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: mac(key, "download"), Path: "/get/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		state := map[string]any{"pc": pc, "online": s.online(pc), "rev": s.rev, "used": s.used}
		if pc {
			state["paired"] = s.paired
			state["boot"] = s.boot
			state["address"] = s.remote
			state["hot"] = s.shortcut != 0
			state["failed"] = s.failed
			if s.remote != "" && !s.paired {
				state["link"] = "http://" + s.remote + "/#" + s.invite
			}
		}
		if since != s.rev {
			ids := make([]string, 0, len(s.items))
			updates := []item{}
			for _, x := range s.items {
				ids = append(ids, x.ID)
				if x.seq > since {
					updates = append(updates, x)
				}
			}
			state["ids"] = ids
			state["items"] = updates
		}
		s.Unlock()
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(state)
	case "/qr":
		if s.paired || s.remote == "" {
			s.Unlock()
			w.WriteHeader(409)
			return
		}
		link := "http://" + s.remote + "/#" + s.invite
		s.Unlock()
		if !pc {
			w.WriteHeader(403)
			return
		}
		code, _ := qr.New(link, qr.Medium)
		bits := code.Bitmap()
		h.Set("Content-Type", "image/svg+xml")
		var svg strings.Builder
		fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="white"/><path d="`, len(bits), len(bits))
		for y, row := range bits {
			for x, v := range row {
				if v {
					fmt.Fprintf(&svg, "M%d %dh1v1h-1z", x, y)
				}
			}
		}
		svg.WriteString(`"/></svg>`)
		io.WriteString(w, svg.String())
	case "/quit":
		s.Unlock()
		if !pc {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(204)
		s.stop()
	case "/delete":
		defer s.Unlock()
		if !pc {
			w.WriteHeader(403)
			return
		}
		for i, x := range s.items {
			if x.ID == r.URL.RawQuery {
				if x.Name != "" && os.Remove(filepath.Join(s.dir, x.ID)) != nil {
					w.WriteHeader(409)
					return
				}
				s.used -= x.Size
				copy(s.items[i:], s.items[i+1:])
				s.items[len(s.items)-1] = item{}
				s.items = s.items[:len(s.items)-1]
				s.signal()
				s.rev++
				w.WriteHeader(204)
				return
			}
		}
		w.WriteHeader(404)
	case "/file", "/text":
		n := r.ContentLength
		isFile := path == "/file"
		name, err := url.QueryUnescape(r.Header.Get("X-Name"))
		if n < 0 || n > capacity-s.used || (!isFile && n > maxText) || len(s.items)+s.busy >= 100 {
			s.Unlock()
			w.WriteHeader(413)
			return
		}
		if isFile && (err != nil || len(name) > 1024 || strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\\\r\n\x00") || !utf8.ValidString(name)) {
			s.Unlock()
			w.WriteHeader(400)
			return
		}
		s.busy++
		s.used += n
		uploadBoot := s.boot
		s.Unlock()
		x := item{ID: secret(), PC: pc, Size: n}
		dst := filepath.Join(s.dir, x.ID)
		if isFile {
			x.Name = name
			var f *os.File
			f, err = os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err == nil {
				_, err = io.CopyN(f, r.Body, n)
				if e := f.Close(); err == nil {
					err = e
				}
			}
		} else {
			var b []byte
			b, err = io.ReadAll(r.Body)
			x.Text = string(b)
			if !utf8.Valid(b) || strings.TrimSpace(x.Text) == "" {
				err = fmt.Errorf("empty")
			}
		}
		s.Lock()
		defer s.Unlock()
		s.busy--
		if uploadBoot != s.boot || (!pc && key != s.key) {
			err = fmt.Errorf("revoked")
		}
		if err != nil {
			s.used -= n
			os.Remove(dst)
			w.WriteHeader(400)
			return
		}
		s.add(x)
		w.WriteHeader(204)
	default:
		s.Unlock()
		w.WriteHeader(404)
	}
}

func addresses() []string {
	var ips []string
	list, _ := net.Interfaces()
	for _, a := range list {
		if a.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := a.Addrs()
		for _, v := range addrs {
			ip, _, _ := net.ParseCIDR(v.String())
			if ip.To4() != nil && ip.IsPrivate() {
				ips = append(ips, ip.String())
			}
		}
	}
	sort.SliceStable(ips, func(i, j int) bool {
		return strings.HasPrefix(ips[i], "192.168.") && !strings.HasPrefix(ips[j], "192.168.")
	})
	return ips
}
func show(msg string) {
	t, _ := syscall.UTF16PtrFromString("轻传 · Fly")
	m, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0)
}
func main() {
	test := len(os.Args) == 2 && os.Args[1] == "--test"
	var event syscall.Handle
	if !test {
		var first bool
		event, first = claimSession("Local\\FlyTransfer.v3.63c777a2")
		if !first {
			return
		}
	}
	local, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		show("无法启动本地服务。")
		return
	}
	dir, e := os.MkdirTemp("", "FlyTransfer-")
	if e != nil {
		show("无法创建临时文件夹。")
		return
	}
	defer os.RemoveAll(dir)
	s := &room{dir: dir, local: local.Addr().String(), admin: secret(), pc: time.Now(), changed: make(chan struct{}), done: make(chan struct{})}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 20 * time.Second, ReadTimeout: time.Hour, MaxHeaderBytes: 16384}
	port := "43827"
	base, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(base, "FlyTransfer", "pair.dat")
	if test {
		path = filepath.Join(dir, "pair.dat")
		if os.Getenv("FLY_TEST_DIR") != "" {
			path = filepath.Join(os.Getenv("FLY_TEST_DIR"), "test-pair.dat")
		}
		port = "43828"
	}
	if err := s.loadPair(path); err != nil {
		show("配对文件无法读取，请移走该文件后重新扫码：" + path)
		return
	}
	if ips := addresses(); len(ips) > 0 {
		listener, err := net.Listen("tcp4", net.JoinHostPort(ips[0], port))
		if err == nil {
			s.remote = listener.Addr().String()
			go srv.Serve(listener)
		}
	}
	if s.remote == "" && !test {
		show("无法绑定局域网端口 43827，请检查 Wi-Fi 和端口占用。")
		return
	}
	go srv.Serve(local)
	link := "http://" + s.local + "/#" + s.admin
	var trayExit chan struct{}
	if test {
		fmt.Println(link)
	} else {
		if event != 0 {
			go s.awaitLaunch(event, link)
		}
		ready := make(chan bool, 1)
		trayExit = make(chan struct{})
		go func() { defer close(trayExit); s.tray(link, ready) }()
		openPage(link)
	}
	tick := time.NewTicker(5 * time.Second)
	for {
		select {
		case <-tick.C:
			s.Lock()
			if s.shortcut != 0 && time.Since(s.pc) > 40*time.Second {
				s.disableShortcut()
				s.signal()
			}
			idle := s.busy == 0 && time.Since(s.pc) > 2*time.Minute
			s.Unlock()
			if idle {
				s.stop()
			}
		case <-s.done:
			s.Lock()
			s.disableShortcut()
			s.Unlock()
			srv.Close()
			if trayExit != nil {
				select {
				case <-trayExit:
				case <-time.After(500 * time.Millisecond):
				}
			}
			for i := 0; i < 50; i++ {
				s.Lock()
				done := s.busy == 0
				s.Unlock()
				if done {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			return
		}
	}
}
